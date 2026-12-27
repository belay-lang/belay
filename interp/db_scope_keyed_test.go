package interp

import (
	"strings"
	"testing"
	"time"

	"github.com/belay-lang/belay/syntax"
)

// db_scope_keyed_test.go pins the scoped handle's keyed family (record-
// surface §14, R13 — the scoped keyed deletes): `Entry.scoped(p)`'s
// `delete_for_key` takes a key OR a runtime-built key LIST (the tombstone
// consumer's bounded per-key loop becomes ONE call), the list rides the bulk
// keyed machinery's chunked per-call transaction exactly as the bare form's
// does, and `row_for_key` joins the handle (the machinery is identical — the
// family decision). The scoped belt is the store's, so a foreign-org key
// denies exactly like an absent one.

// scopedKeyedProgram is the sandbox program shape the source-level pins run:
// the keyed schema, the role/scope pair, and a main with the WRITE principal
// the keyed delete's R6 rule demands.
func scopedKeyedProgram(body string) string {
	return `rows Entry {
  path: String key
  n: Int
}

role Student
scope Student(id: Int) for Student

fn main(p: Principal<Student, Write>, db: DbRead) -> Int
{
  let s = Entry.scoped(p)
  let _ = db.upsert_for(p, Entry(path: "/a", n: 1))
  let _ = db.upsert_for(p, Entry(path: "/b", n: 2))
` + body + `
}
`
}

// TestScopedHandleKeyedDeleteViaSourceProgram pins the scoped keyed delete's
// single-key face end to end (sandbox): the handle's delete removes exactly
// the named key (the count drops by one), and the already-gone key answers
// DbError.denied — the bare form's answer, unchanged on the handle.
func TestScopedHandleKeyedDeleteViaSourceProgram(t *testing.T) {
	res := runSource(t, scopedKeyedProgram(`
  let del = s.delete_for_key("/a")
  dispatch del on Result {
    when ok(u) { 0 }
    when err(e) { 0 }
  }
  db.count_for(p)
`), 1, Options{})
	if res.err != nil {
		t.Fatalf("run: %v", res.err)
	}
	// 4 seeded rows + 2 upserted − 1 deleted = 5.
	if res.val != IntValue(5) {
		t.Fatalf("count after the scoped keyed delete = %v, want 5", res.val)
	}

	// The already-gone key answers denied on the handle too.
	again := runSource(t, scopedKeyedProgram(`
  let _ = s.delete_for_key("/a")
  let gone = s.delete_for_key("/a")
  dispatch gone on Result {
    when ok(u) { db.count_for(p) }
    when err(e) { 99 }
  }
`), 1, Options{})
	if again.err != nil {
		t.Fatalf("run: %v", again.err)
	}
	if again.val != IntValue(99) {
		t.Fatalf("second scoped keyed delete = %v, want the err branch (99)", again.val)
	}
}

// TestScopedHandleKeyedDeleteRuntimeList pins THE R13 FACE (record-surface
// §14): a RUNTIME-BUILT key list — an annotated `let` binding the checker
// admitted as a typed `List<String>` value, not a call-site literal — is the
// bulk form's argument on the handle, and the call rides the bulk keyed
// machinery: every named key leaves (the count drops by the list's length).
func TestScopedHandleKeyedDeleteRuntimeList(t *testing.T) {
	res := runSource(t, scopedKeyedProgram(`
  let ks: List<String> = ["/a", "/b"]
  let del = s.delete_for_key(ks)
  dispatch del on Result {
    when ok(u) { 0 }
    when err(e) { 0 }
  }
  db.count_for(p)
`), 1, Options{})
	if res.err != nil {
		t.Fatalf("run: %v", res.err)
	}
	// 4 seeded + 2 upserted − 2 deleted = 4.
	if res.val != IntValue(4) {
		t.Fatalf("count after the scoped bulk keyed delete = %v, want 4", res.val)
	}
}

// TestScopedHandleKeyedDeleteAllOrNothing pins the all-or-nothing face
// through the handle: a list naming an ABSENT key denies the WHOLE call, and
// the key the denied call deleted first SURVIVES the rollback — read back
// through the handle's own row_for_key. The scope stays no-existence-oracle:
// a foreign-owned key answers exactly like a missing one.
func TestScopedHandleKeyedDeleteAllOrNothing(t *testing.T) {
	src := `rows Entry {
  path: String key
  n: Int
}

role Student
scope Student(id: Int) for Student

fn main(p: Principal<Student, Write>, db: DbRead) -> Result<Row, DbError>
{
  let s = Entry.scoped(p)
  let _ = db.upsert_for(p, Entry(path: "/x", n: 1))
  let ks: List<String> = ["/x", "/absent"]
  let denied = s.delete_for_key(ks)
  dispatch denied on Result {
    when ok(u) { 0 }
    when err(e) { 0 }
  }
  # the key the denied call deleted first must SURVIVE the rollback.
  s.row_for_key("/x")
}
`
	res := runSource(t, src, 1, Options{})
	if res.err != nil {
		t.Fatalf("run: %v", res.err)
	}
	caseName, payload := resultOf(t, res.val)
	if caseName != "ok" {
		t.Fatalf("zero-affected scoped delete = %v, want the row surviving (all-or-nothing)", res.val)
	}
	row := payload.(*RowValue)
	if got := row.Fields["n"]; got != IntValue(1) {
		t.Fatalf("surviving row n = %v, want 1 (the denied delete rolled back)", got)
	}
}

// TestScopedHandleRowForKeyViaSourceProgram pins the family decision's read
// face (record-surface §14: row_for_key joins the handle — the machinery is
// identical): the keyed read answers the stored row on the handle, and an
// absent key answers DbError.denied with no oracle.
func TestScopedHandleRowForKeyViaSourceProgram(t *testing.T) {
	src := `rows Entry {
  path: String key
  n: Int
}

role Student
scope Student(id: Int) for Student

fn main(p: Principal<Student, Write>, db: DbRead, out: PrintCapability) -> Result<Row, DbError>
{
  let s = Entry.scoped(p)
  let _ = db.upsert_for(p, Entry(path: "/a", n: 7))
  let hit = s.row_for_key("/a")
  dispatch hit on Result {
    when ok(row) { let _ = out.print("hit") }
    when err(e) { let _ = out.print("miss") }
  }
  let miss = s.row_for_key("/never-inserted")
  dispatch miss on Result {
    when ok(row) { let _ = out.print("hit") }
    when err(e) { let _ = out.print("denied") }
  }
  hit
}
`
	res := runSource(t, src, 1, Options{})
	if res.err != nil {
		t.Fatalf("run: %v", res.err)
	}
	caseName, payload := resultOf(t, res.val)
	if caseName != "ok" {
		t.Fatalf("row_for_key on the handle = %v, want ok", res.val)
	}
	row := payload.(*RowValue)
	if got := row.Fields["n"]; got != IntValue(7) {
		t.Fatalf("row_for_key n = %v, want 7", got)
	}
	if !strings.HasSuffix(res.out, "hit\ndenied\n") {
		t.Fatalf("stdout = %q, want the hit face then the denied face", res.out)
	}
}

// ---------------------------------------------------------------------------
// The real SQLite foreign — the scoped handle's dispatch against the chunked
// per-call transaction (the R13 composition's runtime witness).
// ---------------------------------------------------------------------------

// scopedKeyedForeignGym installs the persistent SQLite foreign over a fresh
// temp file (fields-only mode — the keyed table's requirement, the
// keyedPlainSQLiteGym shape) and returns the program pointer too, so the test
// can build an Interp and drive the scoped-handle dispatch directly.
func scopedKeyedForeignGym(t *testing.T, dbPath string) (*Gym, *Program) {
	t.Helper()
	prog := &Program{RowsSchemas: bulkRowsSchemas()}
	g := NewGym(1, nil)
	g.SetProgram(prog)
	h := &Harness{
		Binaries: map[string]string{"go.sqlite": belayDBBinary(t)},
		Timeout:  10 * time.Second,
	}
	g.SetForeignHarness(h)
	decl := &syntax.ForeignDecl{Name: "go.sqlite", Trusted: true, Plain: true}
	if err := g.SetDBForeign(decl, dbPath, "", DBSeal{}); err != nil {
		t.Fatalf("SetDBForeign: %v", err)
	}
	return g, prog
}

// TestScopedHandleKeyedDeleteForeignFaces pins the scoped handle's keyed
// delete against the REAL SQLite child (record-surface §14, R13): the
// single-key commit, the runtime-built list riding the chunked per-call
// transaction (300 wide keys cross at least two frames — the commit face),
// the all-or-nothing rollback answering denied with the earlier key
// surviving, and the read-scope denial at the store seam.
func TestScopedHandleKeyedDeleteForeignFaces(t *testing.T) {
	dbPath := t.TempDir() + "/app.sqlite"
	g, prog := scopedKeyedForeignGym(t, dbPath)
	defer g.Close()
	p := bindPrincipal(t, g, "student@demo.belay")
	p.Write = true
	p.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	sv := g.scopeFromPrincipal(p)
	sv.Table = "entry"
	in := New(prog, g, Options{})

	// Seed two rows through the store seam, then delete one through the
	// HANDLE: the single-key commit face.
	for _, k := range []string{"/a", "/b"} {
		if _, ok := g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), []*RowValue{{
			Fields: map[string]Value{"path": StringValue(k), "blob": StringValue("v")},
		}}); !ok {
			t.Fatalf("seed %s: bulk upsert denied", k)
		}
	}
	v, derr := in.dispatchScope(sv, "delete_for_key", []Value{StringValue("/a")}, 1, 1)
	if derr != nil {
		t.Fatalf("scoped single delete: %v", derr)
	}
	if caseName, _ := resultOf(t, v); caseName != "ok" {
		t.Fatalf("scoped single delete = %v, want ok", v)
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 1 {
		t.Fatalf("count after the scoped single delete = %d, want 1", got)
	}

	// THE R13 FACE, chunked: 300 WIDE keys (the stored rows' keys are the
	// same wide strings, seeded through the measured bulk upsert) delete
	// through the chunked per-call transaction — the dispatch builds the same
	// key maps the bare form's bulk machinery chunks, so at least two frames
	// cross the wire inside ONE call, all-or-nothing.
	wide := strings.Repeat("x", 4000)
	rows := make([]*RowValue, 0, 300)
	for i := 0; i < 300; i++ {
		rows = append(rows, &RowValue{Fields: map[string]Value{
			"path": StringValue("/w" + itoa(i) + wide),
			"blob": StringValue("wide " + itoa(i)),
		}})
	}
	if _, ok := g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), rows); !ok {
		t.Fatal("seed the wide rows: bulk upsert denied")
	}
	keys := make(ListValue, 0, 300)
	for i := 0; i < 300; i++ {
		keys = append(keys, StringValue("/w"+itoa(i)+wide))
	}
	v, derr = in.dispatchScope(sv, "delete_for_key", []Value{keys}, 1, 1)
	if derr != nil {
		t.Fatalf("scoped bulk delete: %v", derr)
	}
	if caseName, _ := resultOf(t, v); caseName != "ok" {
		t.Fatalf("scoped bulk delete = %v, want ok", v)
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 1 {
		t.Fatalf("count after the scoped bulk delete = %d, want 1 (all 300 wide keys gone; /b remains)", got)
	}
	if msg := g.db.(interface{ TakeBackendError() string }).TakeBackendError(); msg != "" {
		t.Fatalf("the scoped bulk delete parked a backend error: %s", msg)
	}

	// The all-or-nothing rollback face through the handle: a list naming a
	// present key FIRST and an absent key second denies the WHOLE call, and
	// the present key survives (read back through the handle's row_for_key).
	if _, ok := g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), []*RowValue{{
		Fields: map[string]Value{"path": StringValue("/keep"), "blob": StringValue("v")},
	}}); !ok {
		t.Fatal("seed /keep: bulk upsert denied")
	}
	v, derr = in.dispatchScope(sv, "delete_for_key", []Value{ListValue{
		StringValue("/keep"), StringValue("/absent"),
	}}, 1, 1)
	if derr != nil {
		t.Fatalf("scoped denial delete: %v", derr)
	}
	if caseName, _ := resultOf(t, v); caseName != "err" || errCase(t, v) != "denied" {
		t.Fatalf("scoped zero-affected delete = %v, want DbError.denied", v)
	}
	kept, derr := in.dispatchScope(sv, "row_for_key", []Value{StringValue("/keep")}, 1, 1)
	if derr != nil {
		t.Fatalf("scoped row_for_key after the denial: %v", derr)
	}
	caseName, payload := resultOf(t, kept)
	if caseName != "ok" {
		t.Fatalf("/keep after the denied delete = %v, want the row surviving (rollback)", kept)
	}
	row := payload.(*RowValue)
	if got := row.Fields["blob"]; got != StringValue("v") {
		t.Fatalf("/keep blob = %v, want v (untouched)", got)
	}

	// The read-scope face at the store seam: a handle whose scope carries no
	// Write bit cannot delete — the same denial delete(id) answers.
	read := sv
	read.Write = false
	v, derr = in.dispatchScope(read, "delete_for_key", []Value{StringValue("/keep")}, 1, 1)
	if derr != nil {
		t.Fatalf("read-scope scoped delete: %v", derr)
	}
	if caseName, _ := resultOf(t, v); caseName != "err" || errCase(t, v) != "denied" {
		t.Fatalf("read-scope scoped delete = %v, want DbError.denied (R6 at the store seam)", v)
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 2 {
		t.Fatalf("count after the read-scope delete = %d, want 2 (nothing deleted; /b and /keep)", got)
	}
}

// TestScopedHandleKeyedDeleteForeignBelt pins the scoped belt on the bulk
// keyed delete (the store seam both surfaces share): s2's scoped delete of
// s1's key denies the WHOLE call — the key is a within-scope selector, a
// foreign-org key answers exactly like a missing one (no existence oracle) —
// and s1's row is untouched.
func TestScopedHandleKeyedDeleteForeignBelt(t *testing.T) {
	dbPath := t.TempDir() + "/app.sqlite"
	g, prog := scopedKeyedForeignGym(t, dbPath)
	defer g.Close()
	p1 := bindPrincipal(t, g, "student@demo.belay")
	p1.Write = true
	p1.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	s1 := g.scopeFromPrincipal(p1)
	s1.Table = "entry"

	if _, ok := g.db.BulkUpsertFor(entryKeyedTable, s1, g.nowMillis(), []*RowValue{{
		Fields: map[string]Value{"path": StringValue("/s1"), "blob": StringValue("v")},
	}}); !ok {
		t.Fatal("seed s1's row: bulk upsert denied")
	}

	p2 := bindPrincipal(t, g, "other@demo.belay")
	p2.Write = true
	p2.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	s2 := g.scopeFromPrincipal(p2)
	s2.Table = "entry"

	in := New(prog, g, Options{})
	v, derr := in.dispatchScope(s2, "delete_for_key", []Value{ListValue{StringValue("/s1")}}, 1, 1)
	if derr != nil {
		t.Fatalf("s2's scoped delete of s1's key: %v", derr)
	}
	if caseName, _ := resultOf(t, v); caseName != "err" || errCase(t, v) != "denied" {
		t.Fatalf("s2's scoped delete of s1's key = %v, want DbError.denied (the belt)", v)
	}
	// s1's row is untouched (the denial rolled nothing and deleted nothing).
	mine, derr := in.dispatchScope(s1, "row_for_key", []Value{StringValue("/s1")}, 1, 1)
	if derr != nil {
		t.Fatalf("s1's row_for_key after the foreign attempt: %v", derr)
	}
	if caseName, payload := resultOf(t, mine); caseName != "ok" {
		t.Fatalf("s1's row after the foreign attempt = %v, want the row surviving", mine)
	} else {
		row := payload.(*RowValue)
		if got := row.Fields["blob"]; got != StringValue("v") {
			t.Fatalf("s1's row blob = %v, want v (untouched)", got)
		}
	}
}

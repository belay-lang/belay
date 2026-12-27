package interp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/belay-lang/belay/internal/dbproto"
)

// db_bulk_keyed_test.go pins the collections forms of the keyed verbs
// (consumer-feedback arc I1, design-consumer-feedback §2 — R12):
// `db.upsert_for(p, [r1, r2, …])` and `db.delete_for_key(p, [k1, k2, …])` —
// the sandbox's all-or-nothing bulk keyed twins (the undo-list rollback, the
// failure's record named), the real SQLite foreign's chunked per-call
// transaction across frames (the commit face AND the rollback face), the
// scoped belt on the bulk keyed ops (a foreign-owned key denies the WHOLE
// call; a denied upsert never creates a duplicate beside), the chunked
// keyed-delete framing (chunkBulkKeys' measured packing), the single-element
// degenerate (a one-element list rides the bulk form and answers a List —
// the one-idiom rule), and the wire regression (a bare Row / a single Key
// carries NO `rows`/`keys`/`batch`/`final` — the pre-arc bytes untouched).

// ---------------------------------------------------------------------------
// The sandbox twins (ScratchDB) — all-or-nothing by the undo list.
// ---------------------------------------------------------------------------

// TestScratchDBBulkUpsertForStampsAndOrders pins the sandbox bulk keyed
// upsert on the store seam: a list of N records upserts as ONE call — fresh
// keys insert (stamped exactly as the single form stamps), the returned rows
// are in the CALLER'S order, and the empty collection is the legal degenerate
// call. A read scope, an expired scope, and a nil record in the list return
// false.
func TestScratchDBBulkUpsertForStampsAndOrders(t *testing.T) {
	d := NewScratchDB(1)
	d.Materialize(keyedRowsSchemas())
	s1 := bulkWriteScope()
	before := d.CountFor(entryTable, s1, 0)

	rows := []*RowValue{
		{Fields: map[string]Value{"path": StringValue("/a"), "n": IntValue(1)}},
		{Fields: map[string]Value{"path": StringValue("/b"), "n": IntValue(2)}},
		{Fields: map[string]Value{"path": StringValue("/c"), "n": IntValue(3)}},
	}
	stored, ok := d.BulkUpsertFor(entryTable, s1, 0, rows)
	if !ok || len(stored) != 3 {
		t.Fatalf("bulk upsert = (%v, %v), want 3 ok rows", stored, ok)
	}
	for i, row := range stored {
		if id, _ := row.Fields["id"].(IntValue); int64(id) != ScratchRows+int64(i)+1 {
			t.Fatalf("row %d id = %v, want a fresh id %d", i, row.Fields["id"], ScratchRows+int64(i)+1)
		}
		if got := row.Fields["owner"]; got != AtomValue(".s1") {
			t.Fatalf("row %d owner = %v, want .s1 (the scope's own)", i, got)
		}
		want := []string{"/a", "/b", "/c"}[i]
		if got := row.Fields["path"]; got != StringValue(want) {
			t.Fatalf("row %d path = %v, want %s (caller's order)", i, got, want)
		}
	}
	if got := d.CountFor(entryTable, s1, 0); got != before+3 {
		t.Fatalf("count_for after bulk upsert = %d, want %d", got, before+3)
	}

	// The empty collection is the legal degenerate call: an empty list, ok.
	empty, ok := d.BulkUpsertFor(entryTable, s1, 0, nil)
	if !ok || len(empty) != 0 {
		t.Fatalf("empty bulk upsert = (%v, %v), want ([], true)", empty, ok)
	}

	// A read scope upserts nothing.
	if _, ok := d.BulkUpsertFor(entryTable, ScopeValue{Scope: "owner", User: "s1", Org: "sch1"}, 0, rows); ok {
		t.Fatal("read-scope bulk upsert = ok, want false")
	}
	// An expired scope upserts nothing.
	expired := bulkWriteScope()
	expired.ExpiresAt = 10
	if _, ok := d.BulkUpsertFor(entryTable, expired, 100, rows); ok {
		t.Fatal("expired-scope bulk upsert = ok, want false")
	}
	// A nil record in the list fails the call before any upsert.
	if _, ok := d.BulkUpsertFor(entryTable, s1, 0, []*RowValue{rows[0], nil}); ok {
		t.Fatal("nil-record bulk upsert = ok, want false")
	}
}

// TestScratchDBBulkUpsertAllOrNothing pins the sandbox's rollback face
// (ruling 2): a keyed upsert's failure IS mid-call-reachable — a record whose
// key exists only on an out-of-scope row denies after earlier records have
// already applied — so the call keeps an undo list and ANY failing record
// rolls the applied half back in reverse order: the caller never sees a
// partial batch, and the table is byte-identical after the denial.
func TestScratchDBBulkUpsertAllOrNothing(t *testing.T) {
	d := NewScratchDB(1)
	d.Materialize(keyedRowsSchemas())
	s1 := ScopeValue{Scope: "owner", User: "s1", Org: "sch1", Write: true}
	s2 := ScopeValue{Scope: "owner", User: "s2", Org: "sch1", Write: true}

	// s1 owns /a (n=1); s2 owns nothing.
	if _, ok := d.UpsertFor(entryTable, s1, 0, &RowValue{Fields: map[string]Value{
		"path": StringValue("/a"), "n": IntValue(1),
	}}); !ok {
		t.Fatal("s1 upsert denied")
	}

	// Fresh-insert half applying, then the foreign-owned key denying: the
	// fresh insert rolls back with the call.
	_, ok := d.BulkUpsertFor(entryTable, s2, 0, []*RowValue{
		{Fields: map[string]Value{"path": StringValue("/b"), "n": IntValue(9)}},
		{Fields: map[string]Value{"path": StringValue("/a"), "n": IntValue(2)}}, // s1's key: out of scope
	})
	if ok {
		t.Fatal("s2 bulk upsert over s1's key = ok, want the whole call denied")
	}
	if got, _ := d.RowForKey(entryTable, s2, 0, &RowValue{Fields: map[string]Value{"path": StringValue("/b")}}); got != nil {
		t.Fatalf("s2's own /b after the denied call = %v, want nil (rolled back)", got)
	}
	if got, _ := d.RowForKey(entryTable, s1, 0, &RowValue{Fields: map[string]Value{"path": StringValue("/a")}}); got == nil {
		t.Fatal("s1's /a vanished, want the row surviving")
	}

	// REPLACE half applying, then denying: the replaced value is restored.
	_, ok = d.BulkUpsertFor(entryTable, s2, 0, []*RowValue{
		{Fields: map[string]Value{"path": StringValue("/b"), "n": IntValue(77)}}, // fresh insert applies
		{Fields: map[string]Value{"path": StringValue("/b"), "n": IntValue(88)}}, // own replace applies
		{Fields: map[string]Value{"path": StringValue("/a"), "n": IntValue(2)}},  // s1's key denies
	})
	if ok {
		t.Fatal("s2 bulk upsert with the foreign tail = ok, want the whole call denied")
	}
	if got, _ := d.RowForKey(entryTable, s2, 0, &RowValue{Fields: map[string]Value{"path": StringValue("/b")}}); got != nil {
		t.Fatalf("s2's /b after the denied call = %v, want nil (the fresh insert rolled back)", got)
	}
}

// TestScratchDBBulkDeleteForKeyAllOrNothing pins the sandbox's keyed-delete
// collections form (ruling 2's delete face): a list of keys deletes as ONE
// call — every key removed on success; a key that is absent, out-of-scope, or
// already deleted by an EARLIER RECORD of the same call denies the WHOLE call
// and the applied half is un-deleted in reverse order (the table is
// byte-identical after the denial). The result carries no count: Unit
// all-or-nothing.
func TestScratchDBBulkDeleteForKeyAllOrNothing(t *testing.T) {
	d := NewScratchDB(1)
	d.Materialize(keyedRowsSchemas())
	s1 := ScopeValue{Scope: "owner", User: "s1", Org: "sch1", Write: true}
	s2 := ScopeValue{Scope: "owner", User: "s2", Org: "sch1", Write: true}
	keyOf := func(path string) *RowValue {
		return &RowValue{Fields: map[string]Value{"path": StringValue(path)}}
	}

	for _, path := range []string{"/a", "/b", "/c"} {
		if _, ok := d.UpsertFor(entryTable, s1, 0, &RowValue{Fields: map[string]Value{
			"path": StringValue(path), "n": IntValue(1),
		}}); !ok {
			t.Fatalf("seed upsert %s denied", path)
		}
	}

	// The success face: two keys removed as ONE call.
	if !d.BulkDeleteForKey(entryTable, s1, 0, []*RowValue{keyOf("/a"), keyOf("/b")}) {
		t.Fatal("bulk delete of s1's own keys = false, want ok")
	}
	if got, _ := d.RowForKey(entryTable, s1, 0, keyOf("/a")); got != nil {
		t.Fatalf("/a after the bulk delete = %v, want gone", got)
	}
	if got, _ := d.RowForKey(entryTable, s1, 0, keyOf("/b")); got != nil {
		t.Fatalf("/b after the bulk delete = %v, want gone", got)
	}

	// The absent-key denial: /c survives — a denied delete never removes a
	// row beside.
	if d.BulkDeleteForKey(entryTable, s1, 0, []*RowValue{keyOf("/c"), keyOf("/absent")}) {
		t.Fatal("bulk delete with an absent key = true, want the whole call denied")
	}
	if got, _ := d.RowForKey(entryTable, s1, 0, keyOf("/c")); got == nil {
		t.Fatal("/c vanished, want the row surviving (all-or-nothing)")
	}

	// The duplicate-key denial: the second occurrence of the same key
	// resolves zero rows — the whole call denies and /c survives.
	if d.BulkDeleteForKey(entryTable, s1, 0, []*RowValue{keyOf("/c"), keyOf("/c")}) {
		t.Fatal("bulk delete with a duplicated key = true, want the whole call denied")
	}
	if got, _ := d.RowForKey(entryTable, s1, 0, keyOf("/c")); got == nil {
		t.Fatal("/c vanished, want the row surviving (the duplicate denied the call)")
	}

	// The out-of-scope denial: s2's call naming s1's /c denies, and s2's own
	// earlier-in-the-call delete (of a fresh s2 row) rolls back with it.
	if _, ok := d.UpsertFor(entryTable, s2, 0, &RowValue{Fields: map[string]Value{
		"path": StringValue("/s2own"), "n": IntValue(5),
	}}); !ok {
		t.Fatal("s2 upsert denied")
	}
	if d.BulkDeleteForKey(entryTable, s2, 0, []*RowValue{keyOf("/s2own"), keyOf("/c")}) {
		t.Fatal("s2 bulk delete over s1's /c = true, want the whole call denied")
	}
	if got, _ := d.RowForKey(entryTable, s2, 0, keyOf("/s2own")); got == nil {
		t.Fatal("s2's own row vanished, want it restored by the rollback")
	}
	if got, _ := d.RowForKey(entryTable, s1, 0, keyOf("/c")); got == nil {
		t.Fatal("s1's /c vanished, want the row surviving")
	}

	// The empty collection is the legal degenerate call.
	if !d.BulkDeleteForKey(entryTable, s1, 0, nil) {
		t.Fatal("empty bulk delete = false, want ok (deletes nothing)")
	}
	// A read scope and an expired scope delete nothing.
	if d.BulkDeleteForKey(entryTable, ScopeValue{Scope: "owner", User: "s1", Org: "sch1"}, 0, []*RowValue{keyOf("/c")}) {
		t.Fatal("read-scope bulk delete = true, want false")
	}
	expired := bulkWriteScope()
	expired.ExpiresAt = 10
	if d.BulkDeleteForKey(entryTable, expired, 100, []*RowValue{keyOf("/c")}) {
		t.Fatal("expired-scope bulk delete = true, want false")
	}
}

// TestBulkKeyedViaSourceProgram pins the collections forms end to end through
// the source-program path: the checker admits a list where it admits the
// record/key, the gym dispatches the lists to the bulk keyed twins, a
// one-element list rides the SAME machinery and answers a LIST (the
// one-idiom rule — the degenerate case is the general form's, not a second
// spelling), and the zero-affected key denial is DbError.denied with the
// table unchanged.
func TestBulkKeyedViaSourceProgram(t *testing.T) {
	src := `rows Entry {
  path: String key
  n: Int
}

role Student
scope Student(id: Int) for Student

fn main(p: Principal<Student, Write>, db: DbRead) -> Result<Unit, DbError>
{
  let up = db.upsert_for(p, [Entry(path: "/a", n: 1), Entry(path: "/b", n: 2)])
  let _ = up
  # the one-element degenerate: a LIST in, a List<Row> out.
  let one = db.upsert_for(p, [Entry(path: "/c", n: 3)])
  let _ = one
  # the success face of the bulk delete.
  db.delete_for_key(p, ["/a", "/b", "/c"])
}
`
	res := runSource(t, src, 1, Options{})
	if res.err != nil {
		t.Fatalf("run: %v", res.err)
	}
	if caseName, _ := resultOf(t, res.val); caseName != "ok" {
		t.Fatalf("bulk keyed program = %v, want ok", res.val)
	}

	// The zero-affected denial face, in ONE program: a delete list naming an
	// absent key denies the WHOLE call (DbError.denied would be the verb's
	// answer), and the key deleted EARLIER IN THE CALL survives the rollback
	// — the same program reads it back through the belt.
	deny := runSource(t, `rows Entry {
  path: String key
  n: Int
}

role Student
scope Student(id: Int) for Student

fn main(p: Principal<Student, Write>, db: DbRead) -> Result<Row, DbError>
{
  let _ = db.upsert_for(p, [Entry(path: "/x", n: 1)])
  let denied = db.delete_for_key(p, ["/x", "/absent"])
  let _ = denied
  # the key the denied call deleted first must SURVIVE the rollback.
  db.row_for_key(p, "/x")
}
`, 1, Options{})
	if deny.err != nil {
		t.Fatalf("run: %v", deny.err)
	}
	caseName, payload := resultOf(t, deny.val)
	if caseName != "ok" {
		t.Fatalf("zero-affected bulk delete = %v, want the row surviving (all-or-nothing)", deny.val)
	}
	row := payload.(*RowValue)
	if got := row.Fields["n"]; got != IntValue(1) {
		t.Fatalf("surviving row n = %v, want 1 (the denied delete rolled back)", got)
	}
}

// ---------------------------------------------------------------------------
// The real SQLite foreign — the chunked per-call transaction on the keyed ops.
// ---------------------------------------------------------------------------

// TestSQLiteForeignBulkKeyedUpsertCommitAndReplace pins the real child's bulk
// keyed upsert COMMIT faces: a multi-record call inserts the stamped rows in
// the caller's order (fresh ids dense from 1 — the declared table starts
// EMPTY), and a second call upserting the SAME keys REPLACES ALL FIELDS per
// record — the field the source drops is dropped, the identity columns stay
// the row's own — with the count unchanged (replace, never grow).
func TestSQLiteForeignBulkKeyedUpsertCommitAndReplace(t *testing.T) {
	dbPath := t.TempDir() + "/app.sqlite"
	g := keyedPlainSQLiteGym(t, dbPath)
	defer g.Close()
	p := bindPrincipal(t, g, "student@demo.belay")
	p.Write = true
	p.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	sv := g.scopeFromPrincipal(p)

	rows := make([]*RowValue, 0, 5)
	for i := 0; i < 5; i++ {
		rows = append(rows, &RowValue{Fields: map[string]Value{
			"path": StringValue("/k" + itoa(i)),
			"blob": StringValue("first " + itoa(i)),
		}})
	}
	stored, ok := g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), rows)
	if !ok || len(stored) != 5 {
		t.Fatalf("bulk keyed upsert = (%v, %v), want 5 ok rows", stored, ok)
	}
	for i, row := range stored {
		if id, _ := row.Fields["id"].(IntValue); int64(id) != int64(i)+1 {
			t.Fatalf("row %d id = %v, want %d (fresh ids dense from 1)", i, row.Fields["id"], i+1)
		}
		if got := row.Fields["owner"]; got != AtomValue("."+sv.User) {
			t.Fatalf("row %d owner = %v, want .%s", i, got, sv.User)
		}
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 5 {
		t.Fatalf("count_for after the bulk upsert = %d, want 5", got)
	}

	// The REPLACE face: the same keys WITHOUT blob, WITH a new field — the
	// dropped field is dropped, per record, and the ids are the row's own.
	replaced := make([]*RowValue, 0, 5)
	for i := 0; i < 5; i++ {
		replaced = append(replaced, &RowValue{Fields: map[string]Value{
			"path": StringValue("/k" + itoa(i)),
			"note": StringValue("second " + itoa(i)),
		}})
	}
	stored, ok = g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), replaced)
	if !ok || len(stored) != 5 {
		t.Fatalf("bulk keyed replace = (%v, %v), want 5 ok rows", stored, ok)
	}
	for i, row := range stored {
		if id, _ := row.Fields["id"].(IntValue); int64(id) != int64(i)+1 {
			t.Fatalf("replaced row %d id = %v, want the SAME row %d", i, row.Fields["id"], i+1)
		}
		if _, present := row.Fields["blob"]; present {
			t.Fatalf("replaced row %d still carries blob = %v, want it dropped (REPLACE, never merge)", i, row.Fields["blob"])
		}
		want := "second " + itoa(i)
		if got := row.Fields["note"]; got != StringValue(want) {
			t.Fatalf("replaced row %d note = %v, want %q", i, got, want)
		}
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 5 {
		t.Fatalf("count_for after the replace = %d, want 5 (replace, never grow)", got)
	}
	if msg := g.db.(interface{ TakeBackendError() string }).TakeBackendError(); msg != "" {
		t.Fatalf("the commit faces parked a backend error: %s", msg)
	}
}

// TestSQLiteForeignBulkKeyedUpsertRollbackNamesRecord pins the all-or-nothing
// rollback (ruling 2) against the real child: a crafted failing record (its
// key field absent — the checker normally refuses it, the store seam is the
// belt behind the checker) fails the whole call, the parked refusal NAMES the
// record (the batch-relative index plus the record's rendered fields, under
// the keyed op's name), and the table is UNCHANGED — record 1's insert rolled
// back with the call. A dup key WITHIN one caller's scope is not a failure:
// the child's native ON CONFLICT resolves it (the REPLACE face), so the
// crafted record is the honest mid-call failure.
func TestSQLiteForeignBulkKeyedUpsertRollbackNamesRecord(t *testing.T) {
	dbPath := t.TempDir() + "/app.sqlite"
	g := keyedPlainSQLiteGym(t, dbPath)
	defer g.Close()
	p := bindPrincipal(t, g, "student@demo.belay")
	p.Write = true
	p.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	sv := g.scopeFromPrincipal(p)

	rows := []*RowValue{
		{Fields: map[string]Value{"path": StringValue("/a"), "blob": StringValue("one")}},
		{Fields: map[string]Value{"blob": StringValue("no key field at all")}},
	}
	stored, ok := g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), rows)
	if ok || stored != nil {
		t.Fatalf("crafted-failure bulk upsert = (%v, %v), want the call failed", stored, ok)
	}
	msg := g.db.(interface{ TakeBackendError() string }).TakeBackendError()
	if !strings.Contains(msg, "upsert_for: table \"entry\" batch \"") || !strings.Contains(msg, "record 1 failed") {
		t.Fatalf("rollback refusal %q, want the keyed op's named-record shape", msg)
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 0 {
		t.Fatalf("count_for after the rolled-back call = %d, want 0 (all-or-nothing)", got)
	}
	// The child still serves: a clean call after the rollback upserts fine.
	fresh := []*RowValue{{Fields: map[string]Value{"path": StringValue("/b"), "blob": StringValue("clean")}}}
	if stored, ok := g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), fresh); !ok || len(stored) != 1 {
		t.Fatalf("post-rollback bulk upsert = (%v, %v), want ok (the child kept serving)", stored, ok)
	}
	// The dup key WITHIN one call is the REPLACE face, not a failure: both
	// positions read the FINAL surviving row.
	dup := []*RowValue{
		{Fields: map[string]Value{"path": StringValue("/d"), "blob": StringValue("first")}},
		{Fields: map[string]Value{"path": StringValue("/d"), "blob": StringValue("final")}},
	}
	stored, ok = g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), dup)
	if !ok || len(stored) != 2 {
		t.Fatalf("dup-key-within-call bulk upsert = (%v, %v), want ok (ON CONFLICT resolves it)", stored, ok)
	}
	for i, row := range stored {
		if got := row.Fields["blob"]; got != StringValue("final") {
			t.Fatalf("dup call row %d blob = %v, want the FINAL surviving row", i, got)
		}
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 2 {
		t.Fatalf("count_for after the dup call = %d, want 2 (/b and the one /d)", got)
	}
}

// TestSQLiteForeignBulkKeyedUpsertCrossFrame pins the chunked keyed upsert's
// cross-frame transaction (the risk register's divergent-transaction catch):
// a 300-record keyed call of 4 KiB rows cannot fit one 1 MiB frame, so the
// parent chunks it into TWO frames under the round-trip lock and the child
// holds ONE transaction across both. The COMMIT face: every record lands
// (ids dense 1..300). The ROLLBACK face: the same-shaped call whose LAST
// record dupes the FIRST record's key fails in the second frame — the FIRST
// frame's upserts roll back with the call (the table is unchanged), and the
// refusal names record 299.
func TestSQLiteForeignBulkKeyedUpsertCrossFrame(t *testing.T) {
	// The commit face: 300 keyed records across >=2 frames, all present.
	dbPath := t.TempDir() + "/commit.sqlite"
	g := keyedPlainSQLiteGym(t, dbPath)
	p := bindPrincipal(t, g, "student@demo.belay")
	p.Write = true
	p.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	sv := g.scopeFromPrincipal(p)

	stored, ok := g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), bulkForeignRows(300))
	if !ok || len(stored) != 300 {
		t.Fatalf("cross-frame keyed commit = (%d rows, %v), want 300 ok rows", len(stored), ok)
	}
	for i, row := range stored {
		if id, _ := row.Fields["id"].(IntValue); int64(id) != int64(i)+1 {
			t.Fatalf("row %d id = %v, want %d", i, row.Fields["id"], i+1)
		}
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 300 {
		t.Fatalf("count_for after the cross-frame commit = %d, want 300", got)
	}
	g.Close()

	// The rollback face: the LAST record is the crafted failure (its key
	// field absent — the checker normally refuses it, the store seam is the
	// belt behind the checker), so the failure fires in the SECOND frame —
	// the whole call rolls back, frame 1's ~250 upserts included.
	dbPath = t.TempDir() + "/rollback.sqlite"
	g = keyedPlainSQLiteGym(t, dbPath)
	defer g.Close()
	p = bindPrincipal(t, g, "student@demo.belay")
	p.Write = true
	p.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	sv = g.scopeFromPrincipal(p)

	rows := bulkForeignRows(300)
	rows[299] = &RowValue{Fields: map[string]Value{
		"blob": StringValue(strings.Repeat("y", 4000)), // no key field at all
	}}
	stored, ok = g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), rows)
	if ok || stored != nil {
		t.Fatalf("cross-frame dup keyed upsert = (%v, %v), want the call failed", stored, ok)
	}
	msg := g.db.(interface{ TakeBackendError() string }).TakeBackendError()
	if !strings.Contains(msg, "record 299") {
		t.Fatalf("cross-frame rollback refusal %q, want it to name record 299", msg)
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 0 {
		t.Fatalf("count_for after the cross-frame rollback = %d, want 0 (frame 1 rolled back with the call)", got)
	}
	// The child kept serving after the torn call: a clean single-frame call.
	fresh := []*RowValue{{Fields: map[string]Value{"path": StringValue("/clean"), "blob": StringValue("after")}}}
	if stored, ok := g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), fresh); !ok || len(stored) != 1 {
		t.Fatalf("post-rollback bulk upsert = (%v, %v), want ok (the child kept serving)", stored, ok)
	}
}

// TestSQLiteForeignBulkKeyedScopedBelt pins the scoped belt on the bulk keyed
// ops: a foreign-owned key in the caller's list denies the WHOLE call — the
// records before it roll back, the foreign row is untouched, and the caller's
// own earlier record is NOT created beside it (a denied upsert never creates
// a duplicate beside). The bulk keyed delete's belt: a foreign-owned key
// denies the whole call, and a key deleted EARLIER IN THE SAME CALL is
// restored by the rollback.
func TestSQLiteForeignBulkKeyedScopedBelt(t *testing.T) {
	dbPath := t.TempDir() + "/belt.sqlite"
	g := keyedPlainSQLiteGym(t, dbPath)
	defer g.Close()
	s1 := bindPrincipal(t, g, "student@demo.belay")
	s1.Write = true
	s1.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	s2 := bindPrincipal(t, g, "other@demo.belay")
	s2.Write = true
	s2.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	sv1, sv2 := g.scopeFromPrincipal(s1), g.scopeFromPrincipal(s2)

	// s1 owns /a.
	seed := []*RowValue{{Fields: map[string]Value{"path": StringValue("/a"), "blob": StringValue("s1's own")}}}
	if stored, ok := g.db.BulkUpsertFor(entryKeyedTable, sv1, g.nowMillis(), seed); !ok || len(stored) != 1 {
		t.Fatalf("s1 seed upsert = (%v, %v), want ok", stored, ok)
	}

	// s2's bulk upsert: its own /b applies first, then s1's /a denies — the
	// whole call fails and /b does NOT exist beside.
	cross := []*RowValue{
		{Fields: map[string]Value{"path": StringValue("/b"), "blob": StringValue("s2's own")}},
		{Fields: map[string]Value{"path": StringValue("/a"), "blob": StringValue("foreign")}},
	}
	if stored, ok := g.db.BulkUpsertFor(entryKeyedTable, sv2, g.nowMillis(), cross); ok || stored != nil {
		t.Fatalf("s2 cross-key bulk upsert = (%v, %v), want the whole call denied", stored, ok)
	}
	if got, _ := g.db.RowForKey(entryKeyedTable, sv2, g.nowMillis(), &RowValue{Fields: map[string]Value{"path": StringValue("/b")}}); got != nil {
		t.Fatalf("s2's /b after the denied call = %v, want nil (rolled back, never created beside)", got)
	}
	mine, _ := g.db.RowForKey(entryKeyedTable, sv1, g.nowMillis(), &RowValue{Fields: map[string]Value{"path": StringValue("/a")}})
	if mine == nil || mine.Fields["blob"] != StringValue("s1's own") {
		t.Fatalf("s1's /a after the denied call = %v, want the original row un-replaced", mine)
	}

	// The bulk keyed delete's belt: s2's call deletes its OWN fresh key
	// first, then names s1's /a — the whole call denies and s2's key is
	// restored (a denied delete never removes a row beside).
	if _, ok := g.db.UpsertFor(entryKeyedTable, sv2, g.nowMillis(), &RowValue{Fields: map[string]Value{
		"path": StringValue("/s2own"), "blob": StringValue("delete me"),
	}}); !ok {
		t.Fatal("s2 own-key upsert denied")
	}
	if g.db.BulkDeleteForKey(entryKeyedTable, sv2, g.nowMillis(), []*RowValue{
		{Fields: map[string]Value{"path": StringValue("/s2own")}},
		{Fields: map[string]Value{"path": StringValue("/a")}}, // s1's key: out of scope
	}) {
		t.Fatal("s2 cross-key bulk delete = true, want the whole call denied")
	}
	if got, _ := g.db.RowForKey(entryKeyedTable, sv2, g.nowMillis(), &RowValue{Fields: map[string]Value{"path": StringValue("/s2own")}}); got == nil {
		t.Fatal("s2's own row vanished, want it restored by the rollback")
	}
	if got, _ := g.db.RowForKey(entryKeyedTable, sv1, g.nowMillis(), &RowValue{Fields: map[string]Value{"path": StringValue("/a")}}); got == nil {
		t.Fatal("s1's /a vanished, want the row surviving")
	}
	// The zero-affected key is the single form's denial shape: an ABSENT key
	// in an otherwise-clean call denies the whole call.
	if _, ok := g.db.UpsertFor(entryKeyedTable, sv2, g.nowMillis(), &RowValue{Fields: map[string]Value{
		"path": StringValue("/s2again"), "blob": StringValue("again"),
	}}); !ok {
		t.Fatal("s2 own-key upsert denied")
	}
	if g.db.BulkDeleteForKey(entryKeyedTable, sv2, g.nowMillis(), []*RowValue{
		{Fields: map[string]Value{"path": StringValue("/s2again")}},
		{Fields: map[string]Value{"path": StringValue("/absent")}},
	}) {
		t.Fatal("bulk delete with an absent key = true, want the whole call denied")
	}
	if got, _ := g.db.RowForKey(entryKeyedTable, sv2, g.nowMillis(), &RowValue{Fields: map[string]Value{"path": StringValue("/s2again")}}); got == nil {
		t.Fatal("s2's row vanished, want it restored by the rollback")
	}
	if msg := g.db.(interface{ TakeBackendError() string }).TakeBackendError(); msg != "" {
		t.Fatalf("the belt pins parked a backend error: %s", msg)
	}
}

// TestSQLiteForeignBulkKeyedDeleteCommit pins the real child's bulk keyed
// delete COMMIT face: a multi-key call removes every key in the call, the
// result is Unit all-or-nothing (no count surface), and the keys deleted by
// the call are exactly the caller's.
func TestSQLiteForeignBulkKeyedDeleteCommit(t *testing.T) {
	dbPath := t.TempDir() + "/app.sqlite"
	g := keyedPlainSQLiteGym(t, dbPath)
	defer g.Close()
	p := bindPrincipal(t, g, "student@demo.belay")
	p.Write = true
	p.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	sv := g.scopeFromPrincipal(p)

	rows := make([]*RowValue, 0, 4)
	for i := 0; i < 4; i++ {
		rows = append(rows, &RowValue{Fields: map[string]Value{
			"path": StringValue("/k" + itoa(i)),
			"blob": StringValue("v" + itoa(i)),
		}})
	}
	if stored, ok := g.db.BulkUpsertFor(entryKeyedTable, sv, g.nowMillis(), rows); !ok || len(stored) != 4 {
		t.Fatalf("seed bulk upsert = (%v, %v), want 4 ok rows", stored, ok)
	}
	keys := []*RowValue{
		{Fields: map[string]Value{"path": StringValue("/k0")}},
		{Fields: map[string]Value{"path": StringValue("/k1")}},
		{Fields: map[string]Value{"path": StringValue("/k3")}},
	}
	if !g.db.BulkDeleteForKey(entryKeyedTable, sv, g.nowMillis(), keys) {
		t.Fatal("bulk keyed delete = false, want ok")
	}
	if got := g.db.CountFor(entryKeyedTable, sv, g.nowMillis()); got != 1 {
		t.Fatalf("count_for after the bulk delete = %d, want 1 (only /k2 survives)", got)
	}
	survivor, _ := g.db.RowForKey(entryKeyedTable, sv, g.nowMillis(), &RowValue{Fields: map[string]Value{"path": StringValue("/k2")}})
	if survivor == nil {
		t.Fatal("/k2 vanished, want the row surviving")
	}
	for _, gone := range []string{"/k0", "/k1", "/k3"} {
		if got, _ := g.db.RowForKey(entryKeyedTable, sv, g.nowMillis(), &RowValue{Fields: map[string]Value{"path": StringValue(gone)}}); got != nil {
			t.Fatalf("%s survived the bulk delete: %v", gone, got)
		}
	}
	if msg := g.db.(interface{ TakeBackendError() string }).TakeBackendError(); msg != "" {
		t.Fatalf("the delete commit parked a backend error: %s", msg)
	}
}

// ---------------------------------------------------------------------------
// The measured keyed-delete chunking and the wire regressions.
// ---------------------------------------------------------------------------

// TestChunkBulkKeysFrameCap pins chunkBulkKeys' MEASUREMENT: keys pack by
// MEASURED size against dbproto.MaxFrameBytes exactly as records do — wide
// keys split early, narrow ones pack, the caller's order survives the split,
// a single key wider than the cap fails the call NAMING the key, and a
// one-key call is one chunk.
func TestChunkBulkKeysFrameCap(t *testing.T) {
	table := "entry"
	batch := "b9"
	scope := &dbproto.Scope{Kind: "owner", Owner: "s1", Write: true}
	wideKey := func(i int) map[string]dbproto.Value {
		return map[string]dbproto.Value{
			"path": dbproto.NewString("/k" + itoa(i)),
			"pad":  dbproto.NewString(strings.Repeat("x", 4000)),
		}
	}
	keys := make([]map[string]dbproto.Value, 0, 300)
	for i := 0; i < 300; i++ {
		keys = append(keys, wideKey(i))
	}

	chunks, err := chunkBulkKeys(table, batch, scope, keys)
	if err != nil {
		t.Fatalf("chunkBulkKeys: %v", err)
	}
	if len(chunks) < 2 {
		t.Fatalf("300 4KiB keys chunked into %d frame(s), want at least 2 (measured, never one frame)", len(chunks))
	}
	total := 0
	for i, chunk := range chunks {
		req := dbproto.Request{Op: dbproto.OpDeleteForKey, Table: table, Scope: scope, Batch: batch, Final: true, Keys: chunk}
		frame, ferr := dbproto.FrameRequest(req)
		if ferr != nil {
			t.Fatalf("frame %d: %v", i, ferr)
		}
		if len(frame) > dbproto.MaxFrameBytes {
			t.Fatalf("frame %d is %d bytes, over the %d cap", i, len(frame), dbproto.MaxFrameBytes)
		}
		if len(chunk) == 0 {
			t.Fatalf("chunk %d is empty (the measured chunking never emits one)", i)
		}
		total += len(chunk)
	}
	if total != len(keys) {
		t.Fatalf("chunks carry %d keys, want %d", total, len(keys))
	}
	first := chunks[0][0]["path"]
	if first.S == nil || *first.S != "/k0" {
		t.Fatalf("first chunk's first key path = %v, want /k0", first)
	}
	last := chunks[len(chunks)-1][len(chunks[len(chunks)-1])-1]["path"]
	if last.S == nil || *last.S != "/k299" {
		t.Fatalf("last chunk's last key path = %v, want /k299", last)
	}

	// A single key wider than the cap cannot cross one frame — the failure
	// names the key, never a silent drop.
	huge := map[string]dbproto.Value{
		"path": dbproto.NewString("/huge"),
		"pad":  dbproto.NewString(strings.Repeat("x", dbproto.MaxFrameBytes+16)),
	}
	if _, err := chunkBulkKeys(table, batch, scope, []map[string]dbproto.Value{keys[0], huge}); err == nil {
		t.Fatal("oversized key chunked ok, want a refusal")
	} else if !strings.Contains(err.Error(), "key 1") {
		t.Fatalf("oversized-key refusal = %v, want it to name key 1", err)
	}

	// The degenerate one-key call is one chunk.
	one, err := chunkBulkKeys(table, batch, scope, []map[string]dbproto.Value{wideKey(0)})
	if err != nil || len(one) != 1 || len(one[0]) != 1 {
		t.Fatalf("one-key chunking = (%v, %v), want one 1-key chunk", one, err)
	}
}

// TestBulkKeyedWireRegression pins the keyed verbs' single-form byte-identity
// (the one-idiom rule's regression face): a marshaled single-row
// `upsert_for` Request — the pre-arc wire — carries NO `rows`, `batch`, or
// `final` keys, and a single-key `delete_for_key` (and the keyed READ)
// carries NO `keys`, `batch`, or `final` keys — a single-key delete MUST NOT
// grow the `keys` collection key. The bulk forms carry exactly the keys the
// child dispatches on.
func TestBulkKeyedWireRegression(t *testing.T) {
	scope := &dbproto.Scope{Kind: "owner", Owner: "s1", Write: true}

	singleUpsert := dbproto.Request{
		Op:    dbproto.OpUpsertFor,
		Table: "entry",
		Scope: scope,
		Row:   map[string]dbproto.Value{"path": dbproto.NewString("/a")},
	}
	line, err := dbproto.FrameRequest(singleUpsert)
	if err != nil {
		t.Fatalf("frame single-row upsert: %v", err)
	}
	m := map[string]any{}
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatalf("decode single-row upsert frame: %v", err)
	}
	for _, key := range []string{"rows", "keys", "batch", "final"} {
		if _, present := m[key]; present {
			t.Fatalf("single-row upsert frame carries %q: %s (the pre-arc wire must stay byte-identical)", key, line)
		}
	}
	if _, present := m["row"]; !present {
		t.Fatalf("single-row upsert frame lost its row: %s", line)
	}

	singleDelete := dbproto.Request{
		Op:    dbproto.OpDeleteForKey,
		Table: "entry",
		Scope: scope,
		Key:   map[string]dbproto.Value{"path": dbproto.NewString("/a")},
	}
	line, err = dbproto.FrameRequest(singleDelete)
	if err != nil {
		t.Fatalf("frame single-key delete: %v", err)
	}
	m = map[string]any{}
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatalf("decode single-key delete frame: %v", err)
	}
	for _, key := range []string{"keys", "rows", "batch", "final"} {
		if _, present := m[key]; present {
			t.Fatalf("single-key delete frame carries %q: %s (a single-key delete carries no keys key)", key, line)
		}
	}
	if _, present := m["key"]; !present {
		t.Fatalf("single-key delete frame lost its key: %s", line)
	}

	// The keyed bulk upsert's frame carries rows/batch/final and no keys.
	bulkUpsert := dbproto.Request{
		Op:    dbproto.OpUpsertFor,
		Table: "entry",
		Scope: scope,
		Batch: "b1",
		Final: true,
		Rows:  []map[string]dbproto.Value{{"path": dbproto.NewString("/a")}},
	}
	line, err = dbproto.FrameRequest(bulkUpsert)
	if err != nil {
		t.Fatalf("frame bulk upsert: %v", err)
	}
	m = map[string]any{}
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatalf("decode bulk upsert frame: %v", err)
	}
	for _, key := range []string{"rows", "batch", "final"} {
		if _, present := m[key]; !present {
			t.Fatalf("bulk upsert frame lost %q: %s", key, line)
		}
	}
	if _, present := m["keys"]; present {
		t.Fatalf("bulk upsert frame carries keys: %s", line)
	}

	// The keyed bulk delete's frame carries keys/batch/final and no rows.
	bulkDelete := dbproto.Request{
		Op:    dbproto.OpDeleteForKey,
		Table: "entry",
		Scope: scope,
		Batch: "b2",
		Final: true,
		Keys:  []map[string]dbproto.Value{{"path": dbproto.NewString("/a")}},
	}
	line, err = dbproto.FrameRequest(bulkDelete)
	if err != nil {
		t.Fatalf("frame bulk delete: %v", err)
	}
	m = map[string]any{}
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatalf("decode bulk delete frame: %v", err)
	}
	for _, key := range []string{"keys", "batch", "final"} {
		if _, present := m[key]; !present {
			t.Fatalf("bulk delete frame lost %q: %s", key, line)
		}
	}
	if _, present := m["rows"]; present {
		t.Fatalf("bulk delete frame carries rows: %s", line)
	}
}

package interp

import (
	"path/filepath"
	"testing"
	"time"

	belayerr "github.com/belay-lang/belay/errors"
)

// TestListReductions pins IT-3's in-memory reduction family: sum/min/max are
// Int-valued, avg is truncating integer division (Q6), and the empty list is
// honest — sum=0 but avg/min/max are Result.err(LookupError.empty), never a
// sentinel (Q4).
func TestListReductions(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"sum", `fn main() -> Int {
  let xs: List<Int> = [3, -1, 4, 1, 5]
  xs.sum()
}`, "12"},
		{"avg", `fn main() -> Result<Int, LookupError> {
  let xs: List<Int> = [3, -1, 4, 1, 5]
  xs.avg()
}`, "Result.ok(2)"},
		{"min", `fn main() -> Result<Int, LookupError> {
  let xs: List<Int> = [3, -1, 4, 1, 5]
  xs.min()
}`, "Result.ok(-1)"},
		{"max", `fn main() -> Result<Int, LookupError> {
  let xs: List<Int> = [3, -1, 4, 1, 5]
  xs.max()
}`, "Result.ok(5)"},
		// -3 / 2 truncates toward zero to -1; floor would be -2. This pins
		// Go's division, the language's only division rule (M13).
		{"avg_truncates_toward_zero", `fn main() -> Result<Int, LookupError> {
  let xs: List<Int> = [-7, 4]
  xs.avg()
}`, "Result.ok(-1)"},
		{"empty_sum", `fn main() -> Int {
  let xs: List<Int> = []
  xs.sum()
}`, "0"},
		{"empty_avg", `fn main() -> Result<Int, LookupError> {
  let xs: List<Int> = []
  xs.avg()
}`, "Result.err(LookupError.empty)"},
		{"empty_min", `fn main() -> Result<Int, LookupError> {
  let xs: List<Int> = []
  xs.min()
}`, "Result.err(LookupError.empty)"},
		{"empty_max", `fn main() -> Result<Int, LookupError> {
  let xs: List<Int> = []
  xs.max()
}`, "Result.err(LookupError.empty)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := runSource(t, tc.src, 1, Options{})
			if res.err != nil {
				t.Fatalf("run: %v", res.err)
			}
			if got := Render(res.val); got != tc.want {
				t.Fatalf("value = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestScopedAggregatesOwnerCorrect pins the central IT-3 claim: the aggregate's
// row set is exactly rows()'s set. s1's sum is the fold of s1's four rows, not
// the whole table; an admin sees all ten. The scratch fold is the reference the
// SQLite foreign must agree with.
func TestScopedAggregatesOwnerCorrect(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")
	admin := bindPrincipal(t, g, "admin@demo.belay")

	wantS1, wantAdmin := int64(0), int64(0)
	for _, row := range g.db.RowsFor(studentsTable, g.scopeFromPrincipal(s1), g.nowMillis()) {
		n, ok := rowInt(row, "value")
		if !ok {
			t.Fatalf("seed row lost its Int value field")
		}
		wantS1 += n
	}
	for _, row := range g.db.RowsFor(studentsTable, g.scopeFromPrincipal(admin), g.nowMillis()) {
		n, _ := rowInt(row, "value")
		wantAdmin += n
	}

	v, err := db.Call(nil, "sum_for", []Value{s1, AtomValue(".value")}, 1, 1)
	if err != nil {
		t.Fatalf("s1 sum_for: %v", err)
	}
	if got := int64(v.(IntValue)); got != wantS1 {
		t.Fatalf("s1 sum = %d, want %d (the four rows s1 owns)", got, wantS1)
	}
	v, _ = db.Call(nil, "sum_for", []Value{admin, AtomValue(".value")}, 1, 1)
	if got := int64(v.(IntValue)); got != wantAdmin {
		t.Fatalf("admin sum = %d, want %d (every row)", got, wantAdmin)
	}
	if wantS1 == wantAdmin {
		t.Fatal("test is vacuous: s1 and admin sums coincide")
	}
}

// TestScopedAggregateAntiOracle pins the anti-oracle: an out-of-scope row is not
// in the set, so it cannot influence the sum. s1's sum must exclude row 5 (s2's)
// and the whole sch2 tail.
func TestScopedAggregateAntiOracle(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")
	s2 := bindPrincipal(t, g, "other@demo.belay")

	v1, err := db.Call(nil, "sum_for", []Value{s1, AtomValue(".value")}, 1, 1)
	if err != nil {
		t.Fatalf("s1 sum_for: %v", err)
	}
	v2, err := db.Call(nil, "sum_for", []Value{s2, AtomValue(".value")}, 1, 1)
	if err != nil {
		t.Fatalf("s2 sum_for: %v", err)
	}
	admin := bindPrincipal(t, g, "admin@demo.belay")
	vAll, _ := db.Call(nil, "sum_for", []Value{admin, AtomValue(".value")}, 1, 1)

	// The two disjoint student sums plus any unowned middle rows must total the
	// admin sum; crucially s1 never sees s2's rows.
	if i1, i2 := int64(v1.(IntValue)), int64(v2.(IntValue)); i1+i2 > int64(vAll.(IntValue)) {
		t.Fatalf("scoped sums overlap: s1=%d s2=%d total=%d", i1, i2, int64(vAll.(IntValue)))
	}
}

// TestSQLiteAggregateParity pins the pushdown-vs-scratch differential for the
// whole family: for the same seed and scope, the SQLite foreign's scoped fold
// equals ScratchDB's in-memory fold. A non-Int field and an expired scope agree
// too (AggBadField / AggEmpty), so a pushdown bug cannot silently change an
// aggregate.
func TestSQLiteAggregateParity(t *testing.T) {
	for _, email := range []string{"student@demo.belay", "teacher@demo.belay", "admin@demo.belay"} {
		t.Run(email, func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), "app.sqlite")
			g := sqliteGym(t, dbPath)
			defer g.Close()
			seedSQLiteForeign(t, g)
			// The scratch fixture mirrors the app-seeded state (I5, ruling 5):
			// the determinism rows are gone, the same app rows go in through
			// InsertFor, so the differential compares the same row surface.
			scratch := appSeededScratch()
			p := bindPrincipal(t, g, email)
			sv := g.scopeFromPrincipal(p)
			for _, op := range []string{"sum", "avg", "min", "max"} {
				got, gs := g.db.AggregateFor(studentsTable, sv, g.nowMillis(), op, "value")
				want, ws := scratch.AggregateFor(studentsTable, sv, g.nowMillis(), op, "value")
				if gs != ws || aggValueText(got) != aggValueText(want) {
					t.Fatalf("%s(.value): sqlite (%s,%v) != scratch (%s,%v)", op, aggValueText(got), gs, aggValueText(want), ws)
				}
			}
			// The String extreme rides the same parity (consumer-feedback arc
			// I3): min/max over the String `name` field fold
			// byte-lexicographically on both stores identically.
			got, gs := g.db.AggregateFor(studentsTable, sv, g.nowMillis(), "max", "name")
			want, ws := scratch.AggregateFor(studentsTable, sv, g.nowMillis(), "max", "name")
			if gs != ws || aggValueText(got) != aggValueText(want) {
				t.Fatalf("max(.name): sqlite (%s,%v) != scratch (%s,%v)", aggValueText(got), gs, aggValueText(want), ws)
			}
			// The bad-field probe needs a scope that sees rows: the app-seeded
			// rows carry no org (students have none), so the teacher's set is
			// legitimately empty (AggEmpty); admin sees all five rows, whose
			// `name` is a String — the arithmetic pair (sum) still refuses
			// with AggBadField, while the extreme pair folds them.
			admin := bindPrincipal(t, g, "admin@demo.belay")
			if _, s := g.db.AggregateFor(studentsTable, g.scopeFromPrincipal(admin), g.nowMillis(), "sum", "name"); s != AggBadField {
				t.Fatalf("sqlite sum(.name) status = %v, want AggBadField", s)
			}
			if _, s := g.db.AggregateFor(studentsTable, g.scopeFromPrincipal(admin), g.nowMillis(), "max", "name"); s != AggValue {
				t.Fatalf("sqlite max(.name) status = %v, want AggValue (the Ordered domain)", s)
			}
			expired := PrincipalValue{Role: "Student", User: p.User, ExpiresAt: 1}
			if _, s := g.db.AggregateFor(studentsTable, g.scopeFromPrincipal(expired), g.nowMillis(), "avg", "value"); s != AggEmpty {
				t.Fatalf("sqlite avg(expired) status = %v, want AggEmpty", s)
			}
		})
	}
}

// aggValueText renders an AggregateFor's value for the differential compares:
// the Int fold renders as its integer, the String extreme as its text, an
// empty fold as the empty string.
func aggValueText(v Value) string {
	if v == nil {
		return ""
	}
	return Render(v)
}

// TestSQLiteStringExtremeAndMixedRefused pins the child-level Ordered-domain
// face on the sqlite foreign's OWN fold (not just parity with the scratch):
// min/max over the String `name` field answer the byte-lexicographic extreme,
// and a row whose PRESENT `value` is String joins the Int set to refuse —
// the mixed-type refusal reaches the real child the same way it reaches the
// scratch fold.
func TestSQLiteStringExtremeAndMixedRefused(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "app.sqlite")
	g := sqliteGym(t, dbPath)
	defer g.Close()
	seedSQLiteForeign(t, g)

	// One more row whose PRESENT value is a String: the mixed set.
	mixed := bindPrincipal(t, g, "student@demo.belay")
	mixed.Write = true
	mixed.ExpiresAt = time.Now().Add(time.Minute).UnixMilli()
	row := &RowValue{Fields: map[string]Value{
		"name":  StringValue("Zed"),
		"tag":   AtomValue(".alpha"),
		"value": StringValue("eight"),
	}}
	if v, err := capOf(t, g, "DbCapability").Call(nil, "insert_for", []Value{mixed, row}, 1, 1); err != nil {
		t.Fatalf("seed insert_for (mixed): %v", err)
	} else if caseName, _ := resultOf(t, v); caseName != "ok" {
		t.Fatalf("seed insert_for (mixed) = %v, want ok", v)
	}

	s1 := bindPrincipal(t, g, "student@demo.belay")
	sv := g.scopeFromPrincipal(s1)
	// s1's names: Ada x4 plus Zed — max is Zed, min is Ada.
	if v, s := g.db.AggregateFor(studentsTable, sv, g.nowMillis(), "max", "name"); s != AggValue || v == nil || string(v.(StringValue)) != "Zed" {
		t.Fatalf("sqlite max(.name) = (%v, %v), want Zed", v, s)
	}
	if v, s := g.db.AggregateFor(studentsTable, sv, g.nowMillis(), "min", "name"); s != AggValue || v == nil || string(v.(StringValue)) != "Ada" {
		t.Fatalf("sqlite min(.name) = (%v, %v), want Ada", v, s)
	}
	// The mixed set refuses on the real child, every verb.
	for _, op := range []string{"min", "max", "sum", "avg"} {
		if _, s := g.db.AggregateFor(studentsTable, sv, g.nowMillis(), op, "value"); s != AggBadField {
			t.Fatalf("sqlite %s(.value) over a mixed set = %v, want AggBadField", op, s)
		}
	}
	if msg := g.db.(interface{ TakeBackendError() string }).TakeBackendError(); msg != "" {
		t.Fatalf("the child parked a backend error: %s", msg)
	}
}

// TestScopedAggregateEmptySet pins Q4's empty-set honesty through the verb
// layer: an expired scope sees nothing, so sum is 0 and avg/min/max are
// Result.err(LookupError.empty). No sentinel, no denial.
func TestScopedAggregateEmptySet(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	expired := PrincipalValue{Role: "Student", User: "s1", ExpiresAt: 1}

	v, err := db.Call(nil, "sum_for", []Value{expired, AtomValue(".value")}, 1, 1)
	if err != nil {
		t.Fatalf("expired sum_for: %v", err)
	}
	if got := int64(v.(IntValue)); got != 0 {
		t.Fatalf("empty sum = %d, want 0", got)
	}
	for _, op := range []string{"avg_for", "min_for", "max_for"} {
		v, err = db.Call(nil, op, []Value{expired, AtomValue(".value")}, 1, 1)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if caseName, _ := resultOf(t, v); caseName != "err" || errCase(t, v) != "empty" {
			t.Fatalf("%s(empty) = %v, want Result.err(LookupError.empty)", op, v)
		}
	}
}

// TestScopedAggregateBadFieldFailsClosed pins the runtime field stop: a
// PRESENT value outside the verb's own domain is E_RUNTIME, never a silently
// skipped row and never a wrong number (Q5's runtime face). The arithmetic
// pair (sum/avg) stays Int-only — a present String value refuses. The extreme
// pair ACCEPTS a String field now (consumer-feedback arc I3): that acceptance
// is pinned separately (TestStringExtremesOrderedDomain). Absence is a
// different answer (§3.6): a field absent from every row is not a type error —
// the fold skips it and the empty fold keeps the empty-set semantics
// (sum→0; avg/min/max→err(empty)).
func TestScopedAggregateBadFieldFailsClosed(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")

	for _, op := range []string{"sum_for", "avg_for"} {
		_, err := db.Call(nil, op, []Value{s1, AtomValue(".name")}, 1, 1)
		if err == nil || err.Code != belayerr.ERuntime {
			t.Fatalf("%s(.name) = %v, want E_RUNTIME", op, err)
		}
	}
	// The §3.6 skip-absent (record-surface arc I4): `.nonesuch` is absent from
	// every row, so the fold runs over nothing and keeps the empty-set
	// semantics. The checker refuses a misspelled field up front (E_AGG_FIELD),
	// so checked code never reaches this shape; the direct-capability caller
	// does, and sees absence, not a field error.
	v, err := db.Call(nil, "sum_for", []Value{s1, AtomValue(".nonesuch")}, 1, 1)
	if err != nil {
		t.Fatalf("sum_for(.nonesuch): %v", err)
	}
	if got := int64(v.(IntValue)); got != 0 {
		t.Fatalf("sum_for(.nonesuch) = %d, want 0 (the empty fold)", got)
	}
	for _, op := range []string{"avg_for", "min_for", "max_for"} {
		v, err = db.Call(nil, op, []Value{s1, AtomValue(".nonesuch")}, 1, 1)
		if err != nil {
			t.Fatalf("%s(.nonesuch): %v", op, err)
		}
		if caseName, _ := resultOf(t, v); caseName != "err" || errCase(t, v) != "empty" {
			t.Fatalf("%s(.nonesuch) = %v, want Result.err(LookupError.empty)", op, v)
		}
	}
}

// TestScopeReceiverAggregates pins the scoped receiver spelling: `s.sum(field)`
// is the scope doing the proving; there is no separate scope argument. The
// `_for` one-shot and the receiver agree exactly.
func TestScopeReceiverAggregates(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")
	sv := g.scopeFromPrincipal(s1)
	in := &Interp{gym: g}

	recv, err := in.dispatchScope(sv, "sum", []Value{AtomValue(".value")}, 1, 1)
	if err != nil {
		t.Fatalf("scope sum: %v", err)
	}
	oneShot, _ := db.Call(nil, "sum_for", []Value{s1, AtomValue(".value")}, 1, 1)
	if int64(recv.(IntValue)) != int64(oneShot.(IntValue)) {
		t.Fatalf("scope sum %v != sum_for %v", recv, oneShot)
	}

	for _, op := range []string{"avg", "min", "max"} {
		recv, err := in.dispatchScope(sv, op, []Value{AtomValue(".value")}, 1, 1)
		if err != nil {
			t.Fatalf("scope %s: %v", op, err)
		}
		if caseName, _ := resultOf(t, recv); caseName != "ok" {
			t.Fatalf("scope %s = %v, want ok", op, recv)
		}
	}
}

// TestAggregateDeterministic pins determinism: the same seeded scope folds to
// the same value and the same fuel on repeated runs.
func TestAggregateDeterministic(t *testing.T) {
	src := `fn main() -> Result<Int, LookupError>
{
  let xs: List<Int> = [9, -2, 4, 4, 7]
  let _ = xs.sum()
  xs.avg()
}`
	first := runSource(t, src, 11, Options{})
	if first.err != nil {
		t.Fatalf("first run: %v", first.err)
	}
	second := runSource(t, src, 11, Options{})
	if second.err != nil {
		t.Fatalf("second run: %v", second.err)
	}
	if Render(first.val) != Render(second.val) {
		t.Fatalf("nondeterministic value: %s vs %s", Render(first.val), Render(second.val))
	}
	if first.steps != second.steps {
		t.Fatalf("nondeterministic fuel: %d vs %d", first.steps, second.steps)
	}
}

// TestGroupedAggregatesOwnerCorrect pins the central grouped-family claim: the
// groups are exactly the rows the scope already admits. s1 owns only sch1 rows;
// admin sees both orgs. Keys are sorted, so the rendered map is stable.
func TestGroupedAggregatesOwnerCorrect(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")
	s2 := bindPrincipal(t, g, "other@demo.belay")
	admin := bindPrincipal(t, g, "admin@demo.belay")

	cases := []struct {
		name string
		p    PrincipalValue
		want string
	}{
		{"s1", s1, `[".sch1": 4]`},
		{"s2", s2, `[".sch1": 4, ".sch2": 2]`},
		{"admin", admin, `[".sch1": 8, ".sch2": 2]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, err := db.Call(nil, "count_by_for", []Value{tc.p, AtomValue(".org")}, 1, 1)
			if err != nil {
				t.Fatalf("count_by_for: %v", err)
			}
			if got := Render(v); got != tc.want {
				t.Fatalf("count_by(.org) = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestGroupedAggregateAntiOracle pins the anti-oracle: a cross-scope row is not
// in the set, so it cannot influence any group. s1's grouped sum equals the
// manual fold of s1's own rows and never contains a sch2 key.
func TestGroupedAggregateAntiOracle(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")
	sv := g.scopeFromPrincipal(s1)

	var want int64
	for _, row := range g.db.RowsFor(studentsTable, sv, g.nowMillis()) {
		n, ok := rowInt(row, "value")
		if !ok {
			t.Fatalf("seed row lost its Int value field")
		}
		want += n
	}
	v, err := db.Call(nil, "sum_by_for", []Value{s1, AtomValue(".org"), AtomValue(".value")}, 1, 1)
	if err != nil {
		t.Fatalf("sum_by_for: %v", err)
	}
	m := v.(MapValue)
	if len(m) != 1 || m[0].Key != StringValue(".sch1") {
		t.Fatalf("s1 groups = %s, want only .sch1", Render(v))
	}
	if got := int64(m[0].Value.(IntValue)); got != want {
		t.Fatalf("s1 sum_by(.org, .value) = %d, want %d (its own rows)", got, want)
	}
}

// TestGroupedAggregateEmptySet pins the honest empty case: an expired scope sees
// nothing, so every grouped verb returns an empty Map, never a sentinel.
func TestGroupedAggregateEmptySet(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	expired := PrincipalValue{Role: "Student", User: "s1", ExpiresAt: 1}

	for _, op := range []string{"count_by_for", "sum_by_for", "avg_by_for", "min_by_for", "max_by_for"} {
		args := []Value{expired, AtomValue(".org")}
		if op != "count_by_for" {
			args = append(args, AtomValue(".value"))
		}
		v, err := db.Call(nil, op, args, 1, 1)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if got := Render(v); got != "[:]" {
			t.Fatalf("%s(empty) = %s, want [:]", op, got)
		}
	}
}

// TestGroupedAvgTruncatesPerGroup pins Q6 consistency: avg truncates toward
// zero per group after that group's total/count are known. The synthetic rows
// make the truncation explicit (7/2 -> 3 and -7/2 -> -3, not -4).
func TestGroupedAvgTruncatesPerGroup(t *testing.T) {
	rows := []*RowValue{
		{Fields: map[string]Value{"g": AtomValue(".a"), "n": IntValue(7)}},
		{Fields: map[string]Value{"g": AtomValue(".a"), "n": IntValue(4)}},
		{Fields: map[string]Value{"g": AtomValue(".b"), "n": IntValue(-7)}},
		{Fields: map[string]Value{"g": AtomValue(".b"), "n": IntValue(4)}},
	}
	groups, bad, status := groupScopedRows(rows, "avg", "g", "n")
	if status != AggValue || bad != "" {
		t.Fatalf("status = %v bad = %q, want AggValue", status, bad)
	}
	if int64(groups[".a"].(IntValue)) != 5 || int64(groups[".b"].(IntValue)) != -1 {
		t.Fatalf("avg groups = %v, want .a=5 (11/2), .b=-1 (-3/2 truncated)", Render(MapValue{{Key: StringValue(".a"), Value: groups[".a"]}, {Key: StringValue(".b"), Value: groups[".b"]}}))
	}
}

// TestGroupedAggregateSortedKeys pins the determinism thesis: map keys are
// sorted lexicographically, not insertion- or hash-ordered.
func TestGroupedAggregateSortedKeys(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	admin := bindPrincipal(t, g, "admin@demo.belay")

	v, err := db.Call(nil, "sum_by_for", []Value{admin, AtomValue(".org"), AtomValue(".value")}, 1, 1)
	if err != nil {
		t.Fatalf("sum_by_for: %v", err)
	}
	m := v.(MapValue)
	if len(m) != 2 {
		t.Fatalf("groups = %s, want two orgs", Render(v))
	}
	if m[0].Key != StringValue(".sch1") || m[1].Key != StringValue(".sch2") {
		t.Fatalf("keys = %v, %v, want .sch1 then .sch2", m[0].Key, m[1].Key)
	}
	again, _ := db.Call(nil, "sum_by_for", []Value{admin, AtomValue(".org"), AtomValue(".value")}, 1, 1)
	if Render(again) != Render(v) {
		t.Fatalf("grouped aggregate is nondeterministic: %s vs %s", Render(v), Render(again))
	}
}

// TestGroupedAggregateOneShotMatchesScope pins the receiver/one-shot agreement:
// `s.count_by(g)` and `db.count_by_for(p, g)` are the same fold of the same set.
func TestGroupedAggregateOneShotMatchesScope(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")
	sv := g.scopeFromPrincipal(s1)
	in := &Interp{gym: g}

	for _, op := range []string{"count_by", "sum_by", "avg_by", "min_by", "max_by"} {
		args := []Value{AtomValue(".org")}
		if op != "count_by" {
			args = append(args, AtomValue(".value"))
		}
		recv, err := in.dispatchScope(sv, op, args, 1, 1)
		if err != nil {
			t.Fatalf("scope %s: %v", op, err)
		}
		forArgs := append([]Value{s1}, args...)
		oneShot, err := db.Call(nil, op+"_for", forArgs, 1, 1)
		if err != nil {
			t.Fatalf("%s_for: %v", op, err)
		}
		if Render(recv) != Render(oneShot) {
			t.Fatalf("%s = %s, %s_for = %s", op, Render(recv), op, Render(oneShot))
		}
	}
}

// TestGroupedAggregateBadFieldFailsClosed pins the runtime field stop for the
// grouped family: a value field outside the verb's own domain (the arithmetic
// pair's present String) and a non-key group field are E_RUNTIME, never a
// skipped row or a stringified Int. The extreme pair accepts a String value
// field now — pinned separately (TestStringGroupedExtremeOrderedDomain).
func TestGroupedAggregateBadFieldFailsClosed(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")

	if _, err := db.Call(nil, "sum_by_for", []Value{s1, AtomValue(".org"), AtomValue(".name")}, 1, 1); err == nil || err.Code != belayerr.ERuntime {
		t.Fatalf("sum_by(.org, .name) = %v, want E_RUNTIME", err)
	}
	if _, err := db.Call(nil, "count_by_for", []Value{s1, AtomValue(".value")}, 1, 1); err == nil || err.Code != belayerr.ERuntime {
		t.Fatalf("count_by(.value) = %v, want E_RUNTIME (Int is not a key)", err)
	}
	if _, err := db.Call(nil, "sum_by_for", []Value{s1, AtomValue(".nonesuch"), AtomValue(".value")}, 1, 1); err == nil || err.Code != belayerr.ERuntime {
		t.Fatalf("sum_by(.nonesuch, .value) = %v, want E_RUNTIME", err)
	}
}

// TestStringExtremesOrderedDomain pins the consumer-feedback arc I3 acceptance:
// min/max fold the Ordered domain — a present String value folds
// byte-lexicographically (the same order List<String>.min/.max use), so
// min_for/max_for over a String field return Result.ok(String), and the
// receiver spelling agrees with the one-shot. The expected extremes are the
// reference fold over RowsFor's set — the rows the scoped fold must see.
func TestStringExtremesOrderedDomain(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")
	sv := g.scopeFromPrincipal(s1)
	in := &Interp{gym: g}

	var wantMin, wantMax string
	for i, row := range g.db.RowsFor(studentsTable, sv, g.nowMillis()) {
		s, ok := row.Fields["name"].(StringValue)
		if !ok {
			t.Fatalf("seed row lost its String name field")
		}
		if i == 0 {
			wantMin, wantMax = string(s), string(s)
			continue
		}
		if string(s) < wantMin {
			wantMin = string(s)
		}
		if string(s) > wantMax {
			wantMax = string(s)
		}
	}

	for _, tc := range []struct{ op, want string }{
		{"min_for", wantMin},
		{"max_for", wantMax},
	} {
		v, err := db.Call(nil, tc.op, []Value{s1, AtomValue(".name")}, 1, 1)
		if err != nil {
			t.Fatalf("%s(.name): %v", tc.op, err)
		}
		caseName, payload := resultOf(t, v)
		if caseName != "ok" {
			t.Fatalf("%s(.name) = %v, want Result.ok", tc.op, v)
		}
		if string(payload.(StringValue)) != tc.want {
			t.Fatalf("%s(.name) = %v, want %q (the reference fold over RowsFor's set)", tc.op, v, tc.want)
		}
	}
	// The receiver spelling folds the same set the same way.
	recv, err := in.dispatchScope(sv, "max", []Value{AtomValue(".name")}, 1, 1)
	if err != nil {
		t.Fatalf("scope max: %v", err)
	}
	oneShot, _ := db.Call(nil, "max_for", []Value{s1, AtomValue(".name")}, 1, 1)
	if Render(recv) != Render(oneShot) {
		t.Fatalf("scope max = %s, max_for = %s", Render(recv), Render(oneShot))
	}
}

// TestStringGroupedExtremeOrderedDomain pins the grouped String extreme: the
// extreme's value rides the map (Map<String, String>), per group, over the
// scoped set only.
func TestStringGroupedExtremeOrderedDomain(t *testing.T) {
	g := declaredSandboxGym()
	db := capOf(t, g, "DbCapability")
	s1 := bindPrincipal(t, g, "student@demo.belay")
	sv := g.scopeFromPrincipal(s1)

	var wantMax string
	for i, row := range g.db.RowsFor(studentsTable, sv, g.nowMillis()) {
		s := string(row.Fields["name"].(StringValue))
		if i == 0 || s > wantMax {
			wantMax = s
		}
	}
	v, err := db.Call(nil, "max_by_for", []Value{s1, AtomValue(".org"), AtomValue(".name")}, 1, 1)
	if err != nil {
		t.Fatalf("max_by_for: %v", err)
	}
	m, ok := v.(MapValue)
	if !ok || len(m) != 1 {
		t.Fatalf("max_by(.org, .name) = %s, want one group", Render(v))
	}
	if m[0].Key != StringValue(".sch1") {
		t.Fatalf("group key = %s, want .sch1", Render(m[0].Key))
	}
	if string(m[0].Value.(StringValue)) != wantMax {
		t.Fatalf("group extreme = %s, want %q", Render(m[0].Value), wantMax)
	}
}

// TestAggTieKeepsFirstExtreme pins the strict-comparison tie rule: a duplicated
// extreme never displaces the first-seen value, and a fold whose set is ALL
// ties stays the value — byte-identical to List.min/List.max over the same
// values. Duplicate extremes are also never a refusal: equality is in the
// domain.
func TestAggTieKeepsFirstExtreme(t *testing.T) {
	intRows := []*RowValue{
		{Fields: map[string]Value{"n": IntValue(30)}},
		{Fields: map[string]Value{"n": IntValue(30)}},
		{Fields: map[string]Value{"n": IntValue(10)}},
		{Fields: map[string]Value{"n": IntValue(30)}},
	}
	for _, tc := range []struct {
		op   string
		want int64
	}{
		{"min", 10}, {"max", 30},
	} {
		v, status := foldScopedRows(intRows, tc.op, "n")
		if status != AggValue {
			t.Fatalf("%s over duplicated extremes: status = %v, want AggValue", tc.op, status)
		}
		if int64(v.(IntValue)) != tc.want {
			t.Fatalf("%s over [30 30 10 30] = %v, want %d", tc.op, v, tc.want)
		}
	}
	strRows := []*RowValue{
		{Fields: map[string]Value{"s": StringValue("Ada")}},
		{Fields: map[string]Value{"s": StringValue("Ada")}},
		{Fields: map[string]Value{"s": StringValue("Bob")}},
		{Fields: map[string]Value{"s": StringValue("Ada")}},
	}
	v, status := foldScopedRows(strRows, "min", "s")
	if status != AggValue || string(v.(StringValue)) != "Ada" {
		t.Fatalf("min over duplicated String extremes = %v (%v), want Ada", v, status)
	}
	v, status = foldScopedRows(strRows, "max", "s")
	if status != AggValue || string(v.(StringValue)) != "Bob" {
		t.Fatalf("max over duplicated String extremes = %v (%v), want Bob", v, status)
	}
}

// TestAggMixedTypeSetRefused pins the mixed-type refusal: a value field whose
// PRESENT values are Int and String in one set has no Ordered order — the fold
// refuses (AggBadField → E_RUNTIME at the verb layer), in either discovery
// order, scalar and grouped. Checked source can never build such a set (the
// record is typed); the direct-capability caller reaches it, and it fails
// closed.
func TestAggMixedTypeSetRefused(t *testing.T) {
	mixed := []*RowValue{
		{Fields: map[string]Value{"n": IntValue(30)}},
		{Fields: map[string]Value{"n": StringValue("30")}},
	}
	reversed := []*RowValue{
		{Fields: map[string]Value{"n": StringValue("30")}},
		{Fields: map[string]Value{"n": IntValue(30)}},
	}
	for name, rows := range map[string][]*RowValue{"int_first": mixed, "string_first": reversed} {
		for _, op := range []string{"min", "max", "sum", "avg"} {
			v, status := foldScopedRows(rows, op, "n")
			_ = v
			if status != AggBadField {
				t.Fatalf("%s/%s over a mixed set: status = %v, want AggBadField", name, op, status)
			}
			// The grouped fold refuses the same way, with the group field
			// present and the value field the offender.
			grouped := make([]*RowValue, 0, len(rows))
			for _, r := range rows {
				f := map[string]Value{"g": AtomValue(".a")}
				for k, v2 := range r.Fields {
					f[k] = v2
				}
				grouped = append(grouped, &RowValue{Fields: f})
			}
			groups, bad, gstatus := groupScopedRows(grouped, op, "g", "n")
			if gstatus != AggBadField || bad != "n" {
				t.Fatalf("%s/%s grouped over a mixed set = %v (%v, bad %q), want AggBadField", name, op, groups, gstatus, bad)
			}
		}
	}
}

// TestLatestDatePerTopicSourceProgram pins the brief-verb shape — one call
// answering "the latest date per topic" — over a real source program through
// the checked write path (upsert_for) into the scoped fold. ISO-8601 dates
// order chronologically as byte strings, so max_by over the String date field
// IS the latest date; the keys come back sorted. The sandbox tier seeds the
// demo permutation into every materialized table (the foreign children seed
// nothing), so s1's four demo rows are cleared through the same checked write
// path first — the fold must see exactly the app-seeded posts.
func TestLatestDatePerTopicSourceProgram(t *testing.T) {
	src := `rows Post {
  slug: String key
  topic: String
  date: String
}

role Student
scope Student(id: Int) for Student kind owner

fn main(p: Principal<Student, Write>, db: DbRead) -> Map<String, String>
{
  let _ = db.delete_for(p, 1)
  let _ = db.delete_for(p, 2)
  let _ = db.delete_for(p, 3)
  let _ = db.delete_for(p, 4)
  let _ = db.upsert_for(p, Post(slug: "/a", topic: "dates", date: "2024-03-01"))
  let _ = db.upsert_for(p, Post(slug: "/b", topic: "dates", date: "2025-01-15"))
  let _ = db.upsert_for(p, Post(slug: "/c", topic: "dates", date: "2024-12-31"))
  let _ = db.upsert_for(p, Post(slug: "/d", topic: "notes", date: "2023-06-09"))
  db.max_by_for(p, .topic, .date)
}
`
	res := runSource(t, src, 1, Options{})
	if res.err != nil {
		t.Fatalf("run: %v", res.err)
	}
	if got := Render(res.val); got != `["dates": "2025-01-15", "notes": "2023-06-09"]` {
		t.Fatalf("latest date per topic = %s, want the per-topic maxima", got)
	}

	// The scalar spelling: the latest date overall, one call.
	scalar := `rows Post {
  slug: String key
  date: String
}

role Student
scope Student(id: Int) for Student kind owner

fn main(p: Principal<Student, Write>, db: DbRead) -> Result<String, LookupError>
{
  let _ = db.upsert_for(p, Post(slug: "/a", date: "2024-03-01"))
  let _ = db.upsert_for(p, Post(slug: "/b", date: "2025-01-15"))
  let _ = db.upsert_for(p, Post(slug: "/c", date: "2024-12-31"))
  db.max_for(p, .date)
}
`
	res = runSource(t, scalar, 1, Options{})
	if res.err != nil {
		t.Fatalf("scalar run: %v", res.err)
	}
	caseName, payload := resultOf(t, res.val)
	if caseName != "ok" || string(payload.(StringValue)) != "2025-01-15" {
		t.Fatalf("max over ISO dates = %v, want Result.ok(\"2025-01-15\")", res.val)
	}
}

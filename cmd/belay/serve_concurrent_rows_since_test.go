package main

// The V-1 pin (verification-concerns.md V-1, owner ruling 2026-12-24): the
// rows_since boundary — NAMED in GRAMMAR.md's serve-concurrency section and
// db.md's posture, and PINNED here as a deterministic-interleaving test.
//
// The boundary: `rows_since(t)` is a time-window query whose result depends on
// the request's admission position relative to other requests' writes — the
// one verb whose answer is not a function of its inputs and the store's
// settled state alone. The dependence runs through the store's own
// serialization: a write's `created_at` stamp is the FOREIGN CHILD's own
// clock read at the moment the write's db call executes (the foreign clock is
// authoritative — a MAC'd claim must not carry a caller `now`), and a read's
// window is the bound its own request carries. Under a freely-overlapping
// serve, which writes a read observes and which stamps a write receives
// depend on when the bodies' db calls land — the goroutine schedule. Both are
// the database's own time semantics, identical to what a serial server
// serving the same interleaving would produce — legal, and invisible to a
// parity net that cannot see time. That is why the boundary is NAMED rather
// than claimed away.
//
// THE PIN. The ruling: run the same σ twice on two fresh runtimes and assert
// identical rows_since results GIVEN the identical admission order — the
// goroutine lottery excluded because the harness doesn't use it. This
// harness's admission FIFO is therefore DRAINED, deliberately: each request
// is dispatched only after the previous one's RESPONSE arrived, so admission
// order ≡ execution order — the harness owns the whole order, not just the
// mints, and a read's result is exactly the writes admitted before it. (The
// streams/db phases in serve_concurrent_test.go own the free-overlap story:
// their outcomes are schedule-invariant by construction — disjoint scopes and
// position-seeded streams; a window read's stamps are not, which is exactly
// the named boundary.) A monitor witnesses the drain: the admission gate
// never held two bodies at once, so the pin's claim is checked, not asserted
// in a comment.
//
// The script makes the boundary itself visible, not just the reproducibility:
// two IDENTICAL window requests at different σ positions legally observe
// different results (a write is admitted between them), while two reads that
// must not see the future observe none — under the owned order a read's
// window bound at its own `time.now()` observing is strictly later than every
// stamp an earlier request's write received. The twice-run comparison then
// shows the results depend ONLY on σ: the same σ through a second fresh
// runtime is byte-identical. The schedule never leaks in beyond the admission
// order — the boundary is admission-position-observable and pinned
// reproducible; the deeper snapshot-semantics fork (a request's window sees
// exactly the writes admitted before it, as a PRODUCTION semantic rather than
// a harness discipline) is recorded as deferred in GRAMMAR.md.

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// rowsSinceFarFuture is the empty window's bound: an epoch-millis value no
// realistic stamp can reach, so the window answers 0 on any store — the range
// clause honored, pinned deterministic.
const rowsSinceFarFuture = int64(9999999999999)

// rowsSinceFixture is the pin's program: the serve_db shape (the seeded demo
// identity, the CSRF elevation, the app-source bulk seed) plus the two
// time-window routes the boundary is about. The window bound is either the
// request's own path parameter or the route's own time.now() reading, so the
// harness can select windows whose answers the owned order predicts.
const rowsSinceFixture = `module window_db exposing ()

role Student
scope Student(id: Int) for Student

rows Students {
  name: String
  value: Int
}

foreign trusted go.sqlite
  (op: String) -> Row
  engine: go.sqlite

route POST /login public
  (session: Session<Guest>, email: Tainted<String>, secret: Tainted<String>,
   identity: IdentityCapability) -> Result<Session<R>, AuthError>
{
  let checked = identity.verify(email, secret)
  dispatch checked on Result {
    when ok(p) { identity.login(p) }
    when err(e) { Result.err(e) }
  }
}

route POST /csrf public
  (session: Session<Guest>, token: Tainted<String>,
   identity: IdentityCapability) -> Result<Session<R, Write>, AuthError>
{
  identity.verify_csrf(session, token)
}

# The app-source seed (the serve_db spelling): ONE bulk call, four rows, the
# store stamps id/owner/created_at from the write scope. Running it twice adds
# another batch — which is what makes the windows below position-observable.
route POST /student/seed
  (p: Principal<Student, Write>, db: DbRead) -> Int
{
  let _ = db.insert_for(p, [Students(name: "Ada", value: 10), Students(name: "Babbage", value: 20), Students(name: "Curie", value: 30), Students(name: "Dijkstra", value: 40)])
  let s = Students.scoped(p)
  s.count()
}

# R2: the scoped range query, the bound carried by the request. THIS is the
# V-1 verb: its answer depends on when it evaluates relative to other
# requests' writes.
route GET /student/window/:ms
  (p: Principal<Student>, db: DbRead, ms: Int) -> Int
{
  let s = db.scoped(p)
  s.rows_since(ms).count()
}

# The self-relative window: the bound is the request's OWN time.now() reading,
# captured in the same body that reads. Under the owned order no row can carry
# a stamp at or after this reading — earlier requests' writes committed and
# were stamped before this request was even dispatched — so the window answers
# 0. Under a freely-overlapping serve this is exactly the read that could
# observe a concurrent writer's row: the boundary's sharpest face, named in
# the docs, deterministic only because the harness owns the order.
route GET /student/window-own
  (p: Principal<Student>, db: DbRead, t: TimeCapability) -> Int
{
  let at = t.now()
  let s = db.scoped(p)
  s.rows_since(at).count()
}
`

// newRowsSinceRuntime loads the window fixture with the audited go.sqlite
// child on a fresh sqlite file — the same load path the db phase uses, with
// the pin's own program.
func newRowsSinceRuntime(t *testing.T) (*serveRuntime, string) {
	t.Helper()
	program, root := writeDBRepo(t, "app.belay", rowsSinceFixture, "--listen")
	bin := belayDBBinary(t)
	dbPath := filepath.Join(t.TempDir(), "app.sqlite")
	keyFile := dbSealStore(t, root)
	cfg := dbServeConfig(bin, dbPath)
	cfg.secretsKeyFile = keyFile
	rt := loadDBRuntime(t, program, cfg)
	return rt, dbPath
}

// rowsSinceStep is one σ position: a writer and the request it makes.
type rowsSinceStep struct {
	writer int
	kind   string // "login" | "csrf" | "seed" | "window-all" | "window-far" | "window-own"
}

// buildRowsSinceScript lays σ out: two writers (disjoint scopes) × 10 steps,
// interleaved so the admission order is not the natural s1-then-s2 and the
// pin cannot pass by accident. Each writer's own steps keep their order — the
// cookie jar and the elevation chain demand it — and σ permutes across
// writers.
//
//	positions:  0        1        2        3        4        5
//	            w1.login w2.login w1.csrf  w2.csrf  w1.seed  w1.win*
//	            6        7        8        9        10       11
//	            w1.win*  w1.win*  w2.seed  w2.win*  w2.win*  w2.win*
//	            12       13       14       15       16       17
//	            w1.seed  w1.win*  w1.win*  w1.win*  w2.seed  w2.win*
//	            18       19
//	            w2.win*  w2.win*
//
// …where win* is the three-window run (bound 0, far-future, own-now) after
// each seed. Each writer seeds TWICE — that is what makes the identical
// window-all requests at the two window runs straddle a write, the boundary
// the pin demonstrates.
func buildRowsSinceScript() []rowsSinceStep {
	steps := []rowsSinceStep{}
	for _, w := range []int{0, 1} {
		steps = append(steps, rowsSinceStep{w, "login"})
	}
	for _, w := range []int{0, 1} {
		steps = append(steps, rowsSinceStep{w, "csrf"})
	}
	for range []int{0, 1} {
		for _, w := range []int{0, 1} {
			steps = append(steps, rowsSinceStep{w, "seed"})
			steps = append(steps, rowsSinceStep{w, "window-all"})
			steps = append(steps, rowsSinceStep{w, "window-far"})
			steps = append(steps, rowsSinceStep{w, "window-own"})
		}
	}
	return steps
}

// rowsSinceWriterSpec is one writer: the seeded demo identity and its jar.
type rowsSinceWriterSpec struct {
	email  string
	secret string
	token  string
	client *http.Client
}

// runRowsSinceScript serves the whole σ through one fresh runtime+store, one
// request at a time (the drained FIFO), and returns every outcome by script
// position. admitWitnessed is the existing FIFO's witness: the dispatch is
// synchronous, so by the time it returns the mint has landed and the counter
// check confirms position k's mint was the k-th.
func runRowsSinceScript(t *testing.T, writers []rowsSinceWriterSpec, script []rowsSinceStep) []outcome {
	t.Helper()
	rt, _ := newRowsSinceRuntime(t)
	if !rt.dbMapped {
		t.Fatal("the runtime did not map go.sqlite (the child must be load-time, before any request)")
	}
	base := startHandler(t, rt)
	for w := range writers {
		writers[w].client = jarClient(t)
	}

	// The drain witness: the gate never holds two bodies at once — the
	// harness owns the whole order, not just the mints. (len on a channel is
	// race-free; the db phase's overlap monitor samples the same channel.)
	var maxInflight atomic.Int64
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(100 * time.Microsecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				n := int64(len(rt.inflight))
				for {
					old := maxInflight.Load()
					if n <= old || maxInflight.CompareAndSwap(old, n) {
						break
					}
				}
			}
		}
	}()

	res := make([]outcome, len(script))
	for pos, s := range script {
		w := s.writer
		spec := writers[w]
		admitWitnessed(t, rt, int64(pos+1), func() {
			switch s.kind {
			case "login":
				res[pos] = doFormOutcome(t, spec.client, base, "/login", url.Values{
					"email":  {spec.email},
					"secret": {spec.secret},
				}.Encode())
			case "csrf":
				res[pos] = doFormOutcome(t, spec.client, base, "/csrf", url.Values{
					"token": {spec.token},
				}.Encode())
			case "seed":
				res[pos] = doFormOutcome(t, spec.client, base, "/student/seed", "")
			case "window-all":
				res[pos] = doGetOutcome(t, spec.client, base, "/student/window/0")
			case "window-far":
				res[pos] = doGetOutcome(t, spec.client, base, fmt.Sprintf("/student/window/%d", rowsSinceFarFuture))
			default: // window-own
				res[pos] = doGetOutcome(t, spec.client, base, "/student/window-own")
			}
		})
	}
	close(stop)
	<-done
	if rt.admissionNext != int64(len(script)) {
		t.Errorf("the door minted %d admissions, want %d", rt.admissionNext, len(script))
	}
	if got := maxInflight.Load(); got != 1 {
		t.Fatalf("the admission gate held %d bodies at once — the drained FIFO leaked overlap, so the order was not wholly the harness's", got)
	}
	return res
}

// rowsSinceExpectation computes what σ predicts for one step: the drained
// harness owns the order, so a read's result is exactly the writes admitted
// before it. Each writer seeds twice; the seeds' count responses (the route
// returns the scoped count AFTER its insert) and the three windows are all
// decided by position.
func rowsSinceExpectation(script []rowsSinceStep, w int, pos int) (string, bool) {
	s := script[pos]
	firstSeed, secondSeed := -1, -1
	for p, st := range script {
		if st.writer == w && st.kind == "seed" {
			if firstSeed < 0 {
				firstSeed = p
			} else {
				secondSeed = p
			}
		}
	}
	if firstSeed < 0 {
		return "", false
	}
	switch {
	case s.kind == "seed":
		if pos == firstSeed {
			return "4", true
		}
		return "8", true
	case s.kind == "window-all":
		if pos < secondSeed {
			return "4", true // this writer's first batch only
		}
		return "8", true // both batches
	case s.kind == "window-far":
		return "0", true // no stamp ever reaches the far-future bound
	case s.kind == "window-own":
		// The bound is this request's own time.now() reading; under the
		// owned order no earlier write's stamp can reach it. The SAME route
		// at a freely-overlapping door could — that is the named boundary.
		return "0", true
	}
	return "", false // login/csrf carry a schedule-minted session id
}

// TestServeConcurrentRowsSinceDeterministicUnderPinnedAdmission is the V-1
// pin: the same σ twice on two fresh runtimes, identical rows_since results
// given the identical admission order, every result equal to the value σ
// predicts, and two identical window requests at different σ positions
// legally differing — the boundary demonstrated, then pinned reproducible.
func TestServeConcurrentRowsSinceDeterministicUnderPinnedAdmission(t *testing.T) {
	writers := []rowsSinceWriterSpec{
		{email: "student@demo.belay", secret: "demo-student", token: "demo-csrf-s1"},
		{email: "other@demo.belay", secret: "demo-other", token: "demo-csrf-s2"},
	}
	script := buildRowsSinceScript()

	// Run σ once (the drained FIFO: admission order ≡ execution order).
	first := runRowsSinceScript(t, writers, script)
	for pos, s := range script {
		want, ok := rowsSinceExpectation(script, s.writer, pos)
		if !ok {
			continue
		}
		if got := strings.TrimSpace(first[pos].body); got != want {
			t.Errorf("writer %d's %s at position %d: body %q, want the σ-predicted %q", s.writer, s.kind, pos, got, want)
		}
		if first[pos].status != http.StatusOK {
			t.Errorf("writer %d's %s at position %d: status %d, want 200", s.writer, s.kind, pos, first[pos].status)
		}
	}

	// The boundary itself, stated as an assertion: two IDENTICAL requests,
	// different admission positions, different legal results — a write was
	// admitted between them, and the window read sees time.
	for w := range writers {
		before, after := -1, -1
		for pos, s := range script {
			if s.writer == w && s.kind == "window-all" {
				if before < 0 {
					before = pos
				} else {
					after = pos
				}
			}
		}
		if got, want := strings.TrimSpace(first[after].body), strings.TrimSpace(first[before].body); got == want {
			t.Fatalf("writer %d: the two identical window requests observed the same result %q — the boundary is not exercised", w, got)
		}
	}

	// Run the SAME σ on a SECOND fresh runtime and store: every db-observing
	// response byte-identical to the first run's. The window answers are a
	// function of the admission order — the goroutine lottery is excluded
	// because the drained harness never admits two bodies at once.
	writers2 := []rowsSinceWriterSpec{
		{email: "student@demo.belay", secret: "demo-student", token: "demo-csrf-s1"},
		{email: "other@demo.belay", secret: "demo-other", token: "demo-csrf-s2"},
	}
	second := runRowsSinceScript(t, writers2, script)
	for pos, s := range script {
		tag := fmt.Sprintf("writer %d's %s at position %d", s.writer, s.kind, pos)
		if second[pos].status != first[pos].status {
			t.Errorf("%s: second run status = %d, want the first run's %d", tag, second[pos].status, first[pos].status)
			continue
		}
		switch s.kind {
		case "login":
			// The elevation carries a minted session id; compare the shape.
			if !strings.Contains(second[pos].body, "<session Student>") {
				t.Errorf("%s: second run body %q, want the authenticated session shape", tag, second[pos].body)
			}
		default:
			assertSameOutcome(t, tag+" (second run)", second[pos], first[pos])
		}
	}
}

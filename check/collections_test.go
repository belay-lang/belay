package check_test

import (
	"strings"
	"testing"

	belayerr "github.com/belay-lang/belay/errors"
)

// TestCollectionLiteralsType pins M15 decision 2: a collection literal has no
// self-inferred type. An annotated binding is clean; a bare one is E_TYPE with
// the exact annotate hint; a mixed literal is an element-wise E_TYPE.
func TestCollectionLiteralsType(t *testing.T) {
	ok := checkSource(t, `fn f() -> Int
{
  let xs: List<Int> = [1, 2, 3]
  let m: Map<String, Int> = ["apsis": 1]
  let e: List<Int> = []
  let em: Map<String, Int> = [:]
  xs.len() + m.len() + e.len() + em.len()
}
`)
	if len(ok.Errors) != 0 {
		t.Fatalf("annotated literals: %v", ok.Errors)
	}

	bare := checkSource(t, `fn f() -> Int
{
  let xs = [1, 2, 3]
  xs.len()
}
`)
	if len(bare.Errors) != 1 || bare.Errors[0].Code != belayerr.EType {
		t.Fatalf("bare literal errors = %v, want one E_TYPE", bare.Errors)
	}
	if !hasHint(bare.Errors[0], "collection literal requires a type — annotate the binding") {
		t.Fatalf("bare literal hints = %v, want the annotate hint", bare.Errors[0].Hints)
	}

	mixed := checkSource(t, `fn f() -> Int
{
  let xs: List<Int> = [1, "two"]
  xs.len()
}
`)
	if !hasCode(mixed.Errors, belayerr.EType) {
		t.Fatalf("mixed literal errors = %v, want E_TYPE", mixed.Errors)
	}
}

// TestCollectionMethodsType pins the parametric builtin signatures. M16:
// `get`/`first` return Base `Result<..., LookupError>` values, because a
// lookup miss is an expected failure, not a crash.
func TestCollectionMethodsType(t *testing.T) {
	res := checkSource(t, `fn f() -> Int
{
  let xs: List<Int> = [1, 2, 3]
  let ys = xs.push(4)
  let m: Map<String, Int> = ["a": 1]
  let m2 = m.set("b", 2)
  let ks: List<String> = m2.keys()
  let vs: List<Int> = m2.values()
  let a: Result<Int, LookupError> = xs.first()
  let b: Result<Int, LookupError> = xs.get(0)
  let c: Result<Int, LookupError> = m.get("a")
  let _ = a
  let _ = b
  let _ = c
  xs.len() + xs.count() + xs.sum() + ys.len() + m.len() + ks.len() + vs.len()
}
`)
	if len(res.Errors) != 0 {
		t.Fatalf("collection methods: %v", res.Errors)
	}

	sumWrong := checkSource(t, `fn f() -> Int
{
  let ss: List<String> = ["a"]
  ss.sum()
}
`)
	if !hasCode(sumWrong.Errors, belayerr.EType) {
		t.Fatalf("sum on List<String> errors = %v, want E_TYPE", sumWrong.Errors)
	}
}

// TestCollectionStaticBounds pins the division-precedent policy's static half:
// a literal index against a list of statically known length is rejected now;
// a symbolic index returns a Result err VALUE at run time (M16).
func TestCollectionStaticBounds(t *testing.T) {
	res := checkSource(t, `fn f() -> Result<Int, LookupError>
{
  let xs: List<Int> = [1, 2]
  xs.get(2)
}
`)
	if !hasCode(res.Errors, belayerr.EType) {
		t.Fatalf("out-of-range literal errors = %v, want E_TYPE", res.Errors)
	}
	if len(res.Errors) == 0 || !strings.Contains(strings.Join(res.Errors[0].Hints, "\n"), "index out of bounds") {
		t.Fatalf("hints = %v, want an index-out-of-bounds hint", hintSet(res.Errors))
	}

	sym := checkSource(t, `fn f(i: Int) -> Result<Int, LookupError>
{
  let xs: List<Int> = [1, 2]
  xs.get(i)
}
`)
	if len(sym.Errors) != 0 {
		t.Fatalf("symbolic index must stay a runtime value: %v", sym.Errors)
	}
}

// TestComprehensionType pins the self-inferred exception and the filter typing.
func TestComprehensionType(t *testing.T) {
	res := checkSource(t, `fn f() -> Int
{
  let xs: List<Int> = [1, 2, 3]
  let evens = [x for x in xs where 1 < x]
  let doubled: List<Int> = [x * 2 for x in xs]
  evens.len() + doubled.len()
}
`)
	if len(res.Errors) != 0 {
		t.Fatalf("comprehension: %v", res.Errors)
	}

	badFilter := checkSource(t, `fn f() -> Int
{
  let xs: List<Int> = [1, 2]
  let ys = [x for x in xs where x]
  ys.len()
}
`)
	if !hasCode(badFilter.Errors, belayerr.EType) {
		t.Fatalf("non-Bool filter errors = %v, want E_TYPE", badFilter.Errors)
	}
}

// TestCollectionTaintComposes pins element-wise taint: a tainted element may not
// flow into a clean element position, and a tainted read may not flow into Int.
func TestCollectionTaintComposes(t *testing.T) {
	res := checkSource(t, `fn take(xs: List<Tainted<Int>>) -> Int
{
  let clean: List<Int> = xs
  clean.len()
}
`)
	if !hasCode(res.Errors, belayerr.ETaint) {
		t.Fatalf("List<Tainted<Int>> -> List<Int> errors = %v, want E_TAINT", res.Errors)
	}

	read := checkSource(t, `fn take(xs: List<Tainted<Int>>) -> Int
{
  let r: Result<Tainted<Int>, LookupError> = xs.get(0)
  dispatch r on Result {
    when ok(v) {
      let n: Int = v
      let _ = n
    }
    when err(e) {
      let _ = e
    }
  }
  0
}
`)
	if !hasCode(read.Errors, belayerr.ETaint) {
		t.Fatalf("tainted get payload into Int errors = %v, want E_TAINT", read.Errors)
	}
}

func hasCode(errs belayerr.List, code belayerr.Code) bool {
	for _, e := range errs {
		if e.Code == code {
			return true
		}
	}
	return false
}

func hasHint(e *belayerr.Err, hint string) bool {
	for _, h := range e.Hints {
		if h == hint {
			return true
		}
	}
	return false
}

func hintSet(errs belayerr.List) []string {
	var out []string
	for _, e := range errs {
		out = append(out, e.Hints...)
	}
	return out
}

// TestKeyedSortProjectionTyping pins the keyed sort's projection typing
// (consumer-feedback I4, design §5.1 + OQ-3 — the FUNCTION projection, the
// general form). The projection is a declared fn spelled by name (first-class
// fn references are deferred): one parameter the element flows into, a return
// in the sort's Ordered domain, stable ascending over the key's own ordering.
// The chained spelling rides the same check; the empty list type-checks.
func TestKeyedSortProjectionTyping(t *testing.T) {
	ok := checkSource(t, `
type P {
  xs: List<Int>
}

fn byKey(x: Int) -> Int
{
  -x
}

fn byLen(s: String) -> Int
{
  s.len()
}

fn bySign(x: Int) -> Bool
{
  x < 0
}

fn f(p: P, ws: List<String>, es: List<Int>) -> Bool
{
  let a = p.xs.sort_by(byKey)
  let b = p.xs.sort_by_desc(byKey)
  let c = ws.sort_by(byLen)
  let d = es.sort_by(bySign)
  let e = es.sort_by_desc(byKey)
  0 < a.len() + b.len() + c.len() + d.len() + e.len()
}
`)
	if len(ok.Errors) != 0 {
		t.Fatalf("keyed sort typing: %v", ok.Errors)
	}
}

// TestKeyedSortProjectionRefusals pins every projection refusal shape: a
// non-Ordered key names the key's own ordering; a route, a generic fn, a
// two-parameter fn, an expression, and an unknown name are each refused; the
// element must flow into the projection's parameter (String does not become
// Int); arity is exact.
func TestKeyedSortProjectionRefusals(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		wantText string
	}{
		{
			name: "non-ordered key",
			src: `
type P {
  x: Int
}

fn badKey(p: P) -> List<Int>
{
  [p.x]
}

fn f(ps: List<P>) -> List<P>
{
  ps.sort_by(badKey)
}
`,
			wantText: "an Ordered sort key",
		},
		{
			name: "route is not a projection",
			src: `
fn k(x: Int) -> Int
{
  x
}

route GET /r public
{
  1
}

fn f(xs: List<Int>) -> List<Int>
{
  xs.sort_by(r)
}
`,
			wantText: "want `a declared fn`",
		},
		{
			name: "generic fn is not a projection",
			src: `
fn gen<T>(x: T) -> T
{
  x
}

fn f(xs: List<Int>) -> List<Int>
{
  xs.sort_by(gen)
}
`,
			wantText: "a non-generic projection",
		},
		{
			name: "two-parameter fn",
			src: `
fn two(a: Int, b: Int) -> Int
{
  a
}

fn f(xs: List<Int>) -> List<Int>
{
  xs.sort_by(two)
}
`,
			wantText: "1 parameter (the element)",
		},
		{
			name: "expression argument",
			src: `
fn k(x: Int) -> Int
{
  x
}

fn f(xs: List<Int>) -> List<Int>
{
  xs.sort_by(k(1))
}
`,
			wantText: "a bare declared fn name",
		},
		{
			name: "unknown projection name",
			src: `
fn f(xs: List<Int>) -> List<Int>
{
  xs.sort_by(missing)
}
`,
			wantText: "an unknown projection",
		},
		{
			name: "element does not flow into the parameter",
			src: `
fn intKey(x: Int) -> Int
{
  x
}

fn f(ws: List<String>) -> List<String>
{
  ws.sort_by(intKey)
}
`,
			wantText: "the projection receives the element",
		},
		{
			name: "arity",
			src: `
fn k(x: Int) -> Int
{
  x
}

fn f(xs: List<Int>) -> List<Int>
{
  xs.sort_by()
}
`,
			wantText: "signature: `List.sort_by(f: T -> K) -> List<Int>`",
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			res := checkSource(t, tt.src)
			if !hasCode(res.Errors, belayerr.EType) {
				t.Fatalf("errors = %v, want E_TYPE", res.Errors)
			}
			if !strings.Contains(strings.Join(hintSet(res.Errors), "\n"), tt.wantText) {
				t.Fatalf("hints = %v, want text %q", res.Errors[0].Hints, tt.wantText)
			}
		})
	}
}

// TestDescendingSortSpelling pins the one-spelling-per-direction rule
// (consumer-feedback I4, design §5.1): `sort_desc` is the descending mirror of
// `sort` over the same Ordered domain, and no boolean `direction` flag exists
// to shadow it — `sort(true)` is the arity refusal naming `sort`'s own
// signature, because there is no flag parameter in the table.
func TestDescendingSortSpelling(t *testing.T) {
	ok := checkSource(t, `
fn f(is: List<Int>, ws: List<String>) -> Bool
{
  let a = is.sort_desc()
  let b = ws.sort_desc()
  0 < a.len() + b.len()
}
`)
	if len(ok.Errors) != 0 {
		t.Fatalf("sort_desc typing: %v", ok.Errors)
	}

	// The no-flag rule: a direction argument has no parameter to land in.
	flagged := checkSource(t, `
fn f(is: List<Int>) -> List<Int>
{
  is.sort(true)
}
`)
	if !hasCode(flagged.Errors, belayerr.EType) {
		t.Fatalf("sort(true) errors = %v, want E_TYPE", flagged.Errors)
	}
	if !strings.Contains(strings.Join(hintSet(flagged.Errors), "\n"), "signature: `List.sort() -> List<Int>`") {
		t.Fatalf("hints = %v, want sort's own signature", flagged.Errors)
	}
}

// TestTailSliceSignatures pins the pagination primitives' static faces
// (consumer-feedback I4, design §5.1): `tail` is total over Int (clamping, no
// Result) and `slice` is the data-dependent window (the M16 Result face — an
// out-of-range start is an expected failure, never a crash).
func TestTailSliceSignatures(t *testing.T) {
	ok := checkSource(t, `
fn f(is: List<Int>, ws: List<String>) -> Bool
{
  let a: List<Int> = is.tail(2)
  let b = is.tail(99)
  let c: List<String> = ws.tail(0)
  let d: Result<List<Int>, LookupError> = is.slice(1, 2)
  let e = is.slice(99, 2)
  0 < a.len() + b.len() + c.len() + d.len()
}
`)
	if len(ok.Errors) != 0 {
		t.Fatalf("tail/slice typing: %v", ok.Errors)
	}

	mistyped := checkSource(t, `
fn f(is: List<Int>) -> Bool
{
  is.slice("a", "b").len() < 1
}
`)
	if !hasCode(mistyped.Errors, belayerr.EType) {
		t.Fatalf("slice(String, String) errors = %v, want E_TYPE", mistyped.Errors)
	}
}

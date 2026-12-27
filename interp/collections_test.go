package interp

import (
	"strings"
	"testing"

	belayerr "github.com/belay-lang/belay/errors"
)

// TestCollectionRuntime pins list/map values, insertion order, immutable
// push/set, and the aggregation methods.
func TestCollectionRuntime(t *testing.T) {
	r := runSource(t, `fn main() -> List<Int>
{
  let xs: List<Int> = [3, 1, 2]
  let ys = xs.push(9)
  ys
}
`, 1, Options{})
	if r.err != nil {
		t.Fatalf("run: %v", r.err)
	}
	if got := Render(r.val); got != "[3, 1, 2, 9]" {
		t.Fatalf("push result = %s, want [3, 1, 2, 9]", got)
	}

	m := runSource(t, `fn main() -> Map<String, Int>
{
  let m: Map<String, Int> = ["b": 2, "a": 1]
  m.set("c", 3)
}
`, 1, Options{})
	if m.err != nil {
		t.Fatalf("run map: %v", m.err)
	}
	if got := Render(m.val); got != `["a": 1, "b": 2, "c": 3]` {
		t.Fatalf("map = %s, want sorted key order [\"a\": 1, \"b\": 2, \"c\": 3]", got)
	}

	agg := runSource(t, `fn main() -> Int
{
  let xs: List<Int> = [3, 1, 2]
  xs.sum() + xs.count()
}
`, 1, Options{})
	if agg.err != nil {
		t.Fatalf("run agg: %v", agg.err)
	}
	if agg.val != IntValue(6+3) {
		t.Fatalf("aggregates = %v, want 9", agg.val)
	}
}

// TestComprehensionRuntime pins map/filter in one pass and the self-inferred
// result.
func TestComprehensionRuntime(t *testing.T) {
	r := runSource(t, `fn main() -> List<Int>
{
  let xs: List<Int> = [1, 2, 3, 4]
  [x * 2 for x in xs where 1 < x]
}
`, 1, Options{})
	if r.err != nil {
		t.Fatalf("run: %v", r.err)
	}
	if got := Render(r.val); got != "[4, 6, 8]" {
		t.Fatalf("comprehension = %s, want [4, 6, 8]", got)
	}

	ident := runSource(t, `fn main() -> List<Int>
{
  let xs: List<Int> = [1, 2]
  [x for x in xs]
}
`, 1, Options{})
	if ident.err != nil {
		t.Fatalf("run identity: %v", ident.err)
	}
	if got := Render(ident.val); got != "[1, 2]" {
		t.Fatalf("identity comprehension = %s, want [1, 2]", got)
	}
}

// TestCollectionLookupOutcomes pins the M16 error philosophy at the runtime
// boundary: a data-dependent lookup miss is a VALUES, not a crash. Each source
// returns a Base Result and the interpreter renders the exact enum value.
func TestCollectionLookupOutcomes(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "list hit",
			src: `fn main() -> Result<Int, LookupError>
{
  let xs: List<Int> = [1, 2]
  xs.get(1)
}
`,
			want: "Result.ok(2)",
		},
		{
			name: "index out of bounds",
			src: `fn main() -> Result<Int, LookupError>
{
  let xs: List<Int> = [1, 2]
  xs.get(2)
}
`,
			want: "Result.err(LookupError.out_of_bounds)",
		},
		{
			name: "map hit",
			src: `fn main() -> Result<Int, LookupError>
{
  let m: Map<String, Int> = ["a": 1]
  m.get("a")
}
`,
			want: "Result.ok(1)",
		},
		{
			name: "key not found",
			src: `fn main() -> Result<Int, LookupError>
{
  let m: Map<String, Int> = ["a": 1]
  m.get("b")
}
`,
			want: "Result.err(LookupError.missing_key)",
		},
		{
			name: "first empty",
			src: `fn main() -> Result<Int, LookupError>
{
  let xs: List<Int> = []
  xs.first()
}
`,
			want: "Result.err(LookupError.empty)",
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r := runSource(t, tt.src, 1, Options{})
			if r.err != nil {
				t.Fatalf("run: %v", r.err)
			}
			if got := Render(r.val); got != tt.want {
				t.Fatalf("value = %s, want %s", got, tt.want)
			}
		})
	}
}

// TestCollectionCrashSet keeps the other half of the boundary honest: a
// mistyped element is a checker-bypass alarm, so `sum` over non-Int elements is
// still a structured E_RUNTIME, never a fabricated value.
func TestCollectionCrashSet(t *testing.T) {
	r := runSource(t, `fn main() -> Int
{
  let ss: List<String> = ["a"]
  ss.sum()
}
`, 1, Options{})
	if r.err == nil || r.err.Code != belayerr.ERuntime {
		t.Fatalf("err = %v, want E_RUNTIME", r.err)
	}
	if !strings.Contains(r.err.Msg, "sum requires Int elements") {
		t.Fatalf("message = %q, want the sum diagnostic", r.err.Msg)
	}
}

// TestComprehensionFuel pins per-element fuel accounting: a comprehension over a
// list exhausts a tight budget rather than running unbounded.
func TestComprehensionFuel(t *testing.T) {
	r := runSource(t, `fn main() -> Int
{
  let xs: List<Int> = [1, 2, 3]
  let ys = [x for x in xs]
  ys.len()
}
`, 1, Options{Fuel: 8})
	if r.err == nil || r.err.Code != belayerr.EFuel {
		t.Fatalf("err = %v, want E_FUEL", r.err)
	}
}

// TestWindowingVerbs pins the windowing family's runtime semantics
// (consumer-feedback I4, design §5.1): the keyed sorts are stable ascending
// over the KEY's own ordering (the projection is a declared fn applied once
// per element); sort_desc/sort_by_desc are the one-spelling-per-direction
// mirrors; tail clamps at the list length and is total (a negative n is the
// empty list); slice is the [start, start+n) window with the M16 expected
// failure for an out-of-range start and the remainder clamp on n.
func TestWindowingVerbs(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "sort_by ascending over the key",
			src: `fn byKey(x: Int) -> Int
{
  -x
}

fn main() -> List<Int>
{
  let xs: List<Int> = [1, 2, 3]
  xs.sort_by(byKey)
}
`,
			want: "[3, 2, 1]",
		},
		{
			name: "sort_by_desc the mirror",
			src: `fn byKey(x: Int) -> Int
{
  -x
}

fn main() -> List<Int>
{
  let xs: List<Int> = [1, 2, 3]
  xs.sort_by_desc(byKey)
}
`,
			want: "[1, 2, 3]",
		},
		{
			name: "sort_by stable ties keep positional order",
			src: `fn byLen(s: String) -> Int
{
  s.len()
}

fn main() -> List<String>
{
  let ws: List<String> = ["bb", "a", "cc", "d"]
  ws.sort_by(byLen)
}
`,
			want: `["a", "d", "bb", "cc"]`,
		},
		{
			name: "sort_by String keys are byte-lexicographic",
			src: `fn lower(s: String) -> String
{
  s.lower()
}

fn main() -> List<String>
{
  let ws: List<String> = ["b", "A", "c"]
  ws.sort_by(lower)
}
`,
			want: `["A", "b", "c"]`,
		},
		{
			name: "sort_desc the descending spelling",
			src: `fn main() -> List<String>
{
  let ws: List<String> = ["bb", "a", "ccc"]
  ws.sort_desc()
}
`,
			want: `["ccc", "bb", "a"]`,
		},
		{
			name: "tail clamps at the length",
			src: `fn main() -> List<Int>
{
  let xs: List<Int> = [1, 2, 3, 4, 5]
  xs.tail(2)
}
`,
			want: "[4, 5]",
		},
		{
			name: "tail over-request is the whole list",
			src: `fn main() -> List<Int>
{
  let xs: List<Int> = [1, 2, 3]
  xs.tail(99)
}
`,
			want: "[1, 2, 3]",
		},
		{
			name: "tail is total: a negative n is empty",
			src: `fn main() -> List<Int>
{
  let xs: List<Int> = [1, 2, 3]
  xs.tail(-1)
}
`,
			want: "[]",
		},
		{
			name: "tail on an empty list",
			src: `fn main() -> List<Int>
{
  let xs: List<Int> = []
  xs.tail(3)
}
`,
			want: "[]",
		},
		{
			name: "slice window",
			src: `fn main() -> Result<List<Int>, LookupError>
{
  let xs: List<Int> = [1, 2, 3, 4, 5]
  xs.slice(1, 2)
}
`,
			want: "Result.ok([2, 3])",
		},
		{
			name: "slice start past the end is the expected failure",
			src: `fn main() -> Result<List<Int>, LookupError>
{
  let xs: List<Int> = [1, 2, 3, 4, 5]
  xs.slice(9, 2)
}
`,
			want: "Result.err(LookupError.out_of_bounds)",
		},
		{
			name: "slice negative start is the expected failure",
			src: `fn main() -> Result<List<Int>, LookupError>
{
  let xs: List<Int> = [1, 2, 3]
  xs.slice(-1, 2)
}
`,
			want: "Result.err(LookupError.out_of_bounds)",
		},
		{
			name: "slice n clamps at the remainder",
			src: `fn main() -> Result<List<Int>, LookupError>
{
  let xs: List<Int> = [1, 2, 3, 4, 5]
  xs.slice(4, 99)
}
`,
			want: "Result.ok([5])",
		},
		{
			name: "slice empty window",
			src: `fn main() -> Result<List<Int>, LookupError>
{
  let xs: List<Int> = [1, 2, 3]
  xs.slice(0, 0)
}
`,
			want: "Result.ok([])",
		},
		{
			name: "sort_by on an empty list applies no projection",
			src: `fn byKey(x: Int) -> Int
{
  -x
}

fn main() -> List<Int>
{
  let xs: List<Int> = []
  xs.sort_by(byKey)
}
`,
			want: "[]",
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r := runSource(t, tt.src, 1, Options{})
			if r.err != nil {
				t.Fatalf("run: %v", r.err)
			}
			if got := Render(r.val); got != tt.want {
				t.Fatalf("value = %s, want %s", got, tt.want)
			}
		})
	}
}

// TestKeyedSortProjectionRefusal keeps the runtime backstop honest: a
// checker-bypassed projection (an expression, a dotted name, an undeclared
// name) is a structured E_RUNTIME naming the by-name spelling, never a
// fabricated value; and a checker-bypassed non-Ordered key (the call-chain
// receiver spelling types through the diagnostics-free peek) fails LOUDLY —
// never a silent no-sort.
func TestKeyedSortProjectionRefusal(t *testing.T) {
	r := runSource(t, `fn main() -> List<Int>
{
  let xs: List<Int> = [3, 1]
  xs.sort_by(ghost)
}
`, 1, Options{})
	if r.err == nil || r.err.Code != belayerr.ERuntime {
		t.Fatalf("err = %v, want E_RUNTIME", r.err)
	}
	if !strings.Contains(r.err.Msg, "no declared fn `ghost`") {
		t.Fatalf("message = %q, want the unknown-projection diagnostic", r.err.Msg)
	}

	badKey := runSource(t, `fn badKey(x: Int) -> List<Int>
{
  [x]
}

fn main() -> List<Int>
{
  let xs: List<Int> = [3, 1]
  xs.sort_by(badKey)
}
`, 1, Options{})
	if badKey.err == nil || badKey.err.Code != belayerr.ERuntime {
		t.Fatalf("err = %v, want E_RUNTIME", badKey.err)
	}
	if !strings.Contains(badKey.err.Msg, "cannot order List") {
		t.Fatalf("message = %q, want the non-Ordered-key diagnostic", badKey.err.Msg)
	}
}

// TestKeyedSortProjectionFuel pins per-element metering: each projection
// application is one invoke (one fuel tick per element, the comprehension's
// per-entry precedent), so a keyed sort over a list exhausts a tight budget
// rather than running unbounded — metered, never depth-bound (the projection
// calls do not nest, so the 256-depth recursion cap stays a user-recursion
// bound).
func TestKeyedSortProjectionFuel(t *testing.T) {
	r := runSource(t, `fn byKey(x: Int) -> Int
{
  -x
}

fn main() -> List<Int>
{
  let xs: List<Int> = [1, 2, 3]
  xs.sort_by(byKey)
}
`, 1, Options{Fuel: 12})
	if r.err == nil || r.err.Code != belayerr.EFuel {
		t.Fatalf("err = %v, want E_FUEL", r.err)
	}

	// A generous budget completes: the metering is linear in the elements,
	// not a depth question.
	ok := runSource(t, `fn byKey(x: Int) -> Int
{
  -x
}

fn main() -> List<Int>
{
  let xs: List<Int> = [1, 2, 3]
  xs.sort_by(byKey)
}
`, 1, Options{})
	if ok.err != nil {
		t.Fatalf("run: %v", ok.err)
	}
}

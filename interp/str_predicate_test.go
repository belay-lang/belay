package interp

import (
	"strings"
	"testing"
)

// The taint predicates at run time (consumer-feedback I2). Taint is a static
// property, erased in the interpreter's value model: a `Tainted<String>`
// binds as a plain StringValue (interp/route.go, interp/records_test.go), so
// the predicates need no tag handling — the underlying bytes ARE the value,
// and the `Bool` result is a plain BoolValue. The pin runs the predicates
// over fn parameters DECLARED `Tainted<String>` end to end, which is exactly
// the tagged-value admission the brief asks the runtime to prove.

// TestRunTaintPredicateFamily: contains/contains_fold/starts_with/ends_with
// all work over tainted terms and tainted haystacks, and the result is an
// untainted Bool that renders as plain "true"/"false".
func TestRunTaintPredicateFamily(t *testing.T) {
	src := `fn search(hay: Tainted<String>, term: Tainted<String>) -> Bool
{
  hay.contains(term)
}

fn fold(hay: Tainted<String>, term: Tainted<String>) -> Bool
{
  hay.contains_fold(term)
}

fn starts(hay: Tainted<String>, term: Tainted<String>) -> Bool
{
  hay.starts_with(term)
}

fn ends(hay: Tainted<String>, term: Tainted<String>) -> Bool
{
  hay.ends_with(term)
}

fn main(out: PrintCapability) -> String
{
  let _ = out.print(search("Haystack", "stack"))
  let _ = out.print(search("Haystack", "missing"))
  let _ = out.print(fold("Haystack", "HAY"))
  let _ = out.print(fold("Haystack", "STACK"))
  let _ = out.print(starts("Haystack", "Hay"))
  let _ = out.print(ends("Haystack", "stack"))
  "done"
}`
	res := runSource(t, src, 1, Options{})
	if res.err != nil {
		t.Fatalf("run: %v", res.err)
	}
	want := strings.Join([]string{
		"true",
		"false",
		"true",
		"true",
		"true",
		"true",
	}, "\n") + "\n"
	if res.out != want {
		t.Fatalf("stdout =\n%q\nwant\n%q", res.out, want)
	}
}

// TestRunContainsFoldASCII pins contains_fold's stated domain (builtins.go):
// ASCII case-folding via mapASCII on BOTH sides for one comparison,
// byte-exact after folding, and byte-identical to the two-step
// lower-then-contains form wherever the two-step form is checkable. Non-ASCII
// bytes pass the fold unchanged — an `Ä` never matches an `ä`, and an
// ASCII-folded `ß` never matches an `ss`.
func TestRunContainsFoldASCII(t *testing.T) {
	src := `fn main(out: PrintCapability) -> String
{
  let _ = out.print("Haystack".contains_fold("hay"))
  let _ = out.print("Haystack".contains_fold("STACK"))
  let _ = out.print("Haystack".contains_fold("haySTACK"))
  let _ = out.print("Ärger".contains_fold("ärger"))
  let _ = out.print("Straße".contains_fold("STRASSE"))
  let _ = out.print("Haystack".lower().contains("HAY".lower()))
  let _ = out.print("Ärger".lower().contains("ärger".lower()))
  let _ = out.print("Héllo".contains_fold("héllo"))
  "done"
}`
	res := runSource(t, src, 1, Options{})
	if res.err != nil {
		t.Fatalf("run: %v", res.err)
	}
	want := strings.Join([]string{
		"true",
		"true",
		"true",
		"false",
		"false",
		"true",
		"false",
		"true",
	}, "\n") + "\n"
	if res.out != want {
		t.Fatalf("stdout =\n%q\nwant\n%q", res.out, want)
	}
}

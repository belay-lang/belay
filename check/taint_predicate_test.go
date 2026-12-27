package check_test

import (
	"strings"
	"testing"

	belayerr "github.com/belay-lang/belay/errors"
)

// The taint predicates (consumer-feedback I2, design §3): the predicate
// family — contains, contains_fold, starts_with, ends_with — admits a
// `Tainted<String>` receiver and/or argument, and the `Bool` result carries
// no content. Comparison is not a sink: the same property the ==/!=
// operators already state. Every other String method keeps the wrapper
// property, so the soundness boundary is pinned from both sides.

// TestTaintPredicateFamilyAdmitsTainted is the family acceptance pin: each of
// the four predicates checks clean with a tainted receiver over a tainted
// argument, a tainted receiver over a clean argument, and a clean receiver
// over a tainted argument. The search filter compiles without `.html()`.
func TestTaintPredicateFamilyAdmitsTainted(t *testing.T) {
	verbs := []string{"contains", "contains_fold", "starts_with", "ends_with"}
	shapes := []struct {
		name string
		body string
	}{
		{"tainted receiver over tainted argument",
			`fn handle(hay: Tainted<String>, term: Tainted<String>) -> Bool {
  hay.` + "%s" + `(term)
}`,
		},
		{"tainted receiver over clean argument",
			`fn handle(hay: Tainted<String>) -> Bool {
  hay.` + "%s" + `("x")
}`,
		},
		{"clean receiver over tainted argument",
			`fn handle(term: Tainted<String>) -> Bool {
  "haystack".` + "%s" + `(term)
}`,
		},
		{"tainted argument through a let binding",
			`fn handle(term: Tainted<String>) -> Bool {
  let t = term
  "haystack".` + "%s" + `(t)
}`,
		},
	}
	for _, verb := range verbs {
		for _, shape := range shapes {
			t.Run(verb+" / "+shape.name, func(t *testing.T) {
				res := checkSource(t, strings.Replace(shape.body, "%s", verb, 1))
				if len(res.Errors) != 0 {
					t.Fatalf("%s on tainted data should check clean, got %v", verb, res.Errors)
				}
			})
		}
	}
}

// TestTaintPredicateResultIsUntaintedBool is the soundness pin: the predicate
// result flows into a PLAIN Bool — a `let` annotation and the `and` operand
// position (which holds its operands to plain Bool) — without any taint
// complaint. If the result were `Tainted<Bool>`, both boundaries would refuse
// E_TAINT; the clean flow proves the Bool carries no content, so no taint can
// leak through a predicate into content.
func TestTaintPredicateResultIsUntaintedBool(t *testing.T) {
	res := checkSource(t, `fn handle(hay: Tainted<String>, term: Tainted<String>) -> Bool
{
  let b: Bool = hay.contains_fold(term)
  let rest: Bool = hay.contains(term) and hay.starts_with("h") and hay.ends_with(term)
  b and rest
}
`)
	if len(res.Errors) != 0 {
		t.Fatalf("the predicate result must be an untainted Bool, got %v", res.Errors)
	}
}

// TestTaintPredicateChainedSpelling: the chained spelling `r.field.contains`
// on a `Tainted<String>` field resolves through the same family admission as
// the direct spelling — one method dictionary, one property.
func TestTaintPredicateChainedSpelling(t *testing.T) {
	res := checkSource(t, `type Hit {
  name: Tainted<String>
}

fn handle(r: Hit) -> Bool
{
  r.name.contains("x")
}
`)
	if len(res.Errors) != 0 {
		t.Fatalf("the chained spelling must admit the tainted field, got %v", res.Errors)
	}
}

// TestTaintPredicatePayloadMustBeString: the admission is `Tainted<String>`
// only. A Tainted value with any other payload keeps the ordinary flow rule.
func TestTaintPredicatePayloadMustBeString(t *testing.T) {
	res := checkSource(t, `fn handle(hay: Tainted<String>, n: Tainted<Int>) -> Bool
{
  let probe = hay.contains(n)
  probe
}
`)
	errs := errorsWithCode(res.Errors, belayerr.ETaint)
	if len(errs) != 1 {
		t.Fatalf("Tainted<Int> into contains must stay E_TAINT, got %d: %v", len(errs), res.Errors)
	}
}

// TestNonPredicateStringMethodOnTaintedStillRefuses is the soundness boundary:
// the family is the CLOSED set. A non-predicate String method on a
// `Tainted<String>` receiver still refuses — the opaque result stays
// Tainted<Unknown> (M22), and any clean use of it is E_TAINT. Content
// transformation stays tainted: `.lower()` materializes lowered CONTENT, the
// very laundering the wrapper property exists to close.
func TestNonPredicateStringMethodOnTaintedStillRefuses(t *testing.T) {
	for _, method := range []string{"lower", "upper", "trim", "quote"} {
		t.Run(method, func(t *testing.T) {
			res := checkSource(t, `fn handle(t: Tainted<String>) -> String
{
  t.`+method+`()
}
`)
			errs := errorsWithCode(res.Errors, belayerr.ETaint)
			if len(errs) != 1 {
				t.Fatalf("%s on Tainted must stay E_TAINT (content transformation), got %d: %v", method, len(errs), res.Errors)
			}
		})
	}
}

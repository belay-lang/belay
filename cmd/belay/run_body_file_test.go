package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Record-surface §14 R14: the run door's `--body-file` is the file-fed body
// ingress. `--json-body` rides argv, and exec's 128KB MAX_ARG_STRLEN ceiling
// applies per body call (empirically 123KB OK / 254KB E2BIG; the consumer's
// interim 120KiB chunking is correct). The file form removes the argv ceiling:
// the whole file rides ONE body call, under the same one MiB body cap the
// serve door enforces. The E2BIG arm itself is exec-level (the in-process
// runCLI never crosses MAX_ARG_STRLEN), so the suite pins the file-fed face
// the ceiling blocked, and the ledger line holds the empirical E2BIG record.
//
// The shared route program: a body-schema route returning one Int field, so
// the bound body's value is the whole verdict.

const r14RouteSrc = `body NewClaim {
  name: Tainted<String>
  value: Int
}

route POST /claims public_write
  (n: Int)
  body NewClaim
  -> Int
  requires at_most(10, n)
{
  body.value
}
`

func r14BodyFile(t *testing.T, json string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "body.json")
	if err := os.WriteFile(path, []byte(json), 0o644); err != nil {
		t.Fatalf("write body file: %v", err)
	}
	return path
}

func r14LargeBodyJSON() string {
	// 200KB of name text: over the exec argv ceiling, far under the one MiB
	// body cap — exactly the band where --json-body E2BIGs and --body-file
	// must ride one call.
	name := strings.Repeat("a", 200*1024)
	return `{"name":"` + name + `","value":7}`
}

// TestRunRouteBodyFileLargeBody pins the fix's headline face: a body no argv
// can carry dispatches through the file form and binds through the SAME
// schema binder — the exit code and the bound value are the only verdict.
func TestRunRouteBodyFileLargeBody(t *testing.T) {
	path := writeTemp(t, "claims.belay", r14RouteSrc)
	bodyPath := r14BodyFile(t, r14LargeBodyJSON())
	code, stdout, stderr := runCLI(t, "", "run", "--route", "POST /claims", "--param", "n=1", "--body-file", bodyPath, path)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.HasSuffix(stdout, "7\n") {
		t.Fatalf("stdout = %q, want the bound value 7", stdout)
	}
}

// TestRunRouteBodyFileMatchesJSONBody pins the two spellings' equivalence:
// the same small body renders byte-identical stdout through either ingress —
// only the transport differs, never the decode or the binder.
func TestRunRouteBodyFileMatchesJSONBody(t *testing.T) {
	path := writeTemp(t, "claims.belay", r14RouteSrc)
	small := `{"name":"ada","value":7}`
	bodyPath := r14BodyFile(t, small)

	_, fileOut, fileErr := runCLI(t, "", "run", "--route", "POST /claims", "--param", "n=1", "--body-file", bodyPath, path)
	if fileErr != "" {
		t.Fatalf("--body-file stderr = %q, want empty", fileErr)
	}
	_, argvOut, argvErr := runCLI(t, "", "run", "--route", "POST /claims", "--param", "n=1", "--json-body", small, path)
	if argvErr != "" {
		t.Fatalf("--json-body stderr = %q, want empty", argvErr)
	}
	if fileOut != argvOut {
		t.Fatalf("--body-file stdout %q != --json-body stdout %q", fileOut, argvOut)
	}
	if !strings.HasSuffix(fileOut, "7\n") {
		t.Fatalf("stdout = %q, want the bound value 7", fileOut)
	}
}

// TestRunRouteBodyFileMissingRefused pins the fail-closed read: a file that
// does not exist is a usage defect named with its path, exit 2, before any
// run work — never a mid-dispatch surprise.
func TestRunRouteBodyFileMissingRefused(t *testing.T) {
	path := writeTemp(t, "claims.belay", r14RouteSrc)
	missing := filepath.Join(t.TempDir(), "absent.json")
	code, _, stderr := runCLI(t, "", "run", "--route", "POST /claims", "--param", "n=1", "--body-file", missing, path)
	if code != 2 {
		t.Fatalf("exit = %d, want 2 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stderr, "--body-file "+missing) {
		t.Fatalf("stderr does not name the flag and the path: %q", stderr)
	}
}

// TestRunRouteBodyFileOverCapRefused pins the bound that survives the form
// change: one body call is one MiB, on any ingress. A larger file is refused
// with the PayloadTooLarge class before it is buffered.
func TestRunRouteBodyFileOverCapRefused(t *testing.T) {
	path := writeTemp(t, "claims.belay", r14RouteSrc)
	big := `{"name":"` + strings.Repeat("a", serveMaxJSONBytes) + `","value":7}`
	bodyPath := r14BodyFile(t, big)
	code, _, stderr := runCLI(t, "", "run", "--route", "POST /claims", "--param", "n=1", "--body-file", bodyPath, path)
	if code != 2 {
		t.Fatalf("exit = %d, want 2 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stderr, "PayloadTooLarge") {
		t.Fatalf("stderr does not carry the PayloadTooLarge class: %q", stderr)
	}
}

// TestRunRouteBodyFileMutualExclusion pins the design's one-body rule: the
// argv form and the file form are two spellings of the same channel, so
// together they are a usage defect; `--param` is a different channel and
// composes with either.
func TestRunRouteBodyFileMutualExclusion(t *testing.T) {
	path := writeTemp(t, "claims.belay", r14RouteSrc)
	bodyPath := r14BodyFile(t, `{"name":"ada","value":7}`)
	code, _, stderr := runCLI(t, "", "run", "--route", "POST /claims", "--param", "n=1", "--json-body", `{"name":"x","value":1}`, "--body-file", bodyPath, path)
	if code != 2 {
		t.Fatalf("exit = %d, want 2 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stderr, "--json-body and --body-file are mutually exclusive") {
		t.Fatalf("stderr does not name the conflict: %q", stderr)
	}
}

// TestRunRouteBodyFileNeedsRoute mirrors the --json-body precondition: a body
// without a route is a mistaken invocation, not a no-op.
func TestRunRouteBodyFileNeedsRoute(t *testing.T) {
	path := writeTemp(t, "claims.belay", r14RouteSrc)
	bodyPath := r14BodyFile(t, `{"name":"ada","value":7}`)
	code, _, stderr := runCLI(t, "", "run", "--body-file", bodyPath, path)
	if code != 2 {
		t.Fatalf("exit = %d, want 2 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stderr, "--body-file needs --route") {
		t.Fatalf("stderr does not name the missing --route: %q", stderr)
	}
}

// TestRunRouteBodyFileOnParamOnlyRoute pins the same refusal --json-body
// carries, with the flag named honestly: a route that declares no `body`
// takes no body, so the file form is refused there too.
func TestRunRouteBodyFileOnParamOnlyRoute(t *testing.T) {
	path := writeTemp(t, "n.belay", `route GET /n public (id: Int) -> Int
{
  id
}
`)
	bodyPath := r14BodyFile(t, `{"id":1}`)
	code, _, stderr := runCLI(t, "", "run", "--route", "GET /n", "--body-file", bodyPath, path)
	if code != 2 {
		t.Fatalf("exit = %d, want 2 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stderr, "does not declare a `body`") || !strings.Contains(stderr, "--body-file") {
		t.Fatalf("stderr does not name the route and the flag: %q", stderr)
	}
}

// TestRunRouteBodyFileMalformedJSON pins the client-fault class through the
// file ingress: malformed JSON is the same decode rejection --json-body
// reports, named with the file form's flag.
func TestRunRouteBodyFileMalformedJSON(t *testing.T) {
	path := writeTemp(t, "claims.belay", r14RouteSrc)
	bodyPath := r14BodyFile(t, `{"name":"ada","value":`)
	code, _, stderr := runCLI(t, "", "run", "--route", "POST /claims", "--param", "n=1", "--body-file", bodyPath, path)
	if code != 2 {
		t.Fatalf("exit = %d, want 2 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stderr, "--body-file: ") || !strings.Contains(stderr, "malformed") {
		t.Fatalf("stderr does not carry the decode rejection: %q", stderr)
	}
}

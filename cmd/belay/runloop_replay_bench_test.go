package main

// The V-4 measurement (verification-concerns.md V-4, owner ruling 2026-12-24:
// DO IT): the F-3 replay economics under the concurrency arc's
// trace/admission-order semantics (design-concurrency.md §4.3–§4.4). The
// instrument is the REAL run door — `belay run --events <trace> <source>` —
// invoked exactly as a customer invokes it: the whole door, load and check and
// the admission-order replay and the record compare, nothing stubbed. The
// program is the runloopGateGreenProgram shape (two variants, one arm each, a
// state record of durable values, handlers returning `Result<state, _>`), with
// the fold's place arm actually mutating the state so every event does real
// interpreter work, and the pin name bench-local.
//
// The trace is GENERATED at setup: replayBenchEvents events alternating the
// two declared variants (the admission order IS trace order — §4.4's pin), and
// `belay pin --update --events` runs ONCE before the timing loop, committing
// the record the replay then verifies against. Each timed iteration is one
// full clean replay of the whole trace through the real binary path (`run`,
// the driver's entry — TB-generic wrappers below, since writeTemp/runCLI take
// *testing.T). ns/op is therefore the per-replay cost; the per-event figure is
// ns/op ÷ replayBenchEvents — an UPPER BOUND on per-event cost, because it
// includes the door's fixed load/check/setup share. The trace's byte size is
// reported alongside: the record's storage shape is the trace plus the record
// overhead, and this is the trace's raw wire shape.
//
// Run: `go test -run='^$' -bench='BenchmarkRunloopReplay' -benchtime=10x
// ./cmd/belay` (the numbers recorded in verification-concerns.md's V-4
// section name the exact invocation and the machine class — one machine's
// baseline, the regression-tracking reference, not a throughput claim).

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// replayBenchEvents is the generated trace's length: 1,000 events, the
// vault-scale session's shape (thousands of admissions replayed at once).
const replayBenchEvents = 1000

// replayBenchProgram is the bench's loop: the runloopGateGreenProgram shape,
// with place actually advancing the state (every Placed does a real fold
// step, so the replay is not a no-op passthrough) and paid returning the desk
// unchanged (the second arm, exercised). One loop per program, so the run
// door names it without ambiguity.
const replayBenchProgram = `module orders exposing (boot, place, paid)

enum OrderMsg {
  Placed(p: Int)
  Paid(id: Int)
}

enum DeskError {
  Busy
}

type OrderDesk {
  open: Int
}

fn boot() -> OrderDesk
{
  OrderDesk(open: 0)
}

fn place(desk: OrderDesk, p: Int) -> Result<OrderDesk, DeskError>
{
  Result.ok(OrderDesk(open: desk.open + p))
}

fn paid(desk: OrderDesk, id: Int) -> Result<OrderDesk, DeskError>
{
  Result.ok(desk)
}

runloop orders
  on inbox(OrderMsg)
  capacity 8
  drain at_most(16)
  state OrderDesk
  init boot()
  pin "bench.pin"
  with record: DbCapability
{
  when OrderMsg.Placed(p) -> place(desk, p)
  when OrderMsg.Paid(id) -> paid(desk, id)
}
`

// replayBenchTrace generates the N-event trace: alternating Placed/Paid (both
// declared variants, the admission order exercised), small payloads so the
// fold state stays bounded. One JSON line per event, the trace file's shape.
func replayBenchTrace(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			fmt.Fprintf(&b, "{\"variant\":\"Placed\",\"fields\":{\"p\":%d}}\n", i%5+1)
		} else {
			fmt.Fprintf(&b, "{\"variant\":\"Paid\",\"fields\":{\"id\":%d}}\n", i)
		}
	}
	return b.String()
}

// runTB is runCLI for benchmarks (runCLI takes *testing.T).
func runTB(tb testing.TB, args ...string) (code int, stdout, stderr string) {
	tb.Helper()
	var out, errOut bytes.Buffer
	code = run(args, strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
}

// writeBenchSource writes the bench program to a temp file, the writeRaw
// spelling TB-generic (the program literal carries its own module header, so
// no withModuleHeader dance).
func writeBenchSource(tb testing.TB) (source, events string) {
	tb.Helper()
	dir := tb.TempDir()
	source = filepath.Join(dir, "orders.belay")
	if err := os.WriteFile(source, []byte(replayBenchProgram), 0o644); err != nil {
		tb.Fatalf("write source: %v", err)
	}
	events = filepath.Join(dir, "events.jsonl")
	if err := os.WriteFile(events, []byte(replayBenchTrace(replayBenchEvents)), 0o644); err != nil {
		tb.Fatalf("write events: %v", err)
	}
	return source, events
}

// BenchmarkRunloopReplay1KEvents is the V-4 instrument: the pin regenerated
// ONCE from the generated 1,000-event trace, then each timed iteration is one
// full clean `belay run --events` replay through the real door. The logged
// figures are the trace's byte size and the per-event upper bound.
func BenchmarkRunloopReplay1KEvents(b *testing.B) {
	source, events := writeBenchSource(b)
	trace := replayBenchTrace(replayBenchEvents)

	// Setup, untimed: commit the record this benchmark replays against.
	if code, _, stderr := runTB(b, "pin", "--update", "--events", events, source); code != 0 {
		b.Fatalf("pin --update exit = %d, want 0 (stderr %q)", code, stderr)
	}

	b.Logf("trace: %d events, %d bytes (raw JSONL), replayed through the real run door",
		replayBenchEvents, len(trace))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		code, stdout, stderr := runTB(b, "run", "--events", events, source)
		if code != 0 {
			b.Fatalf("run --events exit = %d, want 0 (stderr %q)", code, stderr)
		}
		if !strings.Contains(stdout, "event: Placed ok") || !strings.Contains(stdout, "event: Paid ok") {
			b.Fatalf("replay did not exercise both arms:\n%s", stdout)
		}
	}
	b.StopTimer()

	// The honest figure, in the output the recording lane copies: ns/op is
	// the whole replay; ns/op ÷ events is the per-event upper bound.
	b.Logf("per-event upper bound: ns/op ÷ %d events", replayBenchEvents)
}

// BenchmarkRunloopReplayDoorOverhead is the same door, the minimal 2-event
// trace (the runloopGateTrace shape): its ns/op is the door's fixed share —
// load, check, stream setup, record compare — so the 1,000-event benchmark's
// per-event figure can be stated as a MARGINAL cost too, not just an upper
// bound. Same setup discipline: the pin regenerated once, untimed.
func BenchmarkRunloopReplayDoorOverhead(b *testing.B) {
	dir := b.TempDir()
	source := filepath.Join(dir, "orders.belay")
	if err := os.WriteFile(source, []byte(replayBenchProgram), 0o644); err != nil {
		b.Fatalf("write source: %v", err)
	}
	events := filepath.Join(dir, "events.jsonl")
	minimal := replayBenchTrace(2)
	if err := os.WriteFile(events, []byte(minimal), 0o644); err != nil {
		b.Fatalf("write events: %v", err)
	}
	if code, _, stderr := runTB(b, "pin", "--update", "--events", events, source); code != 0 {
		b.Fatalf("pin --update exit = %d, want 0 (stderr %q)", code, stderr)
	}
	b.Logf("trace: 2 events, %d bytes — the door's fixed share", len(minimal))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		code, _, stderr := runTB(b, "run", "--events", events, source)
		if code != 0 {
			b.Fatalf("run --events exit = %d, want 0 (stderr %q)", code, stderr)
		}
	}
}

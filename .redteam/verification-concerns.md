# Verification concerns — surfaced by the first consumer (the records-indexer)

> **Status:** recorded 2026-12-24; verification-quality concerns, NOT blockers —
> none gates the indexer's v1. Source: the indexer's first working session
> against the record-surface surface (bulk, nullable, keyed mutation —
> [design-record-surface.md](design-record-surface.md)). The four, in the
> reporter's priority order. Complements the open-questions tail of
> [findings-language-surface-limits-2026-12-24.md](findings-language-surface-limits-2026-12-24.md)
> (V-2 already appears there as open question 1; this file is the consumer's own
> record, not a duplicate-lane finding).

## V-1. The rows_since tier-parity smell — THE SHARP ONE

A **same-program-different-result divergence the current parity net provably
cannot see**: `rows_since` is a time-window query whose results depend on *when*
it evaluates relative to other requests' writes — under concurrent serving, two
observations of the same program state can legally differ, and the parity net
(the corpus, the differential tests, the serial-vs-concurrent pin) cannot catch
a divergence that is *legal by the time semantics*.

Crack-shaped because the program-identity property's proof (the concurrency
arc's harness — [design-concurrency.md](design-concurrency.md) §4) asserts
per-request responses identical *given the same db state* — but the db state a
concurrent request observes is schedule-dependent, and `rows_since` reads the
clock.

**Nature:** not a bug — a semantic boundary the honest-limits docs should name,
and the program-identity property's statement should carve out explicitly
("per-request determinism given its db interactions" already implies it, but the
carve-out should be explicit and pinned).

**Owner decision deferred:** name the boundary in the docs now, or design the
deterministic-observation mode later.

**RESOLVED (owner, 2026-12-24): OPTION B — make it testable anyway.** The
deterministic-interleaving pin: the concurrency harness's admission FIFO already
owns the order (no production hook — `rt.admissionNext` is the witness), so run
the same σ twice and assert identical `rows_since` results *given the identical
admission order*. The goroutine lottery stops mattering because the harness
doesn't use it. The boundary itself gets NAMED in the honest-limits docs
(time-window queries are schedule-observable) AND pinned. The deeper
snapshot-semantics option — a request's `rows_since` sees exactly the writes
admitted before it — is recorded as the design fork, deferred until a customer
needs deterministic time-window reads.

## V-2. The db-equality definition

The observation half of the rebuild idiom (INDEX-DON'T-REPLACE: the same vault
produces the same db content — but *equal how*?). Byte-equality of the fields
blob? Semantic equality of the records? The definition is load-bearing for the
indexer's rebuild-compare and unwritten.

**Likely the next design note** (the reporter's assessment).

**RESOLVED (owner, 2026-12-24): SEMANTIC EQUALITY.** The natural-key →
fields-content mapping, order-insensitive; ids are treated as
derived-and-non-comparable (deterministic for the same ingest, unstable across
ingest-order changes). Byte-equality is excluded outright — the sealing nonces
are fresh per write, so identical content under sealing is impossible, full
stop. The honest statement is: *the same vault produces the same RECORDS.*

**RESOLVED — see the definition in db.md + the GRAMMAR pointer.** The full
definition is recorded in the V-boundaries paragraph of
[db.md](../docs/agent/blocks/db.md) — the natural-key → fields-content
mapping, order-insensitive; the identity columns (`id`, `owner`, `org`,
`created_at`) derived-and-non-comparable (`id` is `MAX(id)+1` at write time,
`created_at` is the harness-clock stamp); byte-equality excluded outright
because the sealing nonces are fresh per write — with the rebuild-compare
implementation contract (compare the natural key → fields mapping,
order-insensitively; never the bytes, never the identity columns). The GRAMMAR
pointer: GRAMMAR.md's serve-concurrency section carries the sibling V-1
boundary this definition is read against — a time-window read observes time,
so the store state a rebuild-compare's second ingest observes is
admission-position-dependent; the compare therefore settles against the
RECORDS (this definition), never against bytes or stamps. This section keeps
the one-line ruling; db.md is the definition's single source.

## V-3. The measured rebuild economics

Now cheap to measure with the bulk surface (the chunked transaction landed —
[design-record-surface.md](design-record-surface.md) §2) — the rebuild's actual
cost at vault scale is unmeasured. Not a design item; a **measurement task** with
the bulk surface as the instrument.

**RESOLVED (owner, 2026-12-24): DO IT.** The bulk surface (the chunked
transaction, [design-record-surface.md](design-record-surface.md) §2) is the
instrument: a benchmark run, and a number in the docs.

**MEASURED (2026-12-24).** Instrument:
`interp/dbcore_bulk_bench_test.go` — `BenchmarkBulkInsertFor1KiBBatch`, driven
through the REAL write path, nothing stubbed: the capability verb
(`insert_for`, collections form), the parent's 1 MiB chunking (`chunkBulkRows`),
the MAC'd op stream, the child's per-call cross-frame transaction (ONE
transaction across every frame, committed on the Final frame — so the
transaction size is the whole call), and per-row sealed-at-rest encryption (the
test seal key delivers SEALED mode, the dbcore tests' pinned path). The corpus
is the vault-scale rebuild's shape: 1,000 records × ~1 KiB of fields per call.

The numbers (the exact invocation:
`go test -run='^$' -bench='BenchmarkBulkInsertFor' -benchtime=10x ./interp`;
the file's header comment names it too):

- **Throughput: ~730 records/sec** (1.370 s per 1,000-record × ~1 KiB batch at
  `-benchtime=10x`; the fresh-empty-table batch at `-benchtime=1x` is 1.351 s
  ≈ ~740 records/sec — table growth is nearly free, within ~1.5% over ten
  batches, matching the child's O(1) `MAX(id)+1` id stamp).
- **Frames per 1,000-record batch: 2 frames, 1,075,218 wire bytes** (~1.05 MiB
  — the parent's 1 MiB chunk boundary: one full frame plus the remainder;
  measured by `chunkBulkRows` over the same corpus with the store's real wire
  scope).
- **Transaction size: the whole call** — the child holds one transaction
  across both frames and commits on the Final frame (all-or-nothing per bulk
  call, per record-surface §2's design).
- **Wall time:** ~18 s total for the 10×-batch benchmark run including the
  one-time child build and gym setup; the batch itself is the 1.37 s figure.

Conditions: one machine (AMD Ryzen 7 Pro 7735U, linux/amd64, Go's amd64
backend), the audited go.sqlite child on a LOCAL sqlite file, sealed mode (the
test seal key), `-benchtime=10x`. Honest framing: this is ONE machine's
baseline — the regression-tracking reference, not a throughput claim; a
different disk, seal key length, or child build shifts it. At this rate a
10,000-record vault rebuild re-ingests in ~14 s through the full audited path;
the figure to compare a future direct-load transport against.

## V-4. F-3 replay economics

The runloop's replay cost under the concurrency arc's trace/admission-order
semantics ([design-concurrency.md](design-concurrency.md) §4.3–§4.4) — same
class as V-3: **measurement, not design**.

**RESOLVED (owner, 2026-12-24): DO IT.** Same class — measure the replay cost
under the admission-order trace semantics
([design-concurrency.md](design-concurrency.md) §4.3–§4.4).

**MEASURED (2026-12-24).** Instrument:
`cmd/belay/runloop_replay_bench_test.go` — the REAL run door
(`belay run --events <trace> <source>`), nothing stubbed: the whole door
invocation, load and check and the admission-order replay and the record
compare (`run`, the driver's entry, invoked directly with TB-generic
wrappers). The program is the runloopGateGreenProgram shape (two variants, one
arm each, handlers returning `Result<state, _>`) with the place arm actually
mutating the state, so every event does a real fold step. The trace is
GENERATED (1,000 events alternating the two variants — admission order IS
trace order, §4.4's pin), and `belay pin --update --events` runs ONCE in
setup, committing the record the replay then verifies against.

The numbers (the exact invocation:
`go test -run='^$' -bench='BenchmarkRunloopReplay' -benchtime=10x
./cmd/belay`):

- **1,000-event clean replay: 10.67 ms/op** (`BenchmarkRunloopReplay1KEvents`,
  10 iterations).
- **The door's fixed share: 0.78 ms** (`BenchmarkRunloopReplayDoorOverhead` —
  the same door on a 2-event trace: load, check, stream setup, record
  compare).
- **Marginal per-event cost: ~9.9 µs/event** ((10.67 − 0.78) ms ÷ 1,000); the
  naive per-event figure is ~10.7 µs/event (ns/op ÷ 1,000, the upper bound the
  benchmark logs).
- **Trace bytes: 38,445 bytes for the 1,000-event trace** (raw JSONL, ~38
  B/event) — the trace's wire shape; the committed record is the trace plus
  the record overhead (the state digests and the admission-order commitment).

Conditions: one machine (AMD Ryzen 7 Pro 7735U, linux/amd64), the in-process
interpreter replay path, `-benchtime=10x`, the record committed before the
timing loop. Honest framing: ONE machine's baseline — the regression-tracking
reference, not a throughput claim. At this rate a 10,000-event session's
admission-order replay re-verifies in ~107 ms through the real door; the
figure to compare the compiled C tier's replay against.

## Cross-refs

- **Program-identity property:** `.redteam/design-concurrency.md` §4
  (§4.1 statement, §4.3 the environment-stream carve-outs, §4.4 the pin).
- **Rebuild idiom:** the records-indexer seed (the vault's
  `projects/agent-records-indexer/README.md`; the indexer is a separate repo —
  see `.redteam/design-tenancy-kinds.md` §3 for the first-customer framing).
- **Bulk surface:** `.redteam/design-record-surface.md` §2.

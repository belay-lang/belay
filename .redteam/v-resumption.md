# V-resumption map — the verification concerns resolved AND measured

Session: subagent, V-1 → V-4. Repo: Personal/belay, branch main, HEAD b7e7aa2
(the V-ruling amendment commit). No pushes/fetches. One test suite at a time.
Step budget: 300.

## The four concerns
- V-1 rows_since boundary: named in GRAMMAR.md serve-concurrency + db.md posture;
  deterministic-interleaving pin in cmd/belay (harness σ ×2, identical
  rows_since results given identical admission order).
- V-2 db-equality definition: semantic equality, natural-key → fields, ids
  derived-and-non-comparable, byte-equality excluded. Written in
  verification-concerns.md V-2 + db.md (rebuild story).
- V-3 rebuild economics: benchmark ~1,000 records × ~1KiB via real path;
  numbers + conditions into V-3 section.
- V-4 F-3 replay economics: benchmark on runloop replay path (I6 machinery);
  numbers + conditions into V-4 section.

## Read order done
- [x] docs/AGENT-INDEX.md
- [x] AGENT-INDEX blocks: gates, discipline (db block's V-boundaries paragraph read in the working diff)
- [x] .redteam/verification-concerns.md
- [x] cmd/belay/serve_concurrent_rows_since_test.go (the V-1 pin, on-disk)
- [ ] .redteam/design-concurrency.md §4 (carve-out list — cite check only)

## Progress
**V-1→V-4 DONE, committed 96fc031 (2026-12-25).** All four concerns carry rulings + delivered evidence in verification-concerns.md; the tree is clean at main [ahead 1, unpushed].
- [x] Oriented: HEAD b7e7aa2; tree UNCOMMITTED exactly as the brief said (GRAMMAR.md + db.md modified; v-resumption.md, serve_concurrent_rows_since_test.go, dbcore_bulk_bench_test.go untracked). Not reset.
- [x] V-1 pin verified on disk (cmd/belay/serve_concurrent_rows_since_test.go, the drained-FIFO σ×2 pin); green under -race per the prior lane's report — full-suite re-verify happens at the gates.
- [x] V-2 definition verified on disk: db.md's V-boundaries paragraph carries the full semantic-equality definition; verification-concerns.md §V-2 carries the RESOLVED ruling + definition + the "see db.md + the GRAMMAR pointer" tail line.
- [x] Corpus count verified: the actual sidecar count is 182 (find testdata/redteam -name '*.expect' | wc -l → 182), matching gates.md and the count pin — the 172 figure in the resumption notes was STALE (the record-surface I6 re-pin added 10 fixtures). No doc edit needed for the count.
- [x] V-3 measured: BenchmarkBulkInsertFor1KiBBatch compiled (fixed unused `root`; build.Dir = repo root) and run — 10×: 1.370 s per 1,000-record × ~1 KiB batch ≈ ~730 rec/s; fresh-table 1×: 1.351 s ≈ ~740 rec/s (growth ~free); chunking 2 frames / 1,075,218 wire bytes per batch; transaction = whole call (commit on Final); sealed mode, local go.sqlite, Ryzen 7 Pro 7735U linux/amd64. Recorded in verification-concerns.md §V-3.
- [x] V-4 measured: cmd/belay/runloop_replay_bench_test.go written and run — 1,000-event generated trace (38,445 B JSONL), pin --update --events once untimed, then `belay run --events` via run() with TB wrappers: 1K replay 10.67 ms/op; door fixed share 0.78 ms (2-event bench); marginal ~9.9 µs/event. Recorded in verification-concerns.md §V-4.
- [x] Gates: gofmt clean; go build ./... OK; V-1 pin re-verified GREEN under -race (4.7 s); go vet ./... clean; REFERENCES.md regen'd (GRAMMAR line-shift only, no new citations); sitegen idempotent (no public/ change); diagnostics unchanged (no regen). Full suite + corpus: in flight.
- [x] Full suite: `go test -count=1 -timeout 30m ./...` ALL GREEN — 23 packages ok, backend 973.8 s dominates, cmd/belay 106.6 s, interp 7.0 s, ~19 min total.
- [x] Corpus: `go run ./cmd/belay test` → **182/182 pass, 0 fail** (the count pin's verified figure; the 172 note was stale).
## Land
Commit: `redteam: the verification concerns resolved and measured — the rows_since boundary pinned, db-equality defined, the rebuild + replay numbers recorded` (explicit adds). Then git status -sb, report, STOP.

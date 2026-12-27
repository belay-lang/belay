# The dual-compare pattern (derived-store rebuilds)

> **Every derived-store rebuild is wrapped in two compares: a pre-ingest
> drift check (before the write — this is where divergence is *detected*)
> and a post-ingest convergence proof (after the write — 0 changed / 0
> extra / 0 missing — the rebuild's *receipt*, never its detection).**
> The records-indexer proved the pattern on a real consumer (the recall
> build; the findings ledger, 2026-12-26, ratified); this note names it as
> a house pattern so the next consumer reaches for it rather than
> rediscovering it. The design record is
> `.redteam/design-consumer-feedback.md` §7.2.

## The shape

A derived store is any store whose contents are a projection of a source
of truth — a search index over documents, a cache over rows, a replica
over a primary. Rebuilding one is an ingest: read the source, write the
derived form, in bulk. The pattern wraps that ingest in two compares,
in this order:

1. **Pre-ingest drift check.** Compare the derived store against the
   source of truth *before* the write. This is where divergence is
   detected — the mutation-catch's home. A drifted derived store is a
   finding about the *previous* sync, reported before this rebuild
   touches anything.
2. **The ingest.** The write itself rides the bulk keyed surface —
   `upsert_for(p, [r…])`, one call, all-or-nothing — so the rebuild is
   atomic per call and every record's conflict resolution is the store's
   native insert-or-REPLACE-ALL-FIELDS (the RowStore seam, RUN-3).
3. **Post-ingest convergence proof.** Compare again, *after* the write.
   The proof's clean answer is 0 changed / 0 extra / 0 missing — the
   receipt that this rebuild converged, never a detection mechanism.

## Why the order is load-bearing

A correct REPLACE-all-fields upsert is idempotent: ingesting the same
source twice leaves the store identical. That property is exactly why the
post-ingest compare **always comes back clean** when the write is
correct — regardless of what the pre-state was. So a post-ingest compare
*alone* cannot catch drift: the corruption it should have caught happened
before the rebuild, and the rebuild's idempotent write washed over it.
Divergence must be detected **before** ingest; the post-ingest compare is
the receipt that proves convergence, never the detection.

## The compare's contract (semantic equality)

The compare implements against the V-2 definition (the verification
concerns' db-equality ruling, cross-referenced from the db block): *the
same source produces the same records* — the natural-key → fields-content
mapping, order-insensitive.

- **Never the bytes.** At-rest sealing uses a fresh nonce per write, so
  identical content under sealing is byte-identical never — byte
  comparison is impossible under sealing, full stop.
- **Never the identity columns.** `id` is `MAX(id)+1` at write time
  (deterministic for one ingest order, unstable across ingest-order
  changes) and `created_at` is the write's harness-clock stamp. A rebuild
  in a different order legally re-stamps both.

## Where it applies

Every derived-store rebuild: an indexer's reindex, a cache warm, a
replica catch-up, a migration's copy phase. The pattern is a discipline,
not a mechanism — Belay ships the pieces (the bulk keyed surface for the
ingest, `rows_since` and the scoped reads for the compare sides), and the
consumer supplies the compare. The reference implementation is the
records-indexer's CLI (the recall build, ledger 440: the drift check and
the convergence proof landed as two commits, `ab0ced8` + `98ec524`).

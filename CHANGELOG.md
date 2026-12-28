# Changelog

This file is the user-facing summary. The full development record — every
milestone, decision, and named limitation, M1 → present — is
[docs/HISTORY.md](docs/HISTORY.md), which is the log this file points at.

## v0.1.7

Released 2026-12-28.

- **Fix** — `authcore`: the signing-key fd is duplicated before wrapping —
  `os.NewFile`'s finalizer could close borrowed descriptors (the
  supervisor's fd is never touched; the dup is closed, the borrowed number
  stays open). fd-key callers: `belay serve --key-fd`, `belay-db`,
  `belay-db-pg`. (`af6ec70`)
- **Fix** — `scripts`: the projection's count guard watches main, not the
  `--all` ref union — a fetched public tag history made the union disjoint
  (the filter never dropped commits; the guard now checks the invariant it
  means to check). (`48140d0`)

## v0.1.6

Released 2026-12-28.

- **Language** — the consumer-feedback arc: bulk keyed mutation
  (`upsert_for`/`delete_for_key` — one call, all-or-nothing on the chunked
  per-call transaction), the taint predicates (`contains` accepts `Tainted`
  receivers — polymorphism, not a sanitize verb), the windowing collections
  (`sort_by`/`sort_desc`/`tail`/`slice`), and the diagnostics standard
  (79 E-codes audited; every one now names the repair).
- **Tool** — the record-surface riders pulled: the scoped keyed deletes on
  the `Records.scoped(p)` handle (R13) and the run door's `--body-file`
  ingress (R14). The red-team corpus is at **194/194 pinned verdicts**.

## v0.1.5

Released 2026-12-24.

- **Backend** — the concurrency arc: route bodies run concurrently behind
  the bounded `--max-in-flight` admission gate (default 64), the
  program-identity property pinned under `-race`, and `random`/`clock`
  derive from the admission order.

## v0.1.4

Released 2026-12-23.

- **Language** — the indexer-prerequisites arc: the multi-table db wire,
  the tenancy kind clause (owner/org/admin, program-derived binding), and
  the zero-row trap closed at check.

## v0.1.3

Released 2026-12-23.

- **Tool** — the secrets store: `.belay-secrets` sealed at rest (AEAD,
  era tags, the loud wrong-key refusal), the `Secret<T>` field layer, and
  run/serve's fail-closed unlock. Also `belay new --seed` and the
  gate-enforced repo map of the tree.

## v0.1.2

Released 2026-12-21.

- **Backend** — the body-binder catch-up: both tiers bind typed JSON
  request bodies at full error parity; the compiled-tier divergence list
  is empty.
- **Tool** — the `belay/htmx` example pack content for the shipped
  fragment door.

## v0.1.1

Released 2026-12-21.

- **Language** — the Postgres engine landed: the pack-ization chain
  complete, the two engines (bundled SQLite and the `belay-db-pg` child)
  parity-proven 9/9 on the wire.
- **Backend** — the C-parity arc: the six-world parity matrix hard-asserts
  with zero skips; compiled Hx is at full parity with the interpreter.

## v0.1.0

Released 2026-12-19.

- The public flip: the repo `github.com/dfgoodfellow2/belay-lang` went
  public and the GO was declared under the three-decision rule.
- **Tool** — `belay test` pins the red-team corpus behind the verdict-diff
  gate (every push, every PR, and a nightly cron); the release workflow
  builds binaries and packages per platform.

## Categories

- **Language** — grammar, checker, verifier, and verdict changes (including
  named soundness retractions, which are their own headline).
- **Tool** — the `belay` CLI: new verbs, flags, diagnostics, exit codes.
- **Backend** — the C tier, the runtime, and the compiled serve tier.
- **Fix** — product defects shipped in a release that need their own
  version, each entry naming the defect, the repair, and the commit ref.
- **Compatibility** — breaks and editions; each entry names the migration.
- **Docs** — the docs/ set and the wiki projection.

## Honest limits

Each release body carries the honest limits — read before first run.

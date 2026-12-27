# The red-team corpus (testdata/redteam)

The curated regression corpus `belay test` executes. Every fixture carries a
human-owned `.belay.expect` sidecar pinning its verdict — a single fixture is
`<name>.belay` + `<name>.belay.expect`, a project fixture is a directory whose
root `check.expect`/`run.expect`/`proof.expect` sidecar selects the door — so
a verdict change is a hard failure, not a warning
([gates.md](../../docs/agent/blocks/gates.md)). The corpus is the verdict
oracle: **194/194 pinned verdicts** as of 2026-12-27, and the count grows only
deliberately (the doc counts are pinned by `cmd/belay/corpus_count_pin_test.go`).

## The `{TMP}` placeholder

A sidecar `args` entry may carry `{TMP}`: the runner expands it to the OS temp
dir (`os.TempDir()`) when it prepares the invocation — for fixtures needing a
platform-honest absolute path. On Windows a literal `/tmp/x.sqlite` is rooted
but not absolute (`filepath.IsAbs` false), so a gate demanding an absolute path
refuses it for the wrong reason; `{TMP}/x.sqlite` stays OS-neutral in the
sidecar while the path the gate sees is absolute on every host.

## The families

| Family | Pass / arc | What it pins |
| --- | --- | --- |
| `control_*` | standing controls | the negative controls the launder families are measured against: direct/record/enum taint flow refused `E_TAINT`, concurrent determinism, the validated-clean path |
| `d02_*` | the M-series dogfood wave | a false claim is refused at the proof door (`E_COUNTEREXAMPLE`), never silently accepted |
| `db_insert_readback` | the data-plane / db foreign arc | insert-then-readback through the db foreign returns the stored row |
| `db_secret_*` | the storage arc (I7, the Secret field layer) | the seam admits the app's own plaintext into a `Secret<String>` rows field (green under `world local`); the read-back wraps the stored field as the opaque `secret(Credentials.token)` — never the plaintext (the no-echo pin); and the advisory lint's closed trigger list is pinned byte-exact by the sidecar `claims` rows (advisory only, never a refusal) |
| `eg1_/eg2_/eg3_*` | the runloop ergonomics arc (EG-1..3) | pure-loop capability declarations (`E_RUNLOOP_CAPABILITY_UNDECLARED`), the break grammar (`E_PARSE` on premature break), min/max claims on loops |
| `f3_*` | the two-door divergence hunt | a bare `len(xs)` once passed check and failed run — both doors must agree (`E_TYPE`) |
| `f5_*` | the RUN arc | the runloop route dispatch: replay settles from the committed pin, then the route dispatches |
| `f6_*` | onboarding test #1 (2026-12-19) | the validated-constructor discoverability gap: an improvised sanitizer shape refuses with a teaching diagnostic (`E_TYPE`) |
| `g01_/g01b_/g01c_/g01d_/g01e_*` | Grok M18–20 wave 2, closed by the M22 fixes | the taint-laundering family — generic parameter, enum payload, method, field, and capability-argument paths all refuse `E_TAINT` |
| `g03b_*` | pass 13 parser lane | the paren-receiver desugar: `.field` on a parenthesized receiver parses to the dotted name — same node, same `E_TAINT`, both spellings |
| `g05e/g05f/g05g/g05i_*` | the fs-capability escalation hunt | `FsRead` cannot escalate to `FsWrite` via calls, field expressions, GET routes, or unknown lets (`E_TYPE`) |
| `grok_*` | Grok 4.7 wave 2 (M25) | capability sinks, field/method taint, and the interpreter's own laundering paths all refuse |
| `hx_fragment_route` | the htmx door (C-parity increment 4) | the fragment door end to end: a `Tainted<String>` body, the validated `HX-*` channel, the `text/html` fragment response |
| `it2_/it3_/it5_*` | the iteration arc (IT-4/IT-5) | `at_most` is a safety bound, not a truncation point (`E_LOOP_*`); aggregates decide empty scopes; the Apsis cadence-loop shape |
| `kind_*` | the indexer-prerequisites arc (I2+I3) | the declared `kind` clause on the role→scope edge: an honest role (`Agent`) with `kind owner` receives owner-filtered rows — NOT zero (the pre-I2 trap, pinned by the run-door stdout count); an unknown kind token refuses `E_TYPE` naming the closed set; and an honest role with a scope but NO kind binding and no legacy mapping refuses at CHECK time the moment the program reaches a db surface — the zero-row trap closes at the checker (I3) |
| `kimi_*` | Kimi K3.1 Pro wave 2/3 | audit-record forgery, capability roundtrip laundering, box-field taint, and the missing-row / missing-read nullability refusals |
| `mf_*` (directories) | pass 8 S3 (construct / MF) | module duplication (`E_COLLISION`), module headers, private escaping, and cross-module calls/routes/spawns |
| `p7_*` | pass 7 B4a | mass expiry: the single-logical-counter shape that let an anonymous route mass-expire every live session is closed |
| `p9_*` | pass 9 | a pin path that escapes the source directory is refused at check (`E_PIN_MALFORMED`) |
| `p13_*` | pass 13 (open) | the `Map<Unknown, _>` key-shadowing probe — the known open interp Medium, pinned as-is |
| `pg_*` (directories) | the Postgres pack chain (2026-12-20) | the declared engine is check-green under the audit grant; a missing `postgres.dsn` refuses `E_SECRET_MISSING` at the run door |
| `r1_/r2_/r3b_*` | the report-chain / rows_since arc (FRICTION-1/2) | sealed enum code sets, the scoped range query `rows_since(t)`, the sealed-day `Set<Int>` field |
| `rk1_*` | pass 11 collections (RK-1) | a Map keyed by a flat composite record upserts on the structural key at its sorted position |
| `secret_*` | the SECRETS arc (SE-1/SE-2) | the leak spellings — print, render, return, error-embed, enum payload, composite carrier, route JSON — each refuses `E_SECRET_LEAK` at its own door arm; and consumer-feedback I5 (b): a `secrets.NAME` citation under the base `demo` world (which declares no secrets) is the dedicated `E_UNMATCHED_WORD` surface naming the WORLD as the problem with the world-table repair — declare the secret, or check/run in a world that does (`--world local`) — never the misleading unknown-symbol shape |
| `bulk_*` | the record-surface arc (I3) | the collections form of `insert_for(p, [r…])` is THE bulk spelling — one call, all-or-nothing: a 3-record call round-trips in the caller's order (count widens by exactly 3), and a list that cannot apply whole (records naming two tables) refuses the whole call at the verb before any record of it applies (the child-side chunked-transaction rollback + the named-record refusal is pinned at the child's unit + parity surface — the corpus tier is the sandbox, no child binary is built at corpus time) |
| `scoped_delete_for_key` | the record-surface riders (§14 R13) | the SCOPED keyed delete: `Records.scoped(p)`'s `delete_for_key` takes the key with NO Principal (the handle names the table) and admits a RUNTIME-BUILT key list — a list naming an absent key denies the WHOLE call with the earlier key surviving the rollback (read back through the handle's own `row_for_key`), then a list of one key deletes through the same bulk call; the bare-key `db.delete_for_key(p, key)` spelling is unchanged beside it |
| `nullable_*` | the record-surface arc (I4) | `String?` is the nullable field: the omission is legal and rides the wire as the key's absence (the read-back answers ABSENT under the has-guard); an unguarded nullable read refuses at check (`E_HAS_GUARD` naming the exact guard spelling); the aggregate fold skips absent (the avg divisor is the folded count, not len(rows)) and a present non-Int still stops loudly (`E_RUNTIME`); and consumer-feedback I5 (a): the marker's PREFIX spelling (`?Secret<...>`) refuses `E_PARSE` with the hint naming the exact trailing spelling (`Secret<String>?` is legal) |
| `key_declare`/`upsert_*`/`delete_for_key`/`secret_nullable_*` | the record-surface arc (I1/I2 + I4 §3.7) | a `key` field declares the table's natural key (check-green; single = length 1); `upsert_for` is native-atomic REPLACE — the second upsert on the same key drops the field the source dropped (the has-guard says so) and the count never moves; `delete_for_key` deletes scoped (a second delete of the same key answers `DbError.denied`); a keyed verb is SCOPED — a foreign-owned key answers denied and inserts nothing beside (the absent-key insert control moves the count by exactly one, proving the denial); `Secret<String>?` composes and the no-echo wrap holds under the has-guard (`secret(Credentials.token)` on the present face, the absent face answers without any Secret value existing) |
| `st1_`, `st2_*` | the storage arc (I5) | a declared field named `id` is `E_ROW_RESERVED` (ruling 2/3), and a mapped `go.sqlite` foreign with no `engine:` clause refuses `E_ENGINE_UNDECLARED` at the run door behind its birth-grant audit (ruling 6 — no default engine) |
| `t1_/t2_/t3_/t4_*` | the transport / run / time arcs (T-1..T-4) | body schema taint, the Reply status surface, the pagination cap, and duration-literal sugar (pass 8 S5: year/month refused `E_PARSE`) |
| `tp1_/tp2_*` | the trace-pin arc (TP-1/TP-2) | the committed record format and uncovered arms; the ensures failure and the replay divergence at run |
| `trusted_*` | M22 fix 4 (the audited-foreigns gate) | a source-declared `foreign trusted` is refused `E_FOREIGN` — trust requires the human audit grant |
| `vb1_/vb2_*` | the tracepin version arc (VB-1) | the record format's version header: headerless and newer versions refuse `E_PIN_MALFORMED`; deprecated is still accepted |
| `w2_*` | wave 2 panel (M25) | named-arg grammar, interface conformance, legacy capability types, dispatch partitioning, and the unary-negation proof honesty |
| `w3_*` | wave 3 | call/spawn requirement obligations, duplicate sinks and hidden mains (`E_COLLISION`), world reservation, law range gaps, migrations, GET safety |
| `w40_*` | M40 doors-close | a `DbScope` is request-scoped authority, never record storage or spawn-passable (`E_SCOPE`) |
| `max_by_string_*`/`min_max_string_*`/`agg_string_*` | the consumer-feedback arc (I3) | `max_by`/`min_by` (every spelling) fold the Ordered domain — the brief verb `db.max_by_for(p, .topic, .date)` IS "the latest date per topic", one call over ISO-8601 dates (byte-lexicographic = chronological), with the scalar `min_for`/`max_for` pair pinned beside it; the arithmetic pair refuses Strings (`E_AGG_TYPE` naming `Int` — summing strings is meaningless) and an Atom value field is outside every verb's domain (`E_AGG_TYPE` naming `Int or String`) — each verb states its domain, never the family's |
| `collection_sort_by_key*`/`collection_sort_desc_*`/`collection_tail_slice_*`/`collection_sort_chain_bypass` | the consumer-feedback arc (I4) | the windowing family: `sort_by(f)` is the function projection (a declared fn spelled by name — first-class fn references are deferred) sorting any `List<T>` ascending over the KEY's own ordering (Int numeric, String byte-lexicographic, stable ties); `sort_desc`/`sort_by_desc` are the one-spelling-per-direction mirrors (no boolean flag); `tail(n)` clamps at the list length and is total, `slice(start, n)` is the [start, start+n) window with the M16 expected failure for an out-of-range start; a non-Ordered key is `E_TYPE` at check and the call-chain receiver bypass (the diagnostics-free peek) fails LOUDLY at run (`E_RUNTIME`) — never a silent no-sort |

The positive-control project directories (`showcase/`, `report_stage/`,
`apsis_spine/`, `attendance-hypothetical/`, `diet-tracker-hypothetical/`,
`tf1_foreign_contract/`) carry their door sidecars at the project root and run
in the same corpus execution.

The raw, unpinned probe set that feeds this corpus lives in
`.redteam/fixtures/` (see that directory's README); probes graduate here with
a sidecar once the fix lands and the behavior is pinned.

## The populated-row gate audit (consumer-feedback arc I6)

**The rule (ledger 239, generalized):** *an empty-set smoke does not run the
per-row branch.* Every fixture whose body branches per row — a `when …
has(…)` guard, an aggregate fold, a comprehension or loop over a
possibly-populated set, a keyed read/delete against store data — either
exercises a populated store or is a declared empty-set control whose
semantics ARE the empty case. A family whose per-row branch is untested by
any fixture is a gap.

Audited family by family against the table above (2026-12-27, HEAD
`4372d50`): **the gap table is empty** — every family that carries a
per-row branch has populated coverage, and the empty-only fixtures are
exactly the declared controls named below. The corpus count is unchanged
by this audit (no new fixtures were needed):

| Family | Per-row branch? | Verdict |
| --- | --- | --- |
| `control_*`, `d02_*`, `eg*`, `f3/f5/f6`, `g01*/g03b/g05*/grok_*`, `hx_*`, `mf_*`, `p7/p9/p13`, `rk1_*`, `t1/t2/t3/t4`, `tp1/tp2`, `vb1/vb2`, `trusted_*`, `w2/w3` | none (taint, proof, capability, grammar, and refusal surfaces; literal-list loops only) | n/a — no per-row branch |
| `db_insert_readback`, `db_secret_*` | yes (insert + read-back, the no-echo wrap) | populated ✓ (`db_insert_readback`: the insert widens the count 4 → 5; `db_secret_no_echo`: a live row's read-back wraps as `secret(Credentials.token)`; the lint/seam faces are check-door declarations) |
| `it3_*` | yes (aggregates, the `s.rows()` fold) | populated ✓ (`aggregate_bad_field`, `cross_scope_aggregate`) + the declared empty-set control `it3_aggregate_empty_set` — legitimately empty-only: the empty-set aggregate semantics (sum 0, count 0, avg `LookupError.empty`) ARE the empty case |
| `it5_*` | runloop form pins, check-door at the corpus tier | n/a at the corpus tier (the loop's run path — the gym fold, the bounded drain — is pinned by the run-door fixtures `f5_*` and `tp1/tp2`, whose committed traces drain real events: populated ✓) |
| `kind_*` | yes (the owner filter over store rows) | populated ✓ (`kind_clause_ok`: 10 seeded + 1 inserted answers 1 — the filter's per-row predicate runs over populated data) |
| `kimi_*` | single-row reads | `kimi_missing_db_row` is legitimately empty-only: the missing-row `Result.err` semantics ARE the absence case; the happy face is `kimi_missing_happy` |
| `r2_rows_since` | yes (range windows) | populated ✓ (the 10-row demo spread; both windows counted) |
| `secret_*` | refusals at their own doors | n/a for the refusal faces; `secret_nullable_no_echo_has_guard` carries the populated Secret face ✓ (one absent + one present row) |
| `bulk_*` | yes (per-record application) | populated ✓ (a 3-record call widens the count by exactly 3; the torn-batch refusal refused whole) |
| `nullable_*` | yes (the has-guard, the aggregate fold) | populated ✓ (`nullable_absent`: one absent + one present row, both guard branches; `nullable_aggregate_skip`: 1 present beside 4 absent) |
| `key_declare`/`upsert_*`/`delete_for_key` | yes (keyed reads/REPLACE/deletes) | populated ✓ (`upsert_replace`'s wholesale REPLACE on a live key, `upsert_scoped`'s foreign-key denial + absent-key insert control, `delete_for_key`'s delete-then-miss) |
| `scoped_delete_for_key` | yes (the scoped keyed delete + its runtime-built list) | populated ✓ (the handle's single delete, the denied all-or-nothing list with the surviving key read back through the handle's `row_for_key`, then the one-key list deleting through the same bulk call) |
| `st1_`, `st2_*`, `it3_declare_first`, `pg_*` | refusal doors (the child never serves rows) | legitimately empty-only: the semantics ARE the refusal (`E_ROW_RESERVED`, `E_ENGINE_UNDECLARED`, declare-first, the DSN refusal) |
| `max_by_string_*`/`min_max_string_*`/`agg_string_*` | yes (the Ordered-domain folds) | populated ✓ (the app-seeded posts after the demo rows are cleared) + the check-time domain refusals |
| `collection_*` | yes (sort/tail/slice over list elements) | populated ✓ (literal lists; the bypass control fails loudly at run) |
| `w40_*` | scope-lifetime surfaces | n/a (the positive controls count; the rejects refuse at check) |
| `it2_*` | loops over literal lists / numeric ranges (the `at_most` bound, the break escape, the non-collection refusal, the trip-overflow parity, the unbounded counted loop) | n/a — no store per-row branch (the loop semantics are checked against literals; no db surface in the bodies) |
| `r1_*`/`r3b_*` | none (enum dispatch over the replayed trace events; `Set<Int>` ops over literal sealed sets) | n/a — no per-row branch against store data (the payloads and sets are literals; no db surface) |
| the positive-control project dirs (`showcase`, `report_stage`, `apsis_spine`, `attendance-hypothetical`, `diet-tracker-hypothetical`, `tf1_foreign_contract`) | pre-seeded / positive paths | populated ✓ by construction: `report_stage` reads live store rows (`row_for` over the seeded Students — the per-row path runs populated), `apsis_spine`'s run path replays real events into the mastery-row fold (the rows list is populated by the run), `showcase` is the pinned feature tour (no store surface), `tf1_foreign_contract` is the foreign-contract/proof surface (no store per-row branch), and the two `*-hypothetical` dirs are evaluation records (README-only — no executable body, hence no per-row branch) |

# Design — the consumer-feedback arc (six rulings, 2026-12-24/25)

> **Status:** designed 2026-12-26, build-planned, **BUILT** (I1–I6 landed 2026-12-26/27; I6 close §13). **Designer:** `agent:implementation-specialist` (deepseek-v4-pro). **Repo state at design:** `main` @ `33a9bee` (HEAD past `b7e7aa2`; `33a9bee` is the V-ruling commit `redteam: the verification concerns resolved and measured`). The consumer-feedback arc follows the merged line.
>
> This document is the design the flash lanes execute. It is read top-to-bottom; §11 is the build plan (the storage-arc §7 standard), the definition-of-done is at the foot of §11.

---

## §0. The rulings, verbatim-in-intent

The six rulings from the owner's 2026-12-24/25 design conversation (this arc's inputs; the findings ledger's dogfood lines are the receipts). Restated in intent, not reworded past meaning:

1. **R12 first: bulk keyed mutation.** `upsert_for(p, [r…])` and `delete_for_key(p, [k…])` take collections riding I3's chunked transaction (per-call-ID, all-or-nothing, the rollback naming the record). Each row's conflict resolution is the existing native `ON CONFLICT`. **The E2BIG ingress is SUBSUMED** — records are data; the bulk path is the answer; `--param`'s 128KB limit becomes a documented non-issue with the bulk path named as the answer for big records.
2. **The taint predicates: POLYMORPHISM, not a sanitize verb.** The owner applied the one-idiom rule — "not both". The reachability analysis: agents reach for plain `contains` first; the polymorphism makes the first instinct work; a sanitize verb is a taught step whose general form is the dangerous unescape path. **`contains` accepts `Tainted` receivers/arguments** (the `Bool` result carries no content — comparisons on tainted data produce untainted booleans; the classic taint-model property). **`contains_fold`** rides as the case-insensitive predicate form. **`.html()` stays the output-seam consumption** (escaping IS the enforcement for things that render). A `sanitize` verb is DEFERRED (recorded: its general form is the dangerous unescape path; designed only if a reviewed-consumption case appears).
3. **`max_by`/`min_by` accept String values** (lexicographic order, documented; ISO dates order chronologically as strings — the indexer's brief verb becomes one call). **`sum_by`/`avg_by` keep refusing Strings** (`E_AGG_TYPE` stays — summing strings is meaningless). The family rule becomes **"each verb states its domain."**
4. **The collections: the consumer set now.** `sort_by` + descending sort + `tail`/`slice` (two consumers' need: the timeline/pagination). **Fold gets its PROPER DESIGN but is NOT built** — the owner's ruling "do the proper design for B": a built-in fold as a controlled recursion primitive, its termination semantics, its relationship to the 256-cap recursion and the runloop; the design section stands as the executed design when scheduled.
5. **The diagnostics audit: FULL.** Every E-code (~80) audited against the standard **"names the repair"** (`E_HAS_GUARD`/`E_SECRET_LEAK` set the bar — "they let a lane repair without guessing"). The counter-examples fixed (prefix-`?` → the hint toward the trailing spelling; `--world demo` for secrets → the error names the real problem; `E_SECRET_MISSING`'s exit-code mismatch (docs 4, run 1) reconciled; the child refusals pointing at `BELAY_DB_SEAL_KEY` → pointing at `belay secrets init`). **The standard documented as the rule for new codes** (the diagnostics block carries it).
6. **Part B's rest: the gate audit + the pattern docs.** The populated-row gate audit (every corpus family checked for populated coverage — "an empty-set smoke does not run the per-row branch" generalized into an audit). **The dual-compare pattern documented as a house pattern** (pre-drift + post-convergence around every derived-store rebuild — the indexer proved it; named in the docs).

The ruling record was filed to the vault (`obsidian finding ... --kind spec`) as part of this arc's close — see the commit body.

---

## §1. The consumer-feedback inventory

The friction list, consolidated from the four perspectives and the findings ledger. Each item carries its receipt (the perspective that surfaced it, the ledger line). These are the *general* needs; the indexer is a witness, never the spec (the agnosticism rule).

| # | Friction | General need | Receipt |
| --- | --- | --- | --- |
| 1 | **The taint seam.** `Tainted<String>` cannot reach `String.contains` or `String.lower`; only `.html()` consumes taint, and it entity-escapes `<> & " '`, so the search filter had to `.html()` both needle and haystack (with a documented `&amp;` literal-entity false positive). | A taint-consuming *predicate* whose `Bool` result carries no content — comparisons on tainted data produce untainted booleans. | perspective `agent-deepseek-v4-pro-2026-12-26.md` (Friction 1); ledger 446 |
| 2 | **The grouped aggregates are Int-only.** `max_by`/`min_by` over a String date (`E_AGG_TYPE: value must be Int`) — "latest date per topic" impossible as one call. | `min`/`max` over the Ordered domain (String's byte-lexicographic `<` is already pinned by EG-3). | ledger 443; perspective `agent-deepseek-v4-pro-2026-12-25.md` (Friction 1) |
| 3 | **The collection family has no fold/sort_by/descending/tail/slice.** No descending sort, no keyed sort, no `List` tail/slice, no fold/reduce, no zip; recursion capped at 256 with no decreases measure. | A keyed/descending sort and a windowing pair (tail/slice) for pagination; a controlled fold primitive. | ledger 444; perspective `agent-deepseek-v4-pro-2026-12-25.md` (Friction 2) |
| 4 | **No list form for `upsert_for`.** `insert_for` has the bulk collection form; `upsert_for` does not — an idempotent rebuild cannot converge at bulk speed (falls back to per-line `upsert_for`). | The bulk collection form on the *keyed REPLACE* verb, riding the same chunked transaction. | ledger 438, 446; perspective `agent-deepseek-v4-pro-2026-12-26.md` (Friction 4) |
| 5 | **The diagnostics counter-examples.** (a) prefix-`?` → generic `E_PARSE` with no hint toward the trailing spelling; (b) `--world demo` default makes `secrets.NAME` fail as a misleading `E_UNMATCHED_WORD`; (c) `E_SECRET_MISSING` docs exit 4 vs run-door exit 1; (d) the child refusals point at `BELAY_DB_SEAL_KEY` instead of `belay secrets init`. | Every E-code names the repair (the `E_HAS_GUARD`/`E_SECRET_LEAK` bar). | ledger 236 (a/b/c/d/f); perspective `agent-hy4-flash-2026-12-25.md` (Friction) |
| 6 | **The E2BIG argv ingress.** `belay run --param` rides argv (Linux `MAX_ARG_STRLEN` 128KB); a 146KB record failed `E2BIG` mid-ingest. | Large-payload ingress by a first-class channel — the bulk path (records are data). | ledger 441; perspective `agent-deepseek-v4-pro-2026-12-25.md` (What didn't) |
| 7 | **The docs gap.** `belay run` refuses trusted foreigns outside a git repo ("no repository root — no human-owned grant boundary") by design but undocumented. | Documented honest limit. | ledger 439 |
| 8 | **The gate gap.** An empty-set smoke does not run the per-row branch — `GET /status` shipped check-green with a `when`-without-`else` that trips `E_RUNTIME` on any populated table. | Every corpus family has a populated-row case alongside the empty set. | ledger 238, 239; perspective `agent-hy4-flash-2026-12-25.md` (What didn't) |

Inventory notes: items 1–4 are language-surface needs (rulings 2, 3, 4, 1 respectively); item 5 is the diagnostics audit (ruling 5); item 6 is subsumed by ruling 1; item 7 is a docs close-out folded into the arc's tail; item 8 is the gate audit (ruling 6). The dual-compare pattern (ledger 440, ratified 2026-12-26) is ruling 6's second half.

---

## §2. R12 — bulk keyed mutation (`upsert_for`/`delete_for_key` take collections)

**The gap.** `insert_for` is the only verb with a collection form (`insert_for(p, row: Row | List<Row>)`, BUILTINS.md:181; the chunked per-call-ID transaction, design-record-surface §2). The keyed verbs are single: `upsert_for(p, row: Row) -> Result<Row, DbError>` (BUILTINS.md:195) and `delete_for_key(p, key) -> Result<Unit, DbError>` (BUILTINS.md:180). An idempotent rebuild (upsert-by-key + delete-gone-keys) cannot converge at bulk speed.

**The design — collections on the keyed verbs, riding the landed machinery.**

- `upsert_for(p, row: Row | List<Row>) -> Result<Row | List<Row>, DbError>` — the mirror of `insert_for`'s collection form, byte-for-byte the same signature shape. The single-row form is the degenerate one-element case (the one-idiom rule already establishes: per-row IS the one-element collection form — no second verb, no second spelling).
- `delete_for_key(p, key: K | List<K>) -> Result<Unit, DbError>` — `K` is the key field's type (String today; composite keys are the recorded relaxation, still single-shipped). The result stays `Unit` all-or-nothing: the bulk delete either removes every key in the call or rolls the whole call back — there is no partial-delete success to report (a `count` result would be a lie under all-or-nothing).

**The mechanics — reuse I3's chunked transaction verbatim.**

- Both ride the existing bulk framing: `mintBatch()` (one call-ID from the set-wide allocator), `chunkBulkRows`'s measured-size packing (1 MiB frames, never a fixed row count), the wire's `Rows`/`Batch`/`Final` envelope, and the child's per-call-ID cross-frame transaction that commits on the `Final` frame. `upsert_for` reuses `OpUpsertFor` with the same `Rows` collection the bulk insert carries. `delete_for_key` extends the op with a `Keys []Value` field (the scalar key's collection form) riding the same `Batch`/`Final` framing — one new field on an existing op, no new op, no wire version bump.
- **Each row's conflict resolution is unchanged**: the child's existing native-atomic `ON CONFLICT` (insert-or-REPLACE-ALL-FIELDS by the key, the record-surface §4 ruling — never check-then-act, never merge). The bulk form changes only *how many rows one call carries*, never *how a single row's conflict resolves*.
- **All-or-nothing, the rollback naming the record.** Any failing record rolls the whole call back and the refusal names the batch-relative record (or key) — the child's existing bulk-transaction unit + parity surface generalizes from insert to upsert/delete; the sandbox's `BulkInsertFor`-twin (`BulkUpsertFor`/`BulkDeleteForKey`) is trivially atomic (no pre-validated list can half-apply).

**The E2BIG subsumption.** The 146KB-`E2BIG` ingress (ledger 441) is *not* a new transport channel. It is the argv ceiling of the one-shot `--param` route channel (`cmd/belay/run.go` — `--param` binds route parameters through argv, capped by `MAX_ARG_STRLEN`). The ruling: **records are data** — a big record belongs on the data plane, not on the route-parameter channel. The bulk keyed surface is the answer: the indexer's ingest (and any consumer's big-record write) rides `upsert_for(p, [r…])` through the foreign's audited op stream, whose per-call payload is bounded by the 1 MiB chunking, not by argv. **The documented disposition**: `--param`'s 128KB limit stays *documented* as the honest one-shot-channel bound, with the bulk path named in the same breath as the answer for records above it. No argv channel is widened; no second ingress verb is added (that would be a competing idiom for "get a big record in").

**The family rule.** The three mutating verbs' signatures now read `Row | List<Row>` (insert, upsert) and `K | List<K>` (delete-by-key), one spelling per job, the degenerate case covered by the general form — the one-idiom discipline the record-surface arc's I6 eviction already enforced for the scaffold's seed route.

---

## §3. R2 — the taint predicates: polymorphism, not a sanitize verb

**The gap.** The search filter (`recall search`) needed `term.contains(...)` on a tainted needle over a tainted haystack, case-insensitively. The checker refuses it: `Tainted<String>` is *not* `String` (`isStringType`, check/check.go — "taint keeps its wrapper property, so a tainted value never silently resolves built-in receiver methods"). The only taint-consuming String verb is `.html()`, which entity-escapes — so the lane `.html()`ed both sides, an escaping-workaround that changes the comparison semantics (`&amp;` vs `&`).

**The reachability analysis (the ruling's why).** Agents reach for plain `contains` *first* — it is the verb the need names. The current state makes that first instinct fail and teaches a second, non-obvious step (`.html()` as a *comparison* decontaminator) whose *general form* — a verb that strips taint and returns content — is exactly the dangerous unescape path. The fix is not a new `sanitize` verb (the one-idiom rule: "not both"; a sanitize verb is the taught step whose general form is the injection seam). The fix is to make the first instinct work.

**The design — the predicate family accepts taint; the `Bool` result carries no content.**

- **`String.contains(String) -> Bool`** (BUILTINS.md:88, `strings.Contains`, byte-exact) accepts a `Tainted` receiver and a `Tainted` argument. The result is an untainted `Bool` — `Bool` carries no content, so no taint can cross the seam. This is the classic taint-model property already stated for `==`/`!=` (check/check.go:1642: "comparison is not a sink: a tainted value may be compared with its clean payload without decontaminating it"). `contains` is a comparison; it joins that property.
- **`String.contains_fold(String) -> Bool`** is the new case-insensitive predicate. ASCII case-folding (`mapASCII`, interp/strmethods.go — the same fold `lower`/`upper` already use) applied to *both* needle and haystack for one comparison, without allocating a new receiver (the "no allocation" contract a predicate can promise; unlike `.lower()`-then-`.contains()` which materializes two lowered strings and *still* wouldn't type-check today because `.lower()` refuses taint). It is the *folded predicate*, not a second general idiom — the case-insensitive search is a named consumer need, and the verb states its domain (ASCII case-fold, byte-exact after folding).
- **`.html()` stays the output-seam consumption.** Escaping IS the enforcement for things that *render*: `.html()` remains the only taint-consuming verb that returns *content*, and that content is the escaped form. The seam splits cleanly: **predicates** (return `Bool`, no content — `contains`, `contains_fold`, and by the same property `starts_with`/`ends_with`) accept taint freely; **the render seam** (`.html()`) is where taint becomes content, and only as escaped content.

**The mechanics.** The checker's method-resolution already special-cases the comparison operators. The predicate family gets the same treatment at the `String`-method dispatch: when the receiver (or a `String` argument) is `Tainted`, the predicate resolves against the payload, the `Bool` result is clean, and the taint source is *not* propagated. The static rule generalizes the existing `==`/`!=` property; the runtime is unchanged (taint is erased at run time; `strings.Contains`/`mapASCII` already operate on the underlying bytes). The C tier lowers `contains_fold` beside `contains` (the `bel_str_*` family), byte-identical.

**The deferred `sanitize`.** Recorded, not designed: a `sanitize` verb's general form is the dangerous unescape path — a verb that strips taint and returns *content* is the injection seam taint tracking exists to close. It is designed *only* if a reviewed-consumption case appears (a consumer that needs to render a tainted value *without* escaping, which `.html()`'s contract forbids by design). Until then the language has no unescape path, and the search filter compiles with `contains`/`contains_fold` alone.

---

## §4. R3 — `max_by`/`min_by` accept String values

**The gap.** The grouped-aggregate family (`count_by_for`/`sum_by_for`/`avg_by_for`/`min_by_for`/`max_by_for`, and the table-scoped `count_by`/…/`max_by`) holds the folded value field to `Int` (`checkAggSchema`, check/scope.go:1185 — a non-Int value field is `E_AGG_TYPE: value must be Int`). "Latest date per topic" — a `max_by` over a String date — is refused.

**The design — the Ordered domain for the *extreme* pair, Int-only for the *arithmetic* pair.**

- **`max_by`/`min_by` accept String values.** String already has a pinned byte-lexicographic `<` (the `Ordered` fragment, EG-3 — `impl Ordered for String`, check/check.go:1623, and the scalar `min`/`max` free functions already range over Int and String). ISO-8601 dates order chronologically as strings — so the indexer's brief verb ("latest date per topic") becomes *one call*: `db.max_by_for(p, .topic, .date) -> Map<String, String>`. The runtime's aggregate fold already skips absent rows and already compares via the shared key-compare path (`keyCompare`, the same path `List.min`/`List.max`/`List.sort` use over String).
- **`sum_by`/`avg_by` keep refusing Strings.** Summing (and averaging) strings is meaningless; `E_AGG_TYPE` stays for those two. The split is principled, not accidental: *extreme* selection is a comparison (the Ordered domain); *arithmetic* is a numeric operation (the Int domain, with Decimal the recorded follow-on when the numeric pair ships).
- **The family rule — "each verb states its domain."** No verb's accepted value field is inherited from the family's least common denominator; each of the five grouped aggregates names the domain it folds over: `count_by` (any value field — it counts rows), `min_by`/`max_by` (Ordered: Int or String), `sum_by`/`avg_by` (Int). The rule is stated in the aggregate's docs and enforced by `checkAggSchema`'s per-method split.

**The mechanics.** `checkAggSchema` splits the value-field check on the method name: `min_by`/`max_by` (and the scalar table-scoped `min`/`max`) accept `Int` *or* `String`; `sum_by`/`avg_by` keep `Int`-only. The return type of `min_by`/`max_by` over a String field is `Map<String, String>` (the group key → the String extreme); over an Int field it stays `Map<String, Int>`. The E_AGG_TYPE message, when it *does* fire (a `sum_by` over String, or a `min_by` over a non-Ordered field), names the verb's domain — not the family's.

---

## §5. R4 — the collections (`sort_by`, descending, `tail`/`slice`) + the fold design

### §5.1 The consumer set (built now)

**The gap.** The collection family is verb-complete for membership/concat/sort/merge, but lacks the *windowing* tier two consumers need (timeline/pagination): no descending sort, no keyed sort, no `List` tail/slice (ledger 444). `List.sort` exists, ascending, over the directly-Ordered element (`builtins.go` `{Recv: List, Name: "sort"}`).

**The design — four verbs, each stating its domain.**

- **`List<T>.sort_by(f: T -> K) -> List<T>`** where `K : Ordered` — the keyed sort. Sort `List<T>` by a projection function (a key selector), stable, ascending. This is the general form the timeline needs (sort records by a date field); `sort` stays the directly-Ordered form.
- **`List<T>.sort_desc() -> List<T>`** (for directly-`Ordered` elements) and **`List<T>.sort_by_desc(f: T -> K) -> List<T>`** — the descending pair. One spelling per direction; no boolean `direction` flag (a flag is the boolean-trap: `sort_by(f, true)` does not name what it does — "each verb states its domain").
- **`List<T>.tail(n: Int) -> List<T>`** — the last `n` elements (the "latest N" timeline). `n` clamps at the list length (an over-request is the whole list, not an error — the honest read of "give me the most recent N").
- **`List<T>.slice(start: Int, n: Int) -> Result<List<T>, LookupError>`** — the pagination window (`start`-indexed, `n` long). An out-of-range `start` is the `LookupError` Result (the `get`/`first` M16 precedent: data-dependent lookup is an expected failure, not a crash); `n` clamps at the remainder.

The mechanics ride the existing collection dispatch (`callCollection`, interp/collections.go) and the pinned stable-sort (`sort.SliceStable` + `keyCompare`); `sort_by`/`sort_by_desc` add the projection application per element before the comparison. The C tier's `bel_collection_call` grows the four cases beside `sort`; the differential suite pins byte-identity.

### §5.2 The fold design (DESIGNED, DEFERRED — the owner's "do the proper design for B")

> **I4 status (2026-12-26):** the windowing set above (§5.1) LANDED
> (`builtins: the windowing collection verbs land — sort_by/descending/tail/
> slice; the fold design recorded deferred`); this §5.2 is cross-referenced
> as the EXECUTED-DEFERRED design — the design section below stands as the
> executed design when a consumer names the fold, and `docs/GRAMMAR.md`'s
> windowing-family block cites it in the same breath.

**The tension named.** User recursion is capped at depth 256 with no shipped decreases measure — the honest bound that makes unbounded user recursion a refused shape, not a runtime loop. A *fold* is exactly the "controlled recursion" that the cap refuses: a single-pass, structural recursion whose termination is the *list shrinking*, not a checker-proven decreases measure. A built-in fold is the safe way to hand the consumer a recursion primitive without opening the dangerous general recursion path.

**The design — fold as a controlled recursion primitive.**

- **`List<T>.fold(init: A, f: A -> T -> A) -> A`** — left fold; `f` is the step (`acc` → `x` → new `acc`). Curried step signature (two single-argument applications) matches the language's function shape; no variadic magic. The projection-function ruling (OQ-3) is the same spelling rule I4 executed for `sort_by`: first-class fn references are deferred, so `f` is a declared fn spelled by name (`xs.fold(init, step)`), and — with no first-class functions — the curried step is spelled as the declared fn's own two-parameter shape (`fn step(acc: A, x: T) -> A`); the currying note above describes the CONCEPTUAL application (`acc` → `x`), the executable spelling is the two-parameter fn. `fold_right` (the descending mirror) is the same verb family with the walk reversed — ONE spelling per direction, the sort_desc rule.
- **Termination is structural, not measured.** The fold's recursion is the *list* recursion: it walks the receiver once, left-to-right, and the walk is the termination proof (the list is finite; each step consumes an element). It is *not* subject to the 256-depth recursion cap — the cap governs *user-written* recursion, which has no structural termination the checker can see. Fold's termination is visible by construction, which is precisely why it is safe to ship as a primitive where user recursion stays capped.
- **Its relationship to the 256-cap and fuel.** Fold is NOT capped by the recursion depth (it is a primitive loop, the comprehension/join tier), but it IS metered by fuel: one fuel tick per element (the comprehension's `tick` precedent, interp/collections.go — and the `sort_by` projection's per-element `invoke` tick I4 executed is the same contract live), so a fold over a large list is an economic question (the caller's loop-fuel), never a stack question. The 256-cap is untouched; the two mechanisms are orthogonal — depth governs *user* recursion, fuel governs *loop-shaped* evaluation (comprehension, join, fold).
- **Its relationship to the runloop.** Fold is a *pure value-producing* fold: it produces a value, it cannot perform effects, it has no authority, no state machine, no trace. The runloop is the *effectful* primitive — the authority-boundary, event-sourced, state-by-replay loop. They do not overlap: fold is "reduce a list to a value"; the runloop is "fold *time* into *state* under authority". Fold deliberately offers neither capability arguments nor effects, so it can never become a smuggled runloop.
- **The bounded-loop step question (the step nobody wrote): the init and the direction are the steps, and the design makes them UN-SKIPPABLE by signature, not by convention.** The bounded-loop philosophy says a loop's steps must be stated, never defaulted (`for` demands its collection; a runloop demands its trace pin). A fold has exactly two steps nobody wrote in user code — the accumulator's starting value and the walk's direction — and both are made structurally inescapable:
  1. **The init is a REQUIRED positional parameter of the one signature** (`fold(init, f)`). There is no zero-value default, no overload, no `fold(f)` convenience that would let the language *guess* the empty-list answer — an omitted init is an arity refusal (`E_TYPE` naming the signature), so the caller must NAME the empty answer. This is Q4's totality rule applied to the fold: an aggregate never fabricates a sentinel (`0` for "no maximum" was refused); here the empty list's answer is literally the init the caller stated. The init being required is also what makes the fold's type honest: `A` is bound at the call, so the accumulator's type cannot drift from the result type.
  2. **The direction is IN THE NAME, not in a parameter**: `fold` (left) vs `fold_right` — one spelling per direction, the exact rule `sort_desc`/`sort_by_desc` executed. A boolean `direction` flag (the trap `sort(f, true)` already refused) would make the direction skippable-by-default (`false` meaning left); a named pair makes refusing to choose impossible — every fold call states its walk order the way every sort call states its direction.
  3. **The step function itself is the checker's business, not the verb's**: `f` is a declared fn, so its contracts ride the ordinary machinery exactly as the `sort_by` projection does (the same recorded-in-`fs.Calls` inventory; the same honest limit — per-element obligations for a contract-carrying step are the OPEN question this design hands to the executing arc, resolved there, never silently assumed). The checker types the step against the fold's shapes (`A`, `T`, `A`) the same way it types the projection against `T`/`K`.
- **Why deferred, not built.** The two consumers' stated needs (timeline/pagination) are met by `sort_by`/`descending`/`tail`/`slice` (§5.1, LANDED as I4). Fold's first honest consumer is a *single-pass aggregation over a derived key* that no verb family covers — not yet on file from a live lane. The owner's ruling: "do the proper design for B" — the design above IS the executed design; it is built the increment a consumer names it. Nothing in this arc blocks it (the family rule and the fuel/tick contract are already the fold's host, and I4's `callSortBy` is its per-element-application reference implementation).

**The fold design's Sanity (design-only; no code lands in this arc).**

- **Every element of the design is executable without re-design**: the signature, the by-name step (the OQ-3 spelling rule I4 proved live), the structural-termination claim, the fuel contract (one tick per element, the `sort_by` projection precedent), the runloop orthogonality, and the two un-skippable steps are each stated in executable terms — a future arc writes the checker's projection-style typing (`checkFoldStep` against `A`/`T`/`A`), the runtime's decorate-free walk (`in.invoke(step, [acc, elem])` per element — the same tick contract), and the builtins-table entry, and needs no further owner ruling.
- **The one-idiom rule holds**: fold is ONE verb (plus its direction mirror); no `reduce`/`accumulate`/`inject` aliases; the init is not defaulted; the direction is not a flag. The deferred items are deferrals of *absence*, not competing idioms.
- **The agnosticism rule holds**: the design is stated from the general need (a controlled recursion primitive for single-pass aggregation), no consumer named in the design body.
- **The C-tier boundary**: a fold lands interpreter-first with its named skip cell in design-c-parity-audit's consumer-feedback amendment (the projection-application edge is the C gap; the walk itself is a loop), exactly as I4's five verbs did.

---

## §6. R5 (Part B) — the diagnostics standard + the full audit method

**The bar.** `E_HAS_GUARD` and `E_SECRET_LEAK` are the reference: they name the *repair*, not just the fault — a lane repairs without guessing (ledger 236/437; the hy4-flash perspective rates them teaching-quality). The audit audits *every* E-code (~80, errors/errors.go + the generated DIAGNOSTICS.md) against that bar.

**The standard — "names the repair" (documented as the rule for new codes).** A diagnostic is at the bar when a lane reading it, with no other context, can state the next action. The components: (1) the *fault* in the value's own terms (what is wrong, where); (2) the *repair* as a concrete action — a spelling, a verb, a command — never just "invalid"; (3) the *hint* list carrying the repair when the one-line message cannot. The counter-examples are the ones that stop short of (2):

| Counter-example | The failure | The repair (the audit's fix) | Receipt |
| --- | --- | --- | --- |
| prefix-`?` on a nullable type | generic `E_PARSE`, no hint toward the trailing spelling | the `?` hint names the trailing spelling (`Secret<String>?` is legal; `?Secret<String>` is not) | ledger 236b |
| `--world demo` default for secrets | `secrets.NAME` fails `E_UNMATCHED_WORD` (misleading) until `--world local` | the error names the real problem (the demo world has no secrets store) rather than the symbol | ledger 236c |
| `E_SECRET_MISSING` exit mismatch | docs say exit 4, the run door exits 1 | reconcile to ONE exit class (the run door's `return 1` — a secret/store refusal is the run's first output and the unlock refusals already exit 1), the docs and the exit-class registry made to agree | ledger 236d |
| child refusals → `BELAY_DB_SEAL_KEY` | points at a spawn-env detail, not the actionable surface | point at `belay secrets init` (the human repair); the env name stays a technical note, not the lead | ledger 236f |

**The audit method.** For each E-code in the registry: read the builder, the message text, the hints, and the exit class; score against the bar; every shortfall is either (a) fixed in the same increment (message/hint/exit-class edit + the diagnostic's fixture re-pin), or (b) recorded with the reason it cannot name a repair (a genuinely opaque failure — e.g. a compiler-bug marker that *should* be opaque). The audit's output is a table in this document's increment close + the regen'd DIAGNOSTICS.md. **The exit-class reconciliation is part of the audit**, not a separate task: every code's stated exit class is verified against the door that emits it (`cmd/belay/run.go`'s returns, `main.go`'s class map), and a mismatch is a finding.

**The standard lives in the diagnostics block.** `docs/agent/blocks/checker.md` (or a new `diagnostics` block, the increment decides) carries the "names the repair" rule as the *rule for new codes*: a new E-code that does not name its repair does not land — the review is the same bar the audit applies retroactively.

---

## §7. R6 (Part B) — the gate standard + the audit method, and the dual-compare pattern

### §7.1 The gate standard — populated-row coverage

**The bar.** An empty-set smoke does not run the per-row branch (ledger 239 — `GET /status` shipped check-green with a `when`-without-`else` that trips `E_RUNTIME` "when fell through" on *any populated table*; caught only after a populated-row regression gate was added). The generalized rule: **every route/loop/fold that branches per-row has a populated-row case in its corpus fixture — the empty set is the control, not the coverage.**

**The audit method.** Walk the corpus (`testdata/redteam/`), family by family (the `g01_*`, `g03_*`, `g05_*`, `kimi_*`, `w2_*`, `w3_*`, `w40_*`, `secret_*`, `bulk_*`, `nullable_*`, `upsert_*`, `key_*`, `kind_*`, `db_*`, `pg_*` families), and for every fixture whose body has a per-row branch (`when … has(…)`, an aggregate fold, a `rows_for`/comprehension over a possibly-populated set), check that it either seeds a populated row *or* is a declared empty-set control. A per-row branch with no populated case is a gap; the increment adds the populated seed + the `.belay.expect` re-pin. The audit's output is the gap table in the increment close.

### §7.2 The dual-compare pattern (documented as a house pattern)

**The pattern (the indexer proved it — ledger 440, ratified 2026-12-26).** Every derived-store rebuild is wrapped in two compares: a **pre-ingest drift check** (before the write, against the source-of-truth — this is where divergence is *detected*), and a **post-ingest convergence proof** (after the write — 0 changed / 0 extra / 0 missing). The reasoning is load-bearing: a correct upsert-REPLACE makes a post-ingest compare *always clean*, so drift must be detected *before* ingest — the pre-drift check is the mutation-catch's home, the post-convergence proof is the rebuild's *receipt*, never its detection.

**Where it lives.** Documented in the docs (a `docs/` pattern note + a pointer from the db block's V-2 paragraph, which already names the rebuild-compare contract) as a *house pattern*: the pre-drift + post-convergence pair around every derived-store rebuild, with the semantic-equality definition (V-2: the natural-key → fields mapping, order-insensitive; never bytes, never identity columns) as the compare's contract. The pattern is a naming, not a code change — the indexer is the reference implementation; Belay names it so the next consumer reaches for it rather than rediscovering it.

---

## §8. The increment chain sketch

Six increments, the dependency spine is linear (each rides the last's landed surface). The pause point is after I4 — the four language-surface increments land, then the two Part-B audit increments follow.

```
I1  R12 bulk keyed mutation          (unblocks the indexer's ingest)
I2  the taint predicates             (contains/contains_fold accept taint; .html() stays the render seam)
I3  max/min String                   (min_by/max_by over the Ordered domain; sum/avg stay Int)
I4  the collections + the fold design (sort_by/descending/tail/slice land; fold designed-not-built)
I5  the diagnostics audit            (every E-code names the repair; the exit-class reconciliation)
I6  the gate audit + the pattern docs (populated-row coverage per family; the dual-compare pattern)
```

The indexer unblocks after **I1** (its ingest rides the bulk keyed surface); its brief verb is one call after **I3**; its search filter compiles without `.html()` after **I2**. I4's windowing serves its timeline/pagination.

---

## §9. Open questions — RESOLVED (the owner's four flag rulings, 2026-12-26)

All four flags are resolved by the owner at I1's opening; the rulings are binding on the increments named.

- **OQ-1 — the taint-predicate breadth → the FULL predicate family.** The ruling: the breadth is the *full predicate family* — `contains`, `contains_fold`, `starts_with`, `ends_with` all accept `Tainted` receivers/arguments (one property — "comparisons on tainted data produce untainted booleans" — covers them all; there is no contains-only first slice). The design is written family-wide already (§3); I2's work list is amended by this record: the checker's `String`-method dispatch admits taint for all four predicates, and the I2 pins cover the family, not two of it.
- **OQ-2 — `delete_for_key`'s bulk result shape → `Result<Unit, DbError>`.** The ruling: all-or-nothing, no count — the bulk delete either removes every key in the call or rolls the whole call back, and a count would be a lie under all-or-nothing (§2's reasoning stands, now owner-confirmed). The single form's shape is unchanged; the bulk form adds no count surface.
- **OQ-3 — the `sort_by` projection type → the function projection.** The ruling: `sort_by(f: T -> K)` — a function projection, the general form (it sorts *any* `List<T>`, not just rows); the atom-selector form is a later sugar if a consumer names it. I4 builds the function spelling.
- **OQ-4 — where the "names the repair" standard lives → the checker block.** The ruling: the standard is a paragraph in `docs/agent/blocks/checker.md` (the E-code machinery already lives there — the checker block is the diagnostics' home); no new `diagnostics` block is minted. §6's "the increment decides" is decided: the checker block carries it (I5).

---

## §10. Sanity

- **Every ruling has a section.** R1→§2, R2→§3, R3→§4, R4→§5, R5→§6, R6→§7. The fold design (§5.2) is the one designed-but-deferred item; the `sanitize` verb (§3) is the other deferred, with its reason recorded.
- **The one-idiom rule holds throughout.** Bulk keyed mutation extends the *collection form* (no second verb); the taint predicates make the *first instinct* work (no sanitize verb added); the aggregates name *per-verb* domains (no family least-common-denominator); the collections add one spelling per direction (no boolean flag). The deferred items are deferrals of *absence*, not competing idioms.
- **Every citation is HEAD-verified** at `33a9bee`: `insert_for`'s `Row | List<Row>` (BUILTINS.md:181), `upsert_for`/`delete_for_key` single forms (BUILTINS.md:195/180), `contains` byte-exact (BUILTINS.md:88, interp/strmethods.go:70), `.html()` the five-char escape (BUILTINS.md:90), the Ordered String fragment (check/check.go:1623, `EG-3`), the `E_AGG_TYPE` Int-only value field (check/scope.go:1185), the chunked per-call-ID transaction (`mintBatch`/`chunkBulkRows`, interp/dbcore.go:1067/1118), the `--param` argv binding (cmd/belay/run.go), the `E_SECRET_MISSING` docs-exit-4/run-exit-1 mismatch (DIAGNOSTICS.md:95 vs cmd/belay/run.go `return 1` at unlock/`resolveDBDSN`/`resolveDBKey`), the comparison-is-not-a-sink taint property (check/check.go:1642).
- **The agnosticism rule holds.** Each design is stated from the *general* need (bulk keyed mutation for any idempotent ingest, taint-clean predicates for any filter, Ordered-domain extremes for any temporal maximum, windowing for any timeline/pagination), the indexer named only as witness.
- **The C-tier boundary.** The interpreter is the reference and the first to land (every increment below is interpreter-first). The C-parity audit's matrix (`.redteam/design-c-parity-audit.md`, amendment `3e1c56e` — the record-surface rows the interpreter gained) *grows* by this arc's surfaces: the compiled `bel_collection_call`/`bel_str_*` family does not yet carry `contains_fold`, the keyed bulk op, or the String `min`/`max` — each is a named C-parity cell that *skips with an honest name* until the C-parity arc reaches it, exactly as the record-surface arc's surfaces did. No C work lands in this arc; the boundary is documented, not silently widened.

---

## §11. THE BUILD PLAN

Six increments, the storage-arc §7 standard: file-level work lists, per-increment gates, commit messages, risk registers with named catching tests, the dependency spine + pause points, and sizing pin-surface-led (the 3–6× lesson: the *pins* are the budget — every record-surface increment ran 3–6× its LOC-based step estimate).

### The sizing rule (pin-surface-led)

Estimate each increment by its *pin surface* (the fixtures + sidecars + generated-doc regen it must touch), not its LOC. A verb that is ~40 lines of interpreter + checker may carry 8–12 corpus fixtures, a C-tier twin, a differential cell, and a BUILTINS/GRAMMAR/DIAGNOSTICS regen — that surface, not the code, is the work. Budget each increment at its pin-surface count × the 3–6× factor, and STOP after each (the resumable-chain rule).

---

### I1 — R12 bulk keyed mutation

**Files.**
- `builtins/builtins.go` — `upsert_for` signature → `Row | List<Row>`; `delete_for_key` → `K | List<K>`.
- `internal/dbproto/` — `OpDeleteForKey` gains `Keys []Value` (or a `Rows`-parallel `Keys` collection); `OpUpsertFor` gains the collection framing; the wire codec carries it.
- `interp/dbcore.go` — `UpsertFor`/`DeleteForKey` ride `mintBatch`/`chunkBulkRows`-style framing (per-call-ID, all-or-nothing, rollback naming the batch-relative record/key); the sandbox twins (`BulkUpsertFor`/`BulkDeleteForKey`) in `interp/scratchdb.go`.
- `interp/rowstore.go` — the seam's bulk keyed methods.
- `cmd/belay-db/` and `cmd/belay-db-pg/` — the children's per-call cross-frame transaction for the keyed ops (the existing insert-bulk tx generalized); the rollback naming the record.
- `interp/db_multischema_test.go` + a new `interp/db_bulk_keyed_test.go` — the bulk upsert/delete round-trip, the all-or-nothing pin (a mid-batch failing record rolls the whole call, the rollback names it).
- `testdata/redteam/` — new fixtures `bulk_upsert_*`, `bulk_delete_key_*` with `.belay.expect` sidecars.
- `docs/BUILTINS.md`, `docs/GRAMMAR.md` (the signature + the E2BIG disposition note), `docs/agent/blocks/db.md` (the bulk keyed surface), the corpus-count pin's four surfaces (README, gates block, skill.go, AGENT-INDEX) when the count moves.

**Gates.** `go build ./...`; `go test -count=1 -timeout 30m ./...` (full suite — the db + parity surface); `go vet ./...`; `go run ./cmd/belay test` (corpus, the new fixtures counted); `go run ./sitegen`.

**Commit.** `db: the keyed verbs take collections — upsert_for/delete_for_key ride the chunked per-call transaction, the E2BIG ingress subsumed`.

**Risk register (named catching tests).**
- *A bulk upsert half-applies under a mid-batch failure* → `interp/db_bulk_keyed_test.go`'s all-or-nothing pin (a crafted failing record rolls the whole call and names it).
- *The bulk delete silently drops an out-of-scope key* → the scoped-key pin (a foreign-owned key answers exactly like a missing one; a denied delete never removes a row beside).
- *The children's transaction diverges across dialects* → the parity cell (the same op sequence against both children, byte-identical).

**Unblocks:** the indexer's ingest rides `upsert_for(p, [r…])`.

---

### I2 — the taint predicates

**Files.**
- `builtins/builtins.go` — `String.contains_fold` (new predicate verb, `Bool`).
- `check/check.go` — the `String`-method dispatch accepts `Tainted` receivers/arguments for the predicate family (`contains`, `contains_fold`, and by OQ-1 `starts_with`/`ends_with`); the `Bool` result is clean.
- `interp/strmethods.go` — `contains_fold` (ASCII case-fold via `mapASCII` on both sides, one comparison, no allocation); the existing `contains` unchanged at runtime (taint is erased).
- `backend/runtime/runtime.c` + `backend/emit.go` — `bel_str_contains_fold` beside `bel_str_contains`; the C-tier taint note (taint is static, both lower to the same tag).
- `check/taint_test.go` (or the existing taint unit) — the tainted-receiver/argument acceptance, the clean-`Bool` result, the `.html()`-still-the-only-content-seam pin.
- `testdata/redteam/` — `tainted_contains_*` fixtures (the search-filter shape compiles without `.html()`).
- `docs/BUILTINS.md`, `docs/GRAMMAR.md` (the taint-predicate property + the deferred `sanitize` note).

**Gates.** Full suite (the checker surface — `check/` + `interp/` + the backend differential for `contains_fold`).

**Commit.** `check: the taint predicates take tainted receivers — contains/contains_fold return untainted booleans, .html() stays the render seam`.

**Risk register.**
- *Taint leaks through a predicate into content* → the clean-`Bool`-result pin (the result type is `Bool`, no content, so no leak path exists — pinned, not asserted).
- *`contains_fold` diverges from `lower`-then-`contains` on ASCII edge cases* → the differential cell over a non-ASCII/edge corpus (byte-identical to the two-step form where the two-step is checkable).

**Unblocks:** the search filter compiles without `.html()`.

---

### I3 — `max_by`/`min_by` over String

**Files.**
- `check/scope.go` — `checkAggSchema` splits on the method: `min_by`/`max_by` (and scalar `min`/`max`) accept `Int` *or* `String`; `sum_by`/`avg_by` stay `Int` (`E_AGG_TYPE` keeps firing, with the verb's domain named).
- `interp/` — the aggregate fold's min/max compare over String (the existing `keyCompare` path — `List.min`/`List.max` already prove it).
- `check/scope_test.go` — the String-value acceptance, the `sum_by`-over-String refusal (E_AGG_TYPE preserved), the return-type `Map<String, String>`.
- `testdata/redteam/` — `max_by_string_*` fixtures (the brief-verb shape: `max_by_for(p, .topic, .date)` one call).
- `docs/BUILTINS.md`, `docs/GRAMMAR.md` (the "each verb states its domain" family rule + the ISO-date-orders-as-strings note).

**Gates.** Full suite (check + interp aggregate surface).

**Commit.** `check: min_by/max_by fold the Ordered domain — String extremes, Int-only arithmetic, each verb states its domain`.

**Risk register.**
- *String `sum_by` sneaks in* → the `check/scope_test.go` refusal pin (`E_AGG_TYPE` over String, verbatim).
- *A String min/max returns a non-canonical extreme on ties* → the tie-order pin (the shared `keyCompare` stability, byte-identical to `List.min`/`List.max`).

**Unblocks:** the indexer's brief verb is one call.

---

### I4 — the collections + the fold design

**Files.**
- `builtins/builtins.go` — `sort_by`, `sort_desc`, `sort_by_desc`, `tail`, `slice` (the five verbs; `fold` is *designed not added*).
- `interp/collections.go` — the five cases in `callCollection` (stable-sort + `keyCompare`; `tail` clamp; `slice` window with the `LookupError` Result).
- `backend/runtime/runtime.c` + `backend/emit.go` — the C twins for the five verbs; the differential cells.
- `check/` — the method table + the `Ordered`-projection check (`sort_by(f)` where `f: T -> K`, `K : Ordered`).
- `interp/collections_test.go` + `check/` unit tests.
- `testdata/redteam/` — `collection_sort_*`/`tail_slice_*` fixtures.
- `.redteam/design-consumer-feedback.md` — §5.2 (the fold design) is *already* this document's §5.2; the increment cross-references it as the executed-deferred design.
- `docs/BUILTINS.md`, `docs/GRAMMAR.md`.

**Gates.** Full suite (check + interp + the backend differential).

**Commit.** `builtins: the windowing collection verbs land — sort_by/descending/tail/slice; the fold design recorded deferred`.

**Risk register.**
- *`tail`/`slice` crash on out-of-range* → the clamp + `LookupError` pins (an over-`tail` is the whole list; an out-of-range `slice` start is `Result.err`).
- *`sort_by` over a non-`Ordered` key type-checks* → the `K : Ordered` check pin (`E_TYPE` naming the domain).

---

### I5 — the diagnostics audit

**Files.**
- `errors/errors.go` — the counter-example fixes (the prefix-`?` hint, the `--world`-demo message, the `E_SECRET_MISSING` exit-class reconciliation, the child-refusal pointer → `belay secrets init`).
- `cmd/belay/run.go` / `cmd/belay/main.go` / `cmd/belay/diagnostics.go` — the exit-class reconciliation (the docs registry vs the run door's actual returns).
- `cmd/belay/db_key.go` / `cmd/belay/db_dsn.go` — the seal-key/Dsn refusal wording.
- `docs/DIAGNOSTICS.md` (regen via `go run ./cmd/belay diagnostics --markdown`), `docs/REFERENCES.md` (regen after — diagnostics-then-refs).
- `docs/agent/blocks/checker.md` (or a new `diagnostics` block) — the "names the repair" standard as the rule for new codes.
- The audit table (every E-code scored) in this document's increment close.

**Gates.** Full suite + the regen parity tests (`TestDiagnosticsGenerated`, `TestReferencesGenerated`).

**Commit.** `errors: the diagnostics audit — every E-code names the repair; the exit-class mismatch reconciled`.

**Risk register.**
- *An exit-class edit breaks the regen parity* → `TestDiagnosticsGenerated` (the regen'd DIAGNOSTICS.md must match the registry).
- *A message edit breaks a pinned fixture's expected text* → the corpus re-pin (the `.expect` sidecars that assert a diagnostic's text, e.g. the `db_secret_lint_advisory` `claims` array).

---

### I6 — the gate audit + the pattern docs

**Files.**
- `testdata/redteam/` — the populated-row seeds added where a per-row branch had no populated case (the gap table's fixes), each `.belay.expect` re-pinned.
- `cmd/belay/` — any populated-row regression gate that codifies the *audit* (the "every family has a populated case" invariant, in the `corpus_count_pin_test.go` pattern if mechanical).
- `docs/` — the dual-compare pattern note (pre-drift + post-convergence, the V-2 semantic-equality contract) + the db-block pointer.
- The audit's gap table in this document's increment close.

**Gates.** Full suite; `go run ./cmd/belay test` (the corpus with the new populated cases); `go run ./sitegen`.

**Commit.** `redteam: the gate audit — populated-row coverage per family — and the dual-compare pattern documented`.

**Risk register.**
- *A populated seed changes a fixture's verdict* → the `.expect` re-pin + the verdict-diff gate (a verdict change fails loudly — the populated case is a deliberate, re-pinned change, never silent).

---

### Definition of done (this arc)

1. **The indexer's ingest rides the bulk keyed surface** (`upsert_for(p, [r…])`, one call, all-or-nothing) — I1.
2. **The search filter compiles without `.html()`** (the tainted `contains`/`contains_fold` predicate) — I2.
3. **The brief verb is one call** (`max_by_for(p, .topic, .date)` over String) — I3.
4. **Every E-code names the repair** (the audit's table is empty of unfixed shortfalls; the standard is the rule for new codes) — I5.
5. **Every corpus family has populated coverage** (the gate audit's gap table is empty) — I6.
6. **The dual-compare pattern is documented** as a house pattern — I6.

**The C-tier boundary (cross-referenced).** Every increment is interpreter-first; the compiled tier's matrix (`.redteam/design-c-parity-audit.md`, amendment `3e1c56e`) gains named skip-cells for this arc's surfaces (`contains_fold`, the keyed bulk op, the String `min`/`max`) — honest names, closed when the C-parity arc reaches them, never silent drift.

---

## §12. I5 close — the diagnostics audit ("every E-code names the repair")

**Executed 2026-12-26** against `main` @ the consumer-feedback line (post-I4, the I5 code fixes + tests + fixtures + doc regen landed in the same increment). Method per §6: every E-code in the registry (79; 148 constructors — the extraction `/tmp/opencode/diag-msgs.txt` regenerates from `docs/DIAGNOSTICS.md` via the `### `E_CODE`` / `#### `Ctor`` / `Message:` rows) read against the bar (§6's standard: fault-in-its-own-terms + the repair as a concrete action + the hints carrying it), with the builder, the hints, and the exit class verified in `errors/errors.go` and the call sites — **not** the generated doc alone (§12.2's fidelity note).

### §12.1 The verdict table (79 codes)

**PASS — 72 codes** (at the bar; the exemplar set the checker block's standard section cites):

| Code | Basis (the repair the message+hints name) |
| --- | --- |
| `E_AGG_FIELD` | names verb + field + the declared `rows` schema; the next action is direct (declare the field or fix the name) |
| `E_AGG_TYPE` | names verb + field + got; the hint names select-or-change, and I3 made the first hint name the verb's own domain ("each verb states its domain") |
| `E_BUILD` | call sites name the door's honest limit + the run/serve/omit repairs verbatim (build.go's secrets/runloop/`--events` arms) |
| `E_CLAIM` | names the required claim (`{typ}.{field}` requires `{claim}`) — the repair is satisfying it |
| `E_COLLISION` | names kind + name; the hints name the rename / `use pack <alias>` spellings |
| `E_COUNTEREXAMPLE` | names the violated claim + its law — the proof-work surface, advisory by design |
| `E_DEADLOCK` | hints name the spawn-the-peer / buffered-channel repair |
| `E_DEPLOYMENT` | names the tier + the declared tiers (`local, ci, shared`) + the missing-key repair |
| `E_DISPATCH` | names the partition + the condition/arm rule the body must state |
| `E_DRAIN_EXCEEDED` | names the bound + the drained count |
| `E_ENGINE_UNDECLARED` | names the exact missing `engine:` clause |
| `E_FOREIGN` | hints name the exact `.belay-audit` grant spellings (`trusted {name} hash <sha256>`) |
| `E_FS_CONFINE` | hints name the declared roots + the path-resolution rules |
| `E_FUEL` | names the budget; `LoopFuelReserve` names the tick arithmetic |
| `E_GET_SAFETY` | names route + capability + type; hints name the read-only interface spelling and the non-GET repair (§12.2's fidelity note) |
| `E_HAS_GUARD` | the bar-setter: names receiver, field, and the exact `when row.has(.field)` spelling |
| `E_HEADER_INJECTION` | names the field + the offending byte; states the CR/LF constraint |
| `E_HOLE` | by-design incomplete; "fill the hole" IS the repair (`RuntimeHole` names it) |
| `E_IDENTITY_FORGE` | hints name the return-evidence repair verbatim (the seam rule spelled out) |
| `E_INTERFACE` | hints name the `interface X { fn ... }` declare spelling + did-you-mean |
| `E_ITER_NOT_COLLECTION` | names the fault; the repair is the direct inverse (iterate a collection) |
| `E_KEY` | call sites name the declared tiers / the loader repair |
| `E_LOOP_ESCAPE` | states the loop-shape rule the keyword breaks |
| `E_LOOP_UNBOUNDED` | the hint carries the exact `at_most(100)` spelling |
| `E_NAMED_ARG` | names the parameter the named argument must match |
| `E_NO_CAP` | names required vs provided capability |
| `E_NO_IDENTITY` | names the `public`/`public_write` spellings; the aggregate arm cites R3 + the Principal requirement |
| `E_NO_MAIN` | names `--route` and the `fn main` shape |
| `E_PACK_DUPLICATE` | names the two content hashes; the repair is deduping the closure |
| `E_PACK_HASH_MISMATCH` | names the pack ref; the repair is re-fetch/verify |
| `E_PACK_LAW_SCOPE` | names the law + callee + the declare-in-consumer-or-pack repair |
| `E_PACK_MANIFEST` | the specialized arms name the manifest defect + its repair |
| `E_PACK_MODULE_USE` | names the pack-alias citation form |
| `E_PACK_NOTATION` | names the malformed `use` spelling |
| `E_PACK_TRUSTFILE` | names the file; the repair is removing it from the pack tree |
| `E_PACK_UNPINNED` | names the required-by parent |
| `E_PACK_UNSIGNED` | names the signing requirement |
| `E_PIN_ARM_UNCOVERED` | hint names "add events for the uncovered arms, then run `belay pin --update`" |
| `E_PIN_ENSURES` | names the law + the final replayed state |
| `E_PIN_MALFORMED` | hint names "add `pin \"<file>\"` to the runloop header" |
| `E_POLICY` | hint names the exact line to add to `.belay-policy` |
| `E_PRIVATE` | hints name the expose / qualify-with-module repairs |
| `E_REGION_CONTAINER` | names the region shape the declaration breaks |
| `E_REGION_DEAD` | names the dead-region rule |
| `E_REGION_ESCAPE` | names the escape |
| `E_REGION_FORGE` | names the forge |
| `E_REGION_QUOTA` | names floor/ceiling/max-alloc + the request-less/1 KiB/split repairs verbatim |
| `E_REPLAY_DIVERGENCE` | names the event index + variant; the repair is fix-then-`belay pin --update` |
| `E_RESULT` | names the signature defect on the named fn/route |
| `E_ROW_KEY` | names the key field + the problem |
| `E_ROW_RESERVED` | states the whole reserved tenancy set |
| `E_RUNLOOP_CAPABILITY_UNDECLARED` | hint names the exact `with <name>: <capability>` grant spelling |
| `E_RUNLOOP_DUP` | hints name the add-matching-arm spelling + the declared variants |
| `E_RUNLOOP_HANDLER` | names the handler defect |
| `E_RUNLOOP_INVARIANT` | names loop + arm + event |
| `E_RUNLOOP_RUNTIME` | names IT5-2 + the `belay check` interim |
| `E_RUNLOOP_STATE_AUTHORITY` | names the path; the repair is storing state, not authority |
| `E_RUNLOOP_STATE_TYPE` | names the state defect |
| `E_RUNLOOP_UNMATCHED` | hints name the add-arm spelling + the declared variants |
| `E_RUNLOOP_UNPINNED` | hint names the pin record |
| `E_RUNLOOP_WILDCARD` | names the wildcard rule |
| `E_RUNTIME` | `BoundExceeded` names the bound; the `{msg}` arms name the runtime fault in the value's terms; the class note separates door refusal from fault |
| `E_SCOPE` | names the scope fault + its repair |
| `E_SECRET_LEAK` | the bar-setter: names the sink position + the declared-conversion repair |
| `E_SECRET_UNDECLARED` | did-you-mean over the world's declared names |
| `E_SESSION` | names the session-state fault + the state the site requires |
| `E_TAINT` | names got/want + the `trusted foreign … -> Validated` repair; the body/route arms name the taint-the-field repair |
| `E_TYPE` | `TypeMismatch` names got/want; `NullableMarker` names the marker; `HasGuardValue` names the citation form; `CannotInferTypeArg` names the argument |
| `E_UNKNOWN` | honest-decision surface, recorded exemption (§12.3): the verdict IS the content; the vacuity notes carry the workflow |
| `E_UNKNOWN_TYPE` | hint names the `type X { ... }` / `enum X { ... }` declare spelling |
| `E_VERDICT_DRIFT` | names both hashes + the re-review-and-re-record repair (human-owned by design) |
| `E_WORLD_DECLARED_IN_PACK` | names the pack; the repair is moving the world to the consumer files |

**WEAK, fixed in this increment — 5 codes** (the friction list's counter-examples a/b + the §9.5 runloop/widen shortfalls):

| Code | The pre-fix WEAK | The fix (pinned) |
| --- | --- | --- |
| `E_PARSE` | (a) the prefix-`?` nullable was a generic "expected a type" — fault without repair | the dedicated hint names the exact trailing spelling (`syntax/parse.go`; `TestParsePrefixQuestionNullableHint`; fixture `nullable_prefix_q`) |
| `E_UNMATCHED_WORD` | (b) a `secrets.NAME` citation under the base `demo` world wore the misleading unknown-symbol face | the dedicated `SecretsUnresolved` surface names the WORLD as the problem + the world-table repair (`errors/errors.go`, `check/project.go`, `check/check.go`; `TestSecretsUnresolvedWorldNamesTheWorld` + `TestSecretsUnresolvedPointsAtASecretingWorld`; fixture `secret_world_demo_refusal`) |
| `E_RUNLOOP_INBOX` | the "not a declared enum" and the capacity message taught nothing | hints carry the `enum X { ... }` declare spelling and the `capacity 1024` row spelling (GRAMMAR §IT-5) |
| `E_RUNLOOP_DRAIN` | the drain message taught nothing | hint carries the exact `drain at_most(16)` row spelling |
| `E_WORLD` | the widen refusal stated the rule without the repair | hint carries both repairs (declare the widened authority on the capability, or drop it from the world's entry) |

**FAIL, fixed in this increment — 1 code**:

| Code | The pre-fix FAIL | The fix |
| --- | --- | --- |
| `E_SECRET_MISSING` | (c) the exit-class mismatch: the docs registry said 4, the run door exited 1 — the code named the wrong *consequence*, teaching a wrong reflex | reconciled to ONE class — 1 — everywhere it surfaces: the unlock/DSN/db.key pre-flight refusals and the interp-side secret door (`cmd/belay/run.go` `runtimeExitCode`, the registry note in `cmd/belay/diagnostics.go`, `TestRunUnlockPartialStoreNamesMissing` + `TestRunUnlockNoStoreFailsClosed` re-pinned to 1); the message's hint names the human repair (`belay secrets set` / `belay secrets init`) |

**WEAK, recorded not fixed — 1 code** (§6's category (b), the reason stated):

| Code | The reason it cannot name a repair |
| --- | --- |
| `E_CANON` | the grant-claim canonicalization arms ("grant claim has no capability", "no expires_at") fire on a payload the audited authcore mints itself — a malformed one is a fail-closed internal-invariant refusal, not a user-repairable surface; there is no user-facing spelling to name (the repair is regenerating the grant through the audited core) |

**Counter-example (d)** — the child refusals pointing at `BELAY_DB_SEAL_KEY` — is not a distinct registry code: it is the message text of the db fault path (`internal/dbproto` `ErrorSecretFieldNoKey`, `internal/dbseal` `ErrFieldNoKey`). Fixed in this increment: the lead now names the human repair (`belay secrets init` to provision the db key) with the env name demoted to a technical note.

**Counts: 72 PASS · 6 WEAK (5 fixed, 1 recorded) · 1 FAIL (fixed) — post-fix the registry is 78-at-the-bar + 1 recorded exemption.**

### §12.2 The generator-fidelity note

`GetSafety` is PASS **in code** — its builder carries the read-only-interface repair spelling and the non-GET repair as static hints — but the generated `docs/DIAGNOSTICS.md` row under-reports it: the generator renders each constructor's static message + baked-in hints, and a call-site-supplied conditional hint renders only as the `(caller-supplied hints)` placeholder. The audit therefore read `errors/errors.go` and the call sites, not the doc alone; the checker block's standard section states the same caveat for future audits.

### §12.3 The standard's landing

The "names the repair" rule is documented as the **rule for new codes** in `docs/agent/blocks/checker.md` (OQ-4's ruling: the checker block carries it — the E-code machinery already lives there). The section states the three components (fault-in-its-own-terms / the repair as a concrete action / the hints carrying it), cites the bar-setters (`E_HAS_GUARD`, `E_SECRET_LEAK`), works the four counter-examples as the negative exemplars, records the two accepted exemption shapes (honest-decision verdicts; machine-minted fail-closed canonicalization), and states the generator-fidelity caveat. The audit's PASS list above is the exemplar set. The generated surfaces regen'd in the same increment: `docs/DIAGNOSTICS.md` (diagnostics → REFERENCES → REPO-MAP), the corpus count pin (191→193), and the sitegen cards.

---

## §13. I6 close — the gate audit + the dual-compare pattern

**Executed 2026-12-27** against `main` @ `4372d50` (post-I5). The arc's closing increment: §7.1's audit run family by family, §7.2's pattern named in the docs.

### §13.1 The gate audit (populated-row coverage per family)

Method per §7.1: every fixture body with a per-row branch — a `when … has(…)` guard, an aggregate fold, a comprehension/loop over a possibly-populated set, a keyed read/REPLACE/delete against store data — checked against its family's fixtures and sidecars (the run-door stdout pins are the evidence: a widened count, a live-row read-back, both guard branches answered). The verdict table lives in `testdata/redteam/README.md`'s audit section (the README is the corpus's own home; the table annotates the families table in place).

**The verdict: the gap table is EMPTY.** Every family that carries a per-row branch already has populated coverage — the record-surface family's guard faces answer both branches over one-absent-plus-one-present rows (`nullable_absent`, `secret_nullable_no_echo_has_guard`), the aggregate faces fold populated sets (`nullable_aggregate_skip`: 1 present beside 4 absent; `it3_aggregate_bad_field`/`it3_cross_scope_aggregate` over the demo permutation; the I3 String-extreme fixtures over app-seeded posts), the keyed faces REPLACE/delete live keys (`upsert_replace`, `upsert_scoped`'s denial-plus-control, `delete_for_key`), the bulk faces apply whole lists (`bulk_insert_many` widening 4 → 7), the owner filter runs its per-row predicate over populated data (`kind_clause_ok`: 10 seeded + 1 inserted answers 1), and the range windows count a spread (`r2_rows_since`). No new fixtures were needed; the corpus count stands at **193/193** (all four count surfaces + `construct_test.go`'s 196 sources verified unchanged).

**The empty-only fixtures, documented as legitimately empty-only** (their semantics ARE the empty case): `it3_aggregate_empty_set` (the declared empty-set control — sum 0, count 0, avg `LookupError.empty`), `kimi_missing_db_row` (the missing-row `Result.err` shape), and the refusal doors that never serve rows (`it3_declare_first`, `st1_row_reserved`, `st2_engine_undeclared`, `pg_dsn_missing_refusal`). The audit's honest rule held: none of these carries an untested per-row branch — the branch either does not exist in the body or the empty case is the thing being pinned.

### §13.2 The dual-compare pattern's landing

The pattern (§7.2, the indexer's strongest result — ledger 440, the recall build's `ab0ced8` + `98ec524`) is documented as a house pattern:

- **`docs/DUAL-COMPARE.md`** — the pattern note: the two compares and their order (pre-ingest drift check → the bulk keyed ingest → the post-ingest convergence proof), the order's load-bearing reason (a correct REPLACE-all-fields upsert is idempotent, so the post-ingest compare always comes back clean — drift must be detected before ingest; the post-compare is the receipt, never the detection), and the compare's contract (the V-2 semantic-equality definition: the natural-key → fields mapping, order-insensitive — never the bytes under sealing, never the identity columns).
- **The db block** — the V-2 bullet names the pattern and points at the note, and the House-patterns section carries it as a named house pattern beside the landed ones.

The pattern is a naming, not a code change — the indexer remains the reference implementation, and the next consumer reaches for the name instead of rediscovering the shape.

---

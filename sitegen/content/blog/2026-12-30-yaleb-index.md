<!-- provenance: the companion post — Yaleb's own story, owner-approved 2026-12-30. Source: the vault draft projects/belay/drafts/indexer-blog-post-2026-12-28.draft.md (DRAFT v2, 2026-12-29), with the owner markup of 2026-12-29/30 incorporated: the family claim corrected (the public Yaleb is standalone — the vault-reading machinery vendored in; invocation `yaleb`), the zero-laws passage expanded to real depth (what a law/contract is, why none were needed, what would need them), the 96-client concurrency receipt removed (belay-lang's receipt, not Yaleb's), and "Honest status" renamed "Where it stands". Adaptations for the public copy, per the blog's registry convention: the draft's title block (title + subtitle) moved into the blogMeta entry in sitegen/pages.go — the registry title is the owner-approved rename "Yaleb: an agent-built index over a living vault" (the draft's "The first real program" title collided with the main article's slug and title), and the subtitle became the registry Summary; the status header dropped (draft housekeeping, not public copy); the horizontal rules framing the draft's title block dropped (the launch post does not use them); the draft's bold section leads promoted to "##" headings to match the launch post; the receipts line's bracketed pseudo-link rendered as a real markdown link to https://github.com/belay-lang/yaleb (the canonical org repo; the prerequisites wording preserved); the Feedback section dropped — that is the vault's append-only record, not public copy (its points are already in the body: the fuel story is the starvation incident, the secrets-store limit stands in "Where it stands", and the receipts line no longer lists the Obsidian CLI per the corrected family claim). "What building it taught the language" carries the draft's six incident paragraphs verbatim (round-trip death, starvation, store-location tangle, anchor churn, quadratic purge, diagnostics bar). Everything else is verbatim from the draft. Owner final read is checklist item D. -->

# Yaleb: an agent-built index over a living vault

Yaleb indexes a vault of ~2,600 notes. Before it, "everything about X" meant grep and a few passes through the same files.

## What it is

A query backend over a personal knowledge vault: it ingests records, links, and session notes into app-owned tables, then answers search, related-notes, timeline, and brief questions as one call instead of a chain of grep-and-read hops. Markdown stays the source of record; the database is a derived, regenerable index — the same vault always produces the same records, checked by a semantic compare at the end of every build, and a diff is a bug, never something to patch. It is 634 lines, every route identity-checked, 50 declarations. And it carries a product name rather than a role name because of where it comes from: it started life as a personal Obsidian-CLI tool that agents used to read my vault more efficiently — the public version is the standalone `yaleb` CLI, with that vault-reading machinery built in.

## Why we're showing it

It's the first real program written in Belay — built end-to-end by agents, approved by reading signatures and running checks. Its check headline prints the accounting itself: `17 routes, 0 public, 0 public_write — all accounted`. The full rebuild went from 52 argument-bound calls / 21 s to 8 body-file calls / 16.4 s — the ingest rides file-based bodies instead of thousands of argument bytes, and the purge runs keyed deletes instead of a loop.

## What building it taught the language

The main article summarizes that loop. Here is the tool's side of it — the failures, because those are what did the teaching.

**The round-trip death.** The first ingest posted one record per call: a full vault was ~3,250 separate invocations, minutes of wall time — until one hit the language's own argument-size ceiling (E2BIG) and refused, loudly. The wrong lesson was to chunk harder and keep the loop. The ruling went the other way: the language grew bulk keyed upserts and file-based request bodies, and the death loop became the 8-call rebuild in the receipts.

**The starvation.** The owner's first bare run died at E_FUEL: the default budget covered ~400 records, and the batched route processes the whole stream in one program run. Live calibration to 10M steps let it pass — and the fix shipped the same day: the CLI now auto-sizes fuel from the extraction counts (visible in the report as `Fuel: <n> (auto: …)`). The default stopped being a constant the operator had to know; it became a derived number. A 6,002-note starvation rig guards the regression.

**The store-location tangle.** A secrets store that works in the lab and tangles in the field: where the key lives, who can read it, what happens headless. That tangle consumed a real design pass — hit three times before it stuck — and became the language's secrets UX: `belay secrets init`, key-file resolution, and a loud refusal where a silent fallback would have been easier.

**The anchor churn.** The first extractor numbered anchors globally, so inserting a note re-keyed everything after it — every downstream record's identity drifted. The wrong fix is renumbering smarter; the right fix made anchors per-section and deterministic, and record identity stopped moving.

**The quadratic purge.** Purging 425 keys needed 4.5 million fuel units the expensive way. The fix wasn't a bigger knob — it was the collection family doing its job, and the requirement fell to 2,589: a 1,752× reduction that came from a verb.

**The diagnostics bar.** Every error an agent hit had to name its repair. That bar now governs all 79 diagnostic codes, so the next failure gets fixed from the message instead of guessed at.

## Zero laws, zero hand-written contracts

Zero laws. Zero hand-written contracts. Worth explaining, because laws and contracts are a big part of the language.

A `law` is a claim quantified over values — this function's output is always sorted, proven for every input, not tested on some. A contract line (`requires`/`ensures`) is the per-function version: the caller must prove the precondition, the body must prove the postcondition. They are how you state the invariants that are not already structural.

Yaleb needed none, and the reason is the design working rather than a gap. The properties a backend like this cares about — no route without an identity check, tainted data never reaching a sink, secrets never echoing, mutable state owned by the host — are carried by the checker and the runtime as structure. There is nothing to write, because there is nothing a signature could omit. The one proof obligation in the headline — a loop bound in the timeline — was derived by the checker itself, not written by anyone. The programs that do write laws are the invariant-carrying kind: auth cores, protocols, the places where the claim is the product. A vault index is not that, and the language never pretended otherwise.

## Where it stands

Daily use, on a vault that keeps changing. v1.3 is in flight on three fixes: a purge path with a known bug (keys containing the characters that need HTML-escaping — `&<>"'` — silently miss), a timeline migration to the newer windowing collections, and a client-normalization cleanup. Beyond that: field filtering is a named future, search is substring-only and unranked, and staleness warns rather than lies — when a build fails, the old index stays untouched, so readers never see a half-built thing. One standing limit: the secrets store resolves from the backend program's directory — multi-directory rigs point it at a key file in config. That limit was hit three times live before it stuck.

## The receipts

The receipts live in the repo, under `receipts/`. Repo: [Yaleb](https://github.com/belay-lang/yaleb) — prerequisites: the belay toolchain, Node and Go, an Obsidian vault; config in the repo.

Built by agents. Governed by a human. Indexed everything.

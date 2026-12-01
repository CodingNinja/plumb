# m4-13: how the pipeline runs derive and publishes

## Context
M4 wires the derive runner (m4-06) into the M3b pipeline (m3b-23): L1 after the links pass, reattach, L2 with the
injected as_of and the ledger snapshot, then publish (§8.6 S6/S7, §10.0). None of the M3b passes reports which
documents or files it changed, and no store method wrote `repositories.generation`.

## Decision
- **Order per run:** ingest, sync, content, generated, docs, links, drop unreferenced, **derive L1** over every target
  snapshot of the run (the same targets as the content and links passes), **reattach** (when the plan has it), **derive
  L2** over the same targets, **publish** = `IndexTx.BumpGeneration` (new, granted by the lead; one feed row per
  publish). The first failing step stops the run; there is no publish, so the previous generation stays.
- **Dirty set by before/after diff:** a run that is not deriving in full captures each target snapshot's effective
  files (content, status) and documents (path, content) before the sync and compares after the links pass; added,
  removed and changed files and docs are the batch (the runner adds one-hop neighbours). Scoped jobs capture only the
  named worktree's snapshot. A snapshot new to the run is derived in full.
- **Full derive** on deep, relocate and replay_impossible jobs (Cold is deep), on a job planned under other versions
  (Versions now carries every engine's Spec.Version, S26), on the first run of a Pipeline, and on the run after a
  failed one (`needFull`): what a failed run left half derived is in no dirty set.
- **as_of is never computed by the pipeline:** `Deps.AsOf func() int64` is required. Until MP's day-boundary tick
  source lands, `pipeline.DayBoundaryAsOf(clock, loc)` / `LocalDayBoundaryAsOf(clock)` (most recent midnight of the
  injected clock) are what the daemon and m3env pass. No `ledgerview.AsOf` call: the whole ledger snapshot is passed
  (PO 2026-11-26, audit A5).
- **DeriveL2(ctx)** (ledger write, day tick; MP wires the triggers): reattach, L2 over every non-evicted snapshot,
  publish. If the pipeline has not published since it was created, or its last run failed, it runs a cold job
  instead, since L1 is not known to be complete.
- **A refused catalogue** (cycle, two writers) does not fail `pipeline.New`: it is logged by the runner and every run
  fails at derive, so nothing is published (§8.6 "release logs and refuses to publish"); the M3b rows of that run are
  still written (idempotent, rewritten next run).
- **L1Context.RuleVersions** = adapter ids, engine names and rule names with their versions; a name that two of them
  carry at different versions fails `New` (no ambiguous lookup).
- **Finding store evidence check:** the store's own default (on in test binaries) stays unless `CheckEvidence`
  turns it on; the pipeline never turns it off.
- **m4env Dump(L2)** builds the findings summary itself from the FindingReader (m4-31's summary has not landed):
  one line per finding by fingerprint (rule, severity, state, sorted evidence refs), then meta as_of and ledger_hash.

## Why
Smallest correct design (v1 lean): no new pass API in M3b packages, no migration, the diff reads only what the
snapshot already stores. Deriving every target snapshot keeps derive consistent with the links pass's view.

## Revisit if
The before/after capture shows in a profile (M12): then have the docs and content passes report their changes.
m4-31 lands its FindingsSummary: switch m4env.Dump(L2) to `DumpDerived(Layers L2)`. MP lands the tick source: the
daemon passes it instead of `LocalDayBoundaryAsOf`.
- Reattach runs on every run that derives L2 (scoped jobs included), cheap and idempotent, so L2 sees the ties a cold run sees. A scoped job while needFull is set runs as a deep job. An ambiguous version name is a catalogue refusal (New succeeds, runs refuse to publish).
- ruleVersions: only two rules, or a rule and an adapter, sharing a name at different versions is refused; an engine name only fills a gap (engine freshness@1 and rule freshness@3 coexist in the real catalogue; the rule's version wins).

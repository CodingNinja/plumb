# Lead handover 2026-11-29: finding quality, render-loop fix, rounds

> **2026-11-29: the swarm moved to the new swairm.** The old agent kit is gone, so commands in this note such as `swairm tell`, `checkin`, `job`, `slot`, `task-*`, rounds and `marathon.js` no longer exist, and landed tickets' handoffs were removed (they are in git history). Use `swairm status`, `swairm ticket list` and `swairm inbox --as conductor`; the `swairm` skill explains the rest. Agents start by themselves once `swairm conduct on` is run.

## Why
PO: what Plumb produces is "fundamentally not working well". Audit of fish-mfd (468 findings) is in design/ideas.finding-quality.md (audit table, design, open choices).

## Done in this session
- Beachball fix (landed in master): BriefingScreen.swift FirstCardReturn no longer swaps views when the keyboard moves on/off the first card (focus-loss loop); new Window/RenderLoopGuard.swift logs a fault to Console (subsystem app.plumb.shell, category render-loop) when TodayDestination, BriefingList or ShellCommands redraw >40x/second. Old build pegged at 99% in 15 min (two identical samples); fixed build was 0.7% after 30 min. Not proven. Installed /Applications build is still OLD: `make install` to get the fix.
- Tickets fq-01..fq-07 (epic finding-quality), scopes narrowed so `swairm ticket lint` shows no fq errors. New AI code goes in new packages service/judge, intelligence/judge and the integrity engine; do not edit service/ai/** (fp-54b) or engines/linkres (ac-06).
- Round wf_70532891-fff (label fq, 4 builders) builds fq-* and ac-*. At 12:30 fq-01, fq-02, ac-02 landed; fq-03, ac-01 building.

## Open / for the PO
1. Consent: may repository text go to a hosted model? Until answered, on-device only, hosted OFF (fq-03 brief).
2. Rule changes: users can mark a finding wrong (feeds the answer key); any "findings must be deterministic" rule yields to "rules nominate, evidence decides".
3. senior, architect, pm, git have no on-call agent (`swairm checkin`); disk 72 GB free, 13 landed worktrees unpruned (`swairm prune --landed`).
4. Old tickets stuck: fp-26a, fp-69 (done, not submitted), fp-55j (no builder 30+ min).

## Other sessions
- markdown-doc-app-b4: curator/agent that rewrites docs; will use fq-01's answer key (Evals/finding-key/, design/finding-key.md) as its scoring set; asked PO how to split ac-* vs fq-*.
- Indexing fork: owns pf-* (perf) round wf_1f5c40d8-938/ac-pf; ac-* epic is mine; do not --force a BUILDER ALIVE.

## To continue
`swairm checkin`, `swairm ticket stats`; if the run stopped: Workflow scriptPath .workflows/marathon.js args {"ready":true,"max":30,"maxBuilders":4,"include":["finding-quality","ai-curator"],"label":"fq","strictDeps":"wait"}. After fq-01 lands, run the precision report and read design/finding-key.md first.

## From markdown-doc-app-b4 (closing), 2026-11-29
- I (this lead) own ac-* AND fq-*: one lead owns the shared judge stage. b4 started nothing on either.
- PO ask to fold in: an agent that rewrites docs and fixes Plumb's wrong guesses through the MCP tools (ac-10 is the rewrite-as-proposal ticket), plus a repo mapping config corrected by AI (ac-05/ac-06 curation file). Example bug: Weather's "In one paragraph" quotes docs/specs/data-sources.md instead of describing Weather.
- b4's quiet 10-minute check is committed (d3bfc68f). TODO nobody owns: restart plumbd to run it live; then ~/Library/Logs/Plumb/plumbd.log should stop repeating "docs pass done" every 10 min. A periodic check runs in full only after local midnight or a real change. Frozen finding: start at backend/internal/indexer/pipeline/quiet.go. No test for the skip itself was written. b4's note: memory/quiet-periodic-check-and-ai-fix-plan.md.

## Paused for the swairm kit update (2026-11-29, by swairm-28 / PO)
`swairm tell --pause` sent; round wf_70532891-fff stopped. State when paused: fq-01..fq-07 and ac-01, 02, 05, 07, 08, 09, 10, 11 LANDED; ac-03, ac-04, ac-06 backlog (blocked by fp-50e/fp-50f/fp-23d/linkres deps). To resume: wait for swairm-28's "safe to resume", read swairm/CHANGES.md for conductor steps, `swairm tell --resume`, `swairm checkin`, then rerun the round: Workflow .workflows/marathon.js args {"ready":true,"max":30,"maxBuilders":4,"include":["finding-quality","ai-curator"],"label":"fq","strictDeps":"wait"}. Then run the fq-07 before/after audit on fish-mfd and relay open PO choices (hosted-model consent, rule changes).

## Also done / still open at close (2026-11-29)
- Sidebar footer "Indexing 0 of 2 files" fix, committed: during checking the bar counted snapshots (2 copies), not files, and sat at 0 until master's 41 checks finished. Footer now says "Checking your documents" (SidebarFooter.checking, no numbers shown) and derive.go reports finer progress (deriveUnit = 1000). Unit test added (SidebarFooterTests). Not seen in the running app: rebuild Plumb + restart plumbd first.
- Pipeline tests fail on master (derive_test.go:89, 152, 189, 243), not from my change: cause is fp-40b (e7756313) seeding worktree overlays from a dirty set on cold/after-failure runs. Indexing session filed fx-01 (P1) and will build it.
- Nobody has checked what the landed fq/ac tickets produce. Next conductor: run the fq-01 precision report on fish-mfd (Evals/finding-key, design/finding-key.md), then the fq-07 before/after audit, and judge whether the findings are actually better. Hosted-model consent is still undecided (hosted OFF).
- To get fixes live: `make install` (replaces /Applications build; beachball fix + footer), restart plumbd (quiet 10-minute check, d3bfc68f).
- Peers: swairm-28 (kit update; wait for its "safe to resume", then `swairm tell --resume`), Indexing fork (pf-*, fx-01), markdown-doc-app-b4 closed.

## Perf lead closed (2026-11-29)
The indexing/perf lead session closed; its handover is handoffs/lead-handover-2026-11-29-perf.md (fa9af6ac). Until a new lead opens, nobody drives pf-*, dr-* or fx-01 (fx-01 = failing derive tests). A resuming lead may add them to the round (args are in that handover). ac-* and fq-* stay with the finding-quality lead.

# Lead handover 2026-11-28: finish plan (fp) swarm

PO's brief, in their words: "find all the not done stuff, prioritise it into a list of tasks. We want to start using
Plumb as part of our own plumb ai workflow. We want to finish everything planned that we didn't do" and then "Use
swairm to coordinate. do it all".

## PAUSED by the PO (2026-11-28 ~20:15): "pause work on plumb for now"
- `swairm tell --pause` is set; every round and on-call agent is stopped; no check-in timer.
- fp-40b LANDED after the pause (e7756313, accepted by the conductor as lead dev); a sampled senior review of it is due.
- Unlanded, saved on their branches: fp-26a, fp-69 (WIP
  saved by the conductor), fp-23b, fp-55j, plus held fp-06d (214 snapshot images, unreviewed) and fp-06e.
- **To resume:** `swairm tell --resume`, restart the four on-call agents (pm auto-solves), then start the round
  again with the same args as wf_5467f2ed-f3a; landed tickets are skipped. Re-include fp-23b and fp-55j.
- Landed since 19:00: fp-c1, fp-c2, fp-c7 (architect follow-up: bounded repos.scan), fp-40a, fp-06b, t-18
  (Settings pane height), fp-23a, fp-29a.

## Conductor since 19:00: markdown-doc-app-1d
- Round wf_5467f2ed-f3a: 80 tickets (phases 0-2, drill-in, Quick Look, Repository page tabs, and the deps they
  need), 3 builders, strictDeps "wait". On-call pm/architect/senior/git run as 1d's Sonnet subagents (99 closed).
- **decisions/0009 (PO 19:10): minimal tests now; tests are written tomorrow.** Held for that pass: fp-06d,
  fp-06e, fp-06f, fp-27e, t-14 and t-17, plus the earlier holds (fp-07c, fp-08b/c/d, as-12). Feature tickets
  had their deps on those dropped. Release them with `swairm ticket unhold <id>`.

## NEW CONDUCTOR START HERE (handover from markdown-doc-app-1e, 2026-11-28 ~18:30)
The PO asked for a fresh session because 1e's context got big. Session 66 has closed too: **you are the only
conductor in this repo** (fp-*, plus 66's an/nt/as/sr/t tickets). 66's notes: handoffs/lead-handover-2026-11-28-annt.md.
PO's standing brief to the conductor: "be me while I'm away". Every 30 min, check the workers: unstick them, cut
wasted tokens and turns, question bad approaches, tell a builder to hand back (checkpoint + Remaining + stop) rather
than grind. Follow kit changes announced by swairm-e7 (the kit maintainer session).
1. **Each check-in:** first `swairm checkin`, and act on every [ATTENTION] line. Then `swairm status`,
   `swairm msg log -n 10` and `git log --since='35 minutes ago' master`. Keep it to 1-3 Bash calls.
2. **Round:** wf_44d3f8db-cad ran inside 1e and stops when 1e closes. Tickets left `building` resume from their
   checkpoints. Start a new round: `swairm workflow install`, then Workflow `.workflows/marathon.js` with
   `{"ready": true, "max": 45, "include": ["fp-", "t-", "an-", "nt-", "as-", "sr-", "m4-34", "m5-37", "mp-18"],
   "exclude": ["fp-14"], "label": "fp", "maxBuilders": 3, "strictDeps": true}`. Held tickets are skipped by themselves.
3. **On-call** (Agent-tool Sonnet subagents; they wait with run_in_background and act on the notification; each stops
   after about 120 turns or 3 IDLE results, then restart it): senior (found 5 real bugs in 2 h, worth it), architect, and
   **pm, which must auto-solve** stuck questions and builders, not just flag them (PO rule). Keep **git** off until
   e7's fix ships: oncall git got LAND items that the round's landers were already handling, and wasted about 120 turns.
4. **Known kit bug (e7 is fixing it):** workflow builders that put a long check in the background end with PAUSED. Their
   background jobs get killed and the ticket sits in `building` with no builder. Until the fix ships, look for
   `builder:NNm-ago` over 20 min in `swairm status`, read the PAUSED note in the round's subagent transcript, and finish
   it by hand: `cd .worktrees/<id> && swairm job start submit-<id> -- swairm task-submit`, then
   `swairm job wait submit-<id> --for 9` from that worktree.
   - **fp-23a (open):** a2 PASSES (445 s). a1 fails on a false positive: the grep `"[^"]*worktree` spans quotes and
     matches the Go field `r.Worktrees`. Fix a1's regex so it matches only inside one string literal, e.g.
     `"[^"]*worktree[^"]*"`, and delete the stale "a2 not confirmed" line under Not done in its handoff. Then submit.
   - **fp-23b:** bounce fixes are committed (80ec9681). The hand submit at 18:25 FAILED a1, the demo-daemon UI check
     (`make demo-bin && PLUMB_DEMO_PLUMBD=...`), after 96 s. It is NOT SUBMITTED. A fresh builder should read
     the a1 output (`cd .worktrees/fp-23b && swairm job wait submit-fp-23b`), fix the cause, and submit.
     Narrow a1 to the basics if needed (decisions/0008).
   - **Kit frozen (David via swairm-e7, 18:35). The final fix has landed (kit 0595101).** .workflows/marathon.js is
     already reinstalled from 0595101. Send no new kit requests.
     - Marathon builders now use `job start` plus a foreground `job wait --for 2` (never run_in_background), and a
       PAUSED builder is re-spawned once. **Item 4's workaround is no longer needed.**
     - Each ticket has one builder: task-start refuses a second while one is alive (`swairm ticket alive <id>`;
       `--force` overrides).
     - oncall git now gets LAND only for real stalls, with conflict hints naming the files. **You may run git on-call
       again** (item 3).
     - A ticket left `building` with no agent: the next round with `ready: true` picks it up, or run
       `swairm task-start <id> --force`.
     - Never run oncall from a workflow agent. On-call agents are Agent-tool subagents only.
5. **Holds** (decisions/0008, PO: basic tests while building, deep tests after): fp-07c and fp-08b/c/d, plus 66's
   as-12 (quiet-machine pass). Unhold them once the feature tickets have landed.
6. **fp-14's lead step is now the conductor's** (the PO approved this, relayed by markdown-doc-app-99): Lead steps 1-3
   below. That means `make dogfood-up DOGFOOD_DIR=$HOME/.plumb-dogfood-2`, `.mcp.json` pointing at the dogfood socket,
   and know_cmd. Do what your permissions allow. For anything only David can do (for example the permissions
   edit in .claude/settings.json), send him ONE message with exact steps.
7. **Done today by 1e (for context):**
   - Mac UI runs go through `swairm screen` (9e5ac99d).
   - Fixed priority inversions: fp-40a is P1, the other P3 blockers are P2.
   - fp-69 filed (sidebar scope tint and the 1 px footer line).
   - t-13, t-14 and t-15 adopted, with deps on fp-23c/e, fp-24a, fp-30c and fp-60f.
   - Overlap deps (fp-40b waits on fp-30a); lint is clean.
   - Pruned landed worktrees (branches kept); disk is about 79 GB free.
   - `pickedEffortModel: claude-fable-5-2` in workflow meta.json is metadata only. The transcripts show only Opus,
     Sonnet and Haiku, so the never-Fable rule held.

## START HERE (planning session closed, 2026-11-28 ~12:15)
- **No fp round is running.** Round 1 (runs wf_d8b55617-512, wf_65aebb4a-a23) was stopped twice to pick up ticket
  changes. fp-01, fp-02 and fp-03 are `building` in their worktrees, so a new round resumes them from their
  checkpoints.
- **Conductor since 12:29 (2026-11-28): markdown-doc-app-1e** (round 2 = run wf_44d3f8db-cad). -66 keeps an/nt/as/sr.
- **To start a round** (fp-mkround.py is retired): run `swairm workflow install`, then
  `Workflow({scriptPath: ".workflows/marathon.js", args: {"ready": true, "max": 45, "include": ["fp-", "t-13", "t-14", "t-15", "m4-34",
  "m5-37", "mp-18"], "exclude": ["fp-14", "fp-45a", "fp-45b"], "label": "fp", "maxBuilders": 3,
  "strictDeps": true}})`. m4-34, m5-37 and mp-18 are the old milestone acceptance runs that fp-65 waits on.
  Shared builder rules are in swairm.json `brief_common`; the model cap (never Fable) is the kit default plus
  swairm.json `models`.
- **Kit batch 2 (2026-11-28 ~13:45), fp conductor's part:** worktrees of landed tickets pruned with
  `--keep-branches` (no branch deleted); `.worktrees/ui-tests` and `.worktrees/swift-gate` are kept on purpose (an
  untracked KEEP-long-lived-worktree.txt makes prune skip them). DONE 16:47 (9e5ac99d): Mac UI runs wait for the screen
  through `swairm screen` (swairm.json "screen", front = the Debug Plumb.app under .build/dd).
  scripts/ui-batch.sh keeps its calling convention and wraps `swairm screen run`; scripts/ui-may-run.sh and
  tools/agents/ui-hold.sh forward to `swairm screen may-run` / `hold` (`swairm screen free` ends a hold). A may-run
  inside a screen run passes (checked). ~/plumb-scratch/ui-hold.sh is the old copy, untouched. Kit "warnings"/"stubs" gate steps: optional, not configured.
- **On hold (decisions/0008, PO 2026-11-28 ~17:30: basic tests while building, deep tests after):** fp-07c,
  fp-08b, fp-08c, fp-08d. Only release-phase deep-test/perf tickets wait on them (fp-60a/d/e, fp-64a/c, fp-66).
  `swairm ticket unhold <id>` each once the feature tickets have landed.
- **Fixed since planning:**
  - Junk acceptance lines in 24 phase 0-1 tickets (the planner split sentences into single letters; found by
    markdown-doc-app-1e). Removed, and a judged plan-row check added where none was left.
  - Every fp/as/sr scope overlap now has a dep (lint shows no E lines on fp).
  - fp-c1 depends on as-01.
- **New:** decisions/0007. The public domain is plumb.dmann.dev, held in ONE config value; ticket fp-63c (P1)
  builds that setting. There is no Developer ID and no Sparkle key yet: the release tickets build placeholders and
  don't ask the PO for them.
- **Advice from peers** (fish-mfd-3b, markdown-doc-app-1e):
  - one on-call answerer for @po questions; the conductor doesn't also answer;
  - resume rather than restart a run;
  - each conductor tick is one command;
  - conducting is Sonnet work.

## State
- Plan: design/plans/finish-plan-2026-11-28.md. Evidence: design/plans/finish-audit-2026-11-28/.
- 184 swairm tickets fp-* (milestones FP0 to FP4), written by three planners. Contracts fp-c1..c6 come before
  the phase 3 features. fp-66 is the final gate and depends on every fp ticket.
- PO decisions: decisions/0004 (separate dogfood daemon ~/.plumb-dogfood-2; 3 builders for fp; FULL Timeline in
  v1; WP7 yes; Undo of Apply; build the Settings panes) and decisions/0005 (lead-84 folded into fp-40b; its
  worktree was removed, branch lead/84-overlay-derive-incremental kept).
- Cancelled: m2-05/12/13/14/15 (replaced by the Go core), m7a2-07 (old Today goldens; fp-65d replaces it),
  lead-84.
- Session markdown-doc-app-66 runs its own swarm on an-* (annotations) and nt-* (notifications). fp tickets depend
  on an-00/an-01/an-02 where they share files. Never pass an-/nt- tickets in fp rounds.

## Running rounds
- Round 1: Workflow run wf_d8b55617-512. The script is a copy of the kit's marathon.js with the fp ticket list
  embedded (scratchpad marathon-fp-r1.js). Args: maxBuilders 3, isolate false, strictDeps true. Tickets whose
  deps are not landed or not in the run (an-*) are SKIPPED and go into the next round.
- Next round: `swairm ticket stats`, `swairm ticket sync`, then
  `swairm ticket ready --json --all | python3 -c` to filter `fp-*`, and start a new marathon run with
  `{tickets, maxBuilders: 3, isolate: false, strictDeps: true}`. Repeat until no fp ticket is open.

## Lead steps (not tickets), in order
1. After fp-10 and fp-11 land: `make dogfood-up DOGFOOD_DIR=$HOME/.plumb-dogfood-2`. Record the first-index time
   and CPU (warn only).
2. Restore `.mcp.json` pointing at the dogfood socket, and check that the project server shadows the user-wide
   `plumb` server (`claude mcp list`). In `.claude/settings.json`, allow the read tools and deny the four write
   tools. The PO may have to apply the permissions edit.
3. Set `know_cmd` in swairm.json (the knowledge line on ticket cards).
4. Stage 0 exit: 10 lead lookups with at least 9 right. Log them in handoffs/plumb-dogfood-log.md (fp-12 creates
   it).
5. After fp-14 and fp-18: turn on the project hooks for two builders per round (fp-19).
6. Ask the PO whether to purge the installed spool. It holds paths from other projects; fp-01 stops new ones but
   does not purge the old ones.
7. After fp-22: wire plumb-write.py into the reviewer role and `swairm decide`.
8. fp-21: run `make dogfood-app` with the PO watching.

## Rules
- Never quit, restart or reinstall /Applications/Plumb.app or its plumbd (fish-mfd uses it). No `make install`.
- UI runs only through scripts/ui-batch.sh; the PO's screen comes first.
- Waiting on PO inputs, asked through `swairm ask @po` by the tickets:
  - fp-61d: early-access endpoint
  - fp-61e: domain
  - fp-62a: Sparkle key
  - fp-62b: Developer ID and notary profile
  - fp-63a: feedback mailbox

# Lead handover 2026-11-29: quiet check, AI curator, perf stream, decision review

> **2026-11-29: the swarm moved to the new swairm.** The old agent kit is gone, so commands in this note such as `swairm tell`, `checkin`, `job`, `slot`, `task-*`, rounds and `marathon.js` no longer exist, and landed tickets' handoffs were removed (they are in git history). Use `swairm status`, `swairm ticket list` and `swairm inbox --as conductor`; the `swairm` skill explains the rest. Agents start by themselves once `swairm conduct on` is run.

Session closed by the PO while the swarm was **paused for a swairm kit update** (`swairm tell --pause`, requested by
swairm-28). First thing for the next lead: wait for swairm-28's "safe to resume", then `swairm tell --resume`,
`swairm checkin`, and start a round (see "Next round").

## Landed / committed

- **Quiet 10-minute check** (d3bfc68f). The periodic reconcile ran the whole pipeline every 10 minutes even when nothing
  changed ("indexing" + "Findings for master are ready" on a loop). Now a job marked `Periodic` ends silently when the
  last run completed, no snapshot files/docs changed, tips/states are the same, the as-of day hasn't rolled over and
  versions match. Code: `backend/internal/indexer/pipeline/quiet.go`; flag set in `watch/planner/planner.go`. Documented
  at the top of CLAUDE.md. Not yet seen in the installed app (needs a plumbd restart from a new build).
- **pf-01 landed**: plumbd times every request ('slow request' log over 100 ms) and serves pprof on a unix socket when
  `PLUMB_PPROF` is set.

## Epics planned (tickets in tickets/, lint clean)

| Epic | Tickets | Owner | State at close |
|---|---|---|---|
| ai-curator (design/ideas.ai-curator.md) | ac-01..ac-11 | **markdown-doc-app-0b's rounds** (agreed) | ac-01, ac-02 building in 0b's round |
| perf | pf-01..pf-10 | this lead | pf-01 landed; pf-02 building (paused); rest backlog on pf-01/pf-02 |
| decision-review | dr-01, dr-02 | this lead | dr-01 ready; dr-02 waits dr-01 + fp-43d |
| fix | fx-01 | this lead (unless 0b takes it) | ready, P1 |

Also: **fp-31c landed** (unblocks ac-03/04/06). Round wf_d01a9e94-75c ended: pf-01 and fp-31c landed, pf-02 PAUSED mid-build (resume with `swairm task-start pf-02` / next round), everything after it skipped. Its reviews filed t-19 (from ac-01), t-20 (finding-quality QA), fq-08, fq-09 (from fq-03). fp-64a/b/c now depend on every pf ticket (the final
quiet-machine baseline comes after the perf stream). Priorities raised: fp-31c, fp-21, fp-46b4, fp-46b6 to 2;
fp-47b, fp-53a to 1 (they block pf-07, pf-05).

## Next round

`Workflow({scriptPath: ".workflows/marathon.js", args: {"ready": true, "max": 20, "maxBuilders": 5,
"include": ["pf", "dr", "fx-01", "fp-31c"], "label": "pf-dr", "maxModel": "opus", "briefExtra": "Perf tickets:
measure before and after, prove answers are identical, never touch the installed plumbd or its data dir (copy into
.build/), never switch the SQLite driver or database. Never wait in a loop."}})`. Do NOT include `ac` (0b owns it).
Don't use `strictDeps: "wait"`: it spawned agents that sat polling for far-off dependencies.

## PO decisions and quotes (2026-11-29)

- Perf: "the app kinda sucks performance wise. fix it. don't make mistakes." / "Even a loaded machine it should be
  fast, it's just displaying some basic text." / On swapping the SQLite driver: "Don't do this. It's not the fix. Our
  code is the problem." (written into every pf brief and memory).
- Curator: "I'm not sure" is better than a wrong guess; misattribution is fundamental, not just "In one paragraph";
  a UI where AI analyses everything with accept/reject; "bulk fix" everything (ac-11).
- Decision review: "better way to do this fast. it's not always yes/no, sometimes it's a choice" (dr-01/dr-02).

## Evidence behind the perf stream (fish-mfd, installed plumbd, while indexing)

- CLI reads: status 1.1-6.5 s, check 1.2-1.6 s, search 1.3-3.4 s, others 0.26-3.2 s; CLI start ~40 ms.
- Sample: CPU in SQLite + capsule engine `Graph.Inbound` per entry point; `repos.list` counts findings one query per
  finding; search does per-section lookups after FTS; `wait4` (child processes) on some path.
- plumbd.log: 38 "two heartbeat pongs missed" (app loses plumbd), 36 "job did not complete" each followed by a deep
  rerun, 173 "job queue is full", first_useful up to 22 min (budget 3 s), cold_documents up to 1 h (budget 20 s).

## Known problems

- **Four pipeline derive tests fail on master** ("derived worktree... from a dirty set", derive_test.go:89/152/189/243).
  They fail at be20e271 too (before the quiet check, with Fixtures/ present; without Fixtures/ they SKIP and look
  green). Cause: fp-40b `seedFromBase`. Ticket fx-01.
- fp-26a's lander died ~16 h before this session; not recovered (`swairm job start land-fp-26a -- swairm task-land fp-26a`).
- No on-call senior/architect/pm/git agents were running; builders with questions wait.
- Main checkout has another session's uncommitted Swift edits (Briefing/Today/ShellCommands, RenderLoopGuard.swift:
  0b's beachball fix). Leave them alone.

# Lead handover 2026-11-29: this repository moved to the new swairm

Session closed by the PO after the migration. Steps 1–6 of `~/.claude/skills/swairm/MIGRATING.md` are done;
agents are **off**. Nothing is running for this repository.

## State

- Commit `81e6d15f` on `master` removed the old kit from the repository. Not pushed.
- Tickets live in `.git/swarm` (local, not in git): 46 ready, 117 waiting, 416 landed, 11 on hold, 8 cancelled.
- `swairm doctor`: clean. `swairm inbox --as conductor`: empty. No open questions.
- `swairm conduct off` was run, so new tickets do not start agents by themselves.
- The old kit's state is backed up in `.git/swairm-kit-old` (the older `agent-jobs`, `agent-inbox` and landing
  logs are in its `legacy/` folder).
- swairm-28 has the report and fixed the migrate bugs it listed (swairm `ceb2e3e`).

## Next steps, in order

1. **Wait for the PO's start prompt.** Then step 7: `swairm conduct on --lanes 3` (start small), and step 8: tell
   swairm-28 that agents are on.
2. **A day after agents run normally:** `swairm migrate --finish` deletes `.git/swairm-kit-old`.
3. **Two tickets are on hold and need rewriting** (each has a message saying why):
   - `fp-22` builds a script under `tools/agents/` and wires it into the senior reviewer role and `swairm decide`;
     all three are gone. Re-plan it, or cancel it if one session report per ticket is no longer wanted.
   - `fp-04c` edits `design/plans/M5.json`, which no longer exists. Rewrite check a1 and the scope against
     `design/plans/M5-plan.md` and the swairm ticket `m5-24`.
   - `fp-66` (the final gate) depends on both, so it cannot start until they are reopened or dropped from its deps.
4. The other nine held tickets are held by the PO (reasons are in each ticket's messages): `as-12`, `fp-06f`,
   `fp-07c`, `fp-08b`, `fp-08c`, `fp-08d`, `fp-27e`, `t-14`, `t-17`.

## What changed in how we work here

- No rounds, no `marathon.js`, no on-call or monitor agents, no `tools/agents`. The daemon starts builders,
  reviewers and a coordinator. The conductor session answers the PO from `swairm status` and the board
  (http://127.0.0.1:8770/), adds or changes tickets, and handles `swairm inbox --as conductor`.
- `swairm.json`: base `master`, gate = the old land gate (backend build plus the finding-key warning), lockfiles
  shared, 3 lanes, sonnet for every role (a ticket's own model wins). `brief_common` names the new commands.
- Makefile: the heavy-slot wrapper is gone; agents run make targets through `swairm run --heavy -- make <target>`.
  `make bench-index` and `make dogfood-up/-status/-down` use `swairm run --bg`, `swairm wait job:` and
  `swairm run --stop`. These targets parse (`make -n`) but were **not run** after the change.
- Mac UI tests: `scripts/ui-batch.sh` through the repository's own `scripts/ui-screen.sh` (`may-run`, `run`,
  `hold [MIN] [why]`, `free`, `status`). The script was smoke-tested; **no UI suite was run** through it.
- Milestone notes and acceptance lists from the old plan JSONs are in `design/plans/<milestone>-plan.md`.
- 612 handoffs of landed work were removed (they are in git history before `81e6d15f`); 46 stay.
- `swairm run` is a job, not a wrapper: after 9 minutes it prints RUNNING and exits 0. Use `--for MIN` or
  `swairm wait job:<name>`.

## Left as it is, on purpose

- Decision records, kept handoffs and dated plan documents still name old commands: they are history.
- `fp-64a`, `fp-64b`, `fp-64c`: `swairm quiet` and the exclusive slot have no replacement yet; each ticket has a
  message saying to check the machine is quiet by hand.
- About 130 old task branches of squash-landed tickets, and four worktrees that are not tickets
  (`m89-integration`, `site-preview`, `swift-gate`, `ui-tests`).
- The zombie reaper (`~/plumb-scratch/reap-zombies.sh`) was stopped with the PO's OK. Its protect list only knows
  old kit names, so do not restart it unchanged.
- `checkpoint.html` in the main checkout is untracked and belongs to an earlier session.

## For the PO

- `~/.claude/CLAUDE.md` ("Never wait in a loop: use `job`") still points at `~/.claude/skills/swairm/kit/job`,
  which no longer exists. The replacement is `swairm run --bg --name N -- <cmd>`, then `swairm wait job:N`.
- Four memory notes describe the old kit and are marked obsolete in the memory index (marathon gotchas, zombie
  reaper, swarm monitor, board alerts). Deleting them was blocked for the agent; delete them if you agree.

# pf-11: why Plumb never stops reading a repository where nothing changes

Date: 2026-11-29. Ticket pf-11. Reported in handoffs/lead-handover-2026-11-29-repo-fit.md section 3.2.

## Cause (with evidence)

**The daemon's own 10-minute check is not marked periodic, so the quiet check never runs.**
`internal/daemon/settings.go` `(*Daemon).periodic` queues, every check interval, for every repository:

    rt.Enqueue(..., change.Job{Kind: change.Fast, Lane: change.P2}, nil)

with no `Periodic: true`. The pipeline ends a check silently only for jobs marked `Periodic` (`run.go`, `quiet.go`).
Commit d3bfc68f ("Periodic 10-minute check ends quietly") set the flag only in `planner.JobsForTrigger`, which the
watcher calls for `change.Periodic`; but nothing fires that trigger on a timer. The only caller is
`daemon/live.go` `applied`, after a failed job. So the real 10-minute check is an ordinary whole-repository fast
run: sync, documents pass, links, L1, L2 and a publish of every snapshot, with the repository "indexing" meanwhile.

Reproduced on master in a temp data folder (a dev plumbd on a fresh `git clone` of etcdadm, 4135 files, nothing
changing, `service.log_level=debug`; never the installed app):

| time | what the log shows |
|---|---|
| 20:51:24 | cold index starts (progressive) |
| 20:52:07 - 20:53:34 | first index: the default branch published 5 times (cold stage 2, symbols_referenced, symbols_source, the launch reconcile, symbols_rest), then the background derive of `refs/heads/master` |
| 20:54:17 | `plumb status`: "etcdadm: up to date" |
| **21:01:27** | exactly 10 minutes after start, with nothing changed: `docs pass done cold=false appended=0`, then `snapshot published` for the default branch (21:01:33) and the working copy (21:01:36) |

A quiet periodic check never reaches the documents pass (it returns from `quietCheck` first), so this run was not
marked periodic. The same in-package sequence with the job marked periodic (`TestSettles`) publishes nothing.

On a small, idle repository that is a few seconds of "indexing" every 10 minutes. On a big or busy one, on a loaded
machine, the run takes minutes, so the repository is "still reading" most of the time: the 42 minutes in the
report, and `plumb check` saying "still reading" with `behind: true` (F6).

## Ruled out

- **Plumb's own git commands waking the watcher.** After the whole first index and the 10-minute run, the clone's
  `.git/index`, `HEAD`, `packed-refs` and `refs/heads/master` still had their clone-time mtimes (20:50:02-04). The
  runner sets `GIT_OPTIONAL_LOCKS=0` and allows only read-only subcommands (`git/runner/allowlist.go`); the CLI's
  `git log -1` and the receipts' `git diff A B` / `ls-tree` do not write the index.
- **A stage scheduling a follow-up run.** The tiers (`first_useful`, `documents`, `symbols_*`) and the background
  derive end: in the reproduction the repository was "up to date" at 20:54 and idle (0% CPU) until the timer.
  They do republish the default once per tier during the first index (5 times on etcdadm), which is the "about six
  times each" in the report; that is the progressive first scan as designed (§16), not a loop.
- **Background stages keeping it "indexing".** The background queue drained (2 jobs) and the state went idle.

## Amplifier on busy repositories (fish-mfd)

The installed log shows 44 `job did not complete ... store: not found: tip commit <oid>` today (fish-mfd and
swairm), each followed by `the last run did not complete; running a scoped job as a deep job`. A commit changes
the worktree's files and HEAD; the planner emits a fast job for the files and a git-metadata job for HEAD, and when
the fast (scoped) job runs first its snapshot sync meets a HEAD commit that has not been ingested and fails. The
failure sets `needFull`, so the next scoped job runs as a deep job, which on a progressive pipeline is the whole
progressive first scan again (stages, symbol tiers, background derive): about eleven publishes for one commit and
plumbd above 100% CPU.

## Fix

1. Daemon (granted by the conductor, Q24): `(*Daemon).periodic` in `internal/daemon/settings.go` marks its job
   `Periodic: true`, so the 10-minute check ends quietly when nothing changed. Settings changes, Check Now, wake, mount and launch keep running in full, as CLAUDE.md says.
2. Pipeline (`run.go` `steps`): a fast job for one working copy whose sync meets a HEAD the index does not hold yet
   runs as the git job it implies (capture, ingest, every snapshot) instead of failing and turning the next job into
   a whole first scan. Its sync wrote nothing (the snapshot upsert fails first), so rerunning is safe. It does not
   ingest inside the scoped run: the git job that follows would then capture the default snapshot after its rows
   changed and never re-derive them (§15.3 #7). A fast job with no working copy keeps the old failure path, since
   its whole-repository sync may have written other snapshots before failing.

Test: `pipeline/settles_test.go` `TestSettlesWhenNothingChanges` (first index with tiers and background, two quiet
periodic checks with no publish, then a commit in the working copy whose fast job goes git-first and leaves the
next periodic check quiet).

## Not changed

- The daily deep reconcile reruns the progressive scan even when nothing changed (5 publishes once a day). It is a
  deep job by definition (it repairs drift), so it stays.
- A git-metadata job with nothing new republishes every snapshot. Rare on a static repository (it needs a ref or
  index write); left for the perf pass.

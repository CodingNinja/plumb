# pf-08 soak: index runs over a repository that keeps committing

Cause and fix: decisions/pf-08-unread-head-commit.md.

## Setup

`.build/pf-08/run.sh <before|after> 3600` starts one plumbd (`plumbd-before` built from master, `plumbd-after`
built from this branch) with its own data dir in `.build/pf-08/` and its own socket. It runs over a fresh clone of
this repository with one linked worktree. A committer lands a commit on master every 15 s and one in the worktree
every 45 s, the way a swarm does on fish-mfd. AI is off. The installed plumbd, its data dir and fish-mfd were not
touched. Both sides ran at the same time, on a machine also running the pipeline and invariant equals-cold
suites, so it was heavily loaded. The counts come from grepping each side's `plumbd.log`.

## Results

| | before (master) | after (pf-08) |
|---|---|---|
| ran | 60 min, 216 commits, plumbd alive at end | 60 min, 210 commits, plumbd alive at end |
| `job did not complete` | **1** | **0** |
| `running a scoped job as a deep job` (full rerun) | 1 | 0 |
| `job queue is full` | 0 | 0 |
| `its snapshot waits for the next history read` | n/a | 2 |
| `history read queued` | n/a | 2 |
| cold indexes started | 2 (the first one failed) | 1 |

Before: the cold index ingested history at 22:45:36. A commit landed before the snapshots sync, so the sync failed
at 22:45:46 with the production error (`store: not found: tip commit c6bd4cd1…`, for the main working copy and the
linked worktree). The next job, at 22:54:41, re-ran as a deep job and took until 23:37 (`cold_documents` 2,568,532
ms). During those 43 minutes, the index stayed at the 22:54 commits.

After: the cold index completed the first time. Twice, a run met a HEAD it had not read yet (23:38:20 and
00:13:33). Each time, the snapshot was left as it was and logged, the run completed, and the daemon queued
exactly one history read (00:13:26, 00:31:42). Nothing failed, nothing re-ran as a deep job, and the follow-up did
not loop.

An earlier after run (22:44, 26 minutes) also logged 0 failures and 2 HEAD waits. Then plumbd aborted inside
tree-sitter (`Assertion failed: (self->finished_tree.ptr), function ts_parser_parse`), when the parse hang guard
cancelled a parse under load. pf-08 doesn't touch that code, and it can happen on master too. It is filed as pf-13.
The stack is saved in `.build/pf-08/stderr-after-run1-crash.log`.

## Results are identical

`go test ./internal/indexer/pipeline -run EqualsCold` passed (377 s), and so did `./tests/invariant` (872 s). The
new HEAD-wait path is checked by `snapshots` `TestWorktreeCommittedAfterTheIngestWaitsInsteadOfFailing`. Without
the fix, that test fails with the production error.

## What this doesn't fix

On a loaded machine, a cold index of this repository still takes 20 to 40 minutes (`cold_documents` 1,291,886 ms
after, 2,568,532 ms before). While it runs, snapshots lag behind the commits. That is the indexer's speed, which is
the subject of the other pf tickets. pf-08 removes the failures and the full reruns they caused, which made the lag
grow on every commit.

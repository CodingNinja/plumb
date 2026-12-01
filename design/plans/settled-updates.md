# Plan: settled updates (PO 2026-11-27)

## The problem
While Plumb indexes worktrees and verifies findings in the background, the app gets a steady stream of small
changes: findings appear, resolve and reappear as each engine runs. Today and Findings re-sort and re-count
under the person's cursor, and the app spends its time absorbing churn. A cold start on a large repository shows
it at its worst. The real target, someone with hundreds of large AI-driven repositories, would live in it all the
time.

## Principles
1. **Publish settled results, not progress.** A snapshot's findings become visible as one atomic swap when that
   snapshot's checks finish, not row by row. In the store this is the staged L2 write already noted by b2-36:
   build the new rows aside, then swap them in one transaction. That also keeps the previous output if an engine
   fails.
2. **Background work never moves the foreground.** Today and Findings show the default branch, and the worktree
   the person is in, as settled. Other worktrees settle quietly and only change what's shown if the person is
   looking at them.
3. **One event per settle, not per row.** The daemon emits `findings.settled {repo, snapshot, added, removed,
   changed}`, coalesced per repository, at most every few seconds. The client applies it as one diff, off the
   main thread, then publishes once.
4. **Never reorder under the cursor.** The selected item and the visible order stay put. New items arrive in a
   quiet "3 new" row; resolved ones fade where they are, and the list tidies when the person scrolls or leaves.
   Mail and Messages behave this way.
5. **Say when it's settling.** TodaySummary carries `settling: true` while a shown snapshot is mid-check, so the
   UI shows "Checking…" (b2-39) instead of moving numbers.
6. **Scale to hundreds of repositories.** Use per-repository queues with priorities: the shown repo first, then
   active worktrees, then everything else, throttled by CPU and battery. Event coalescing is per repository, and
   no repository's churn wakes a window that isn't showing it.

## Work (after the reset; Opus for the backend, Sonnet for the client)
- Backend: staged L2 swap per snapshot; `findings.settled` topic with coalescing; `settling` on TodaySummary; queue
  priorities and throttling (builds on ix-02's scheduler).
- Client: subscribe to settled diffs only; apply off-main; a stable list with "N new" and in-place fades.

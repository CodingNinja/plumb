# pf-02: the read bench runs on a frozen, settled copy and compares whole answers

Date: 2026-11-29. Ticket pf-02. How to run it: design/perf/README.md.

## Decisions

1. **A frozen copy, not the live data.** The bench copies the real data dir once (SQLite online backup on a
   read-only connection, so the installed plumbd and its files are never written) into `.build/perf/snapshot`, and
   every run starts from a fresh copy of that. In the copy every repository has `watching_paused`, so plumbd never
   runs the launch reconcile or follows file changes. Why: fish-mfd changes every few minutes, and "answers stay
   identical" can only be proved when both sides read the same data.
2. **Repositories found by path in the copy.** The app's security-scoped bookmarks resolve only in the signed app; a
   dev plumbd fails every document read with "the repository is not registered". The copy's ledger is switched to
   the `path_only` locator. This changes how the copy finds the folder, not what is in the index.
3. **Settled before use.** The snapshot step runs a plumbd from the checkout on the copy, opens every page once and
   waits for a minute without indexing. Without it the first document open marks the document seen, which on a
   just-started plumbd turns into a full cold run (see Findings in the README), and the answers change mid-run.
4. **Whole answers, hashed.** Each op's answer is every call's result (every page) with members sorted; only
   `last_indexed_at` (the wall-clock time plumbd's last job ended) is dropped. Errors are part of the answer.
   Idle answers are compared; loaded answers are recorded but not compared (the index is between two states).
   An op whose idle rounds disagree is UNSTABLE and fails the compare, because nothing can be proved from it.
5. **Its own Go module** (`tools/perf/readbench`, module `plumb.app/tools/perf/readbench`): it cannot import the
   backend's internal packages, so it speaks the protocol as plain JSON-RPC over the WebSocket, like the app.
   Its only dependency is the WebSocket library the backend already uses (same version).
6. **Timing never fails.** Numbers are recorded with the machine load; only a changed answer, or a call with no
   answer in 2 minutes (a hang), fails a run.

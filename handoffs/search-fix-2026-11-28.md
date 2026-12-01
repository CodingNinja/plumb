# Search and indexing fixes, 2026-11-28 (session markdown-doc-app-83)

The PO reported Plumb MCP search broken in fish-mfd (the greenfield project on the installed /Applications/Plumb.app).
Found with the help of the fish-mfd-a6 session's exact failing calls. Everything below is on master; the PO
reinstalls with `make install`.

## Landed on master

| Commit | What | Tests |
|---|---|---|
| 96cf8118 | **Search failed** ("the service could not answer", SQLITE_CORRUPT_VTAB). Re-extracting or dropping a content cascaded `sections` → `section_text` deletes past the external-content FTS5 table `fts_sections`; `snippet()` on an orphan failed the query. Index migration `0010_section_text_fts_sync`: AFTER DELETE trigger on `section_text` + one-time `rebuild` + stale `fts_paths` cleanup. `sectionHits` also skips orphans. Details: decisions/search-fts-orphans.md. | Contract test `ReextractForgetsOldText` (fails on old code with the same error); verified on a snapshot of the real fish-mfd index |
| 96cf8118 | **plumbd logs to a file**: `~/Library/Logs/Plumb/plumbd.log` (default data dir on macOS), else `<data>/logs/plumbd.log`; `-log-file` / `PLUMB_LOG_FILE`. Under launchd (stderr = /dev/null) fd 1 and 2 are pointed at the file so panics land there; otherwise tee to stderr + file. Rotates to `.1` past 10 MB at start. `backend/cmd/plumbd/logfile*.go`. | plumbd tests pass; seen working in the reinstalled app |
| bf4b4f27 | **tripwires failed on empty files**: `Contents.Symbols` returned not found for git's empty blob (e69de29…), failing tripwires and skipping findings/suppress/attention/capsules. Not found now means "no symbols". | derive tests pass; no dedicated test yet |
| 15576a8c | **Settings change lost its re-index on a full queue**: `UpdateSettings` stored the change but dropped the re-index (`ErrQueueFull`). Now `reindexWhenRoom` waits for room (like `liveWatcher.enqueue`); changes made meanwhile join it. | settings tests pass; **no dedicated test yet (PO: tests later)** |
| 3c108770 | **Popover said "Indexing… / Nothing has been logged yet"**: only whole-index runs wrote activity lines. Each small run now writes one plain line (`runText` in activity_copy.go: "Updating after files changed", "Checking branches and worktrees", …); repeats collapse. | activity tests updated + pass |

Full `go test ./internal/daemon` (33 min under load ~90): all pass except `TestAIFeedQueuesChangedDocs`
("queued jobs = 6, want 5"), which **fails identically on the commit before these changes**: pre-existing, from
`m89-01: ai-queue`, not caused here.

## Why fish-mfd looked "stuck indexing"

Not stuck: the default `index.worktrees = recent` (max 8; the PO raised it to 10) derives every worktree as its own
snapshot. fish-mfd has 8 worktrees with agents editing all of them and committing every few minutes, so work arrives
faster than it drains, and the machine ran at load 30–95 from other sessions' Go tests and Xcode builds (plumbd was
not in the top CPU list). First useful took 80 s for 37 commits / 118 docs (PERF-WARN, budget 3 s): load, per the
"timing checks only warn" rule; not investigated. Suggest the PO set fish-mfd worktrees to **Current**.

## Not done (next owner)

1. Tests for bf4b4f27 (empty-blob symbols) and 15576a8c (settings re-index waits; changes join; runtime close ends it).
2. Progress bar barely moves during small runs (they report no done/total counts). Mac + daemon work.
3. `TestAIFeedQueuesChangedDocs` pre-existing failure (AI queue owner).
   Done, verified 2026-11-28 by the finish audit (C11): 721b55d4 (nd-01) updated ai_feed_test.go; the test passes.
4. fish-mfd-a6 report: a line in `docs/index.md` saying "superseded by ADR-0025" beside a link to ADR-0010 made Plumb
   mark `docs/index.md` itself as superseded (`plumb authoritative docs/index.md`). Not investigated.
5. Background derive is also refused on a full queue ("background derive not queued"); it is retried after the next
   job finishes, so not lost, but worth a look alongside 2.
6. Leftover test plumbd pid 74052 (scratch data, socket /tmp/p83/s.sock, dir already removed) may still be running:
   the auto-mode classifier blocked killing it. Harmless; `kill 74052`.

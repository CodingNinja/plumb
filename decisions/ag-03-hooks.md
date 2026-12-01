# ag-03: hooks, spool ingestion and session receipts (MVP)

## Decisions

1. **One index name: `run/briefing/index.json`.** The spec says `roots.json` in 8.3 and `index.json` in 12.7; the datadir
   package, m5-28 and the 12.7 table say `index.json`, so the hook now reads that. The briefing engine
   (`eng_briefing.go`) rewrites the repository's entries after every briefing file it writes
   (`datadir.ReplaceRepoIndex`, other repositories' entries kept): every worktree root (realpath) maps to the briefing of
   its own snapshot, else to the default snapshot's (merged and clean worktrees have no snapshot of their own).
2. **Briefing content** (in `eng_briefing.go`, because `engines/briefing` belongs to lead-84): paths under `testdata`,
   `fixtures`, `fixtures-demo`, `.worktrees`, `node_modules`, `vendor` and similar are left out of files, documents and
   systems; decisions are listed newest first by the committer time of their newest revision (then later path); the repo
   name is set; one fixed hint line after the header names the Plumb tools. Total stays under the 300-token cap plus the
   hint (about 1.4 KB at most).
3. **Spool lines are compact events written by the hook**, not Claude Code's raw event: `tool_response` of a Read holds the
   file text and would blow the 64 KB line limit. Fields: session, event, cwd, tool, absolute path, change
   (`read|created|modified`), git blob id (sha1, files up to 256 KB), read offset/limit, HEAD (SessionStart/SessionEnd, read
   from `.git` files, never by running git). `Write` is `created` only when `tool_response.type == "create"`
   (**not verified** against the current Claude Code reference, whose page the check could not read to that depth; if the field
   is absent the file is recorded as modified).
4. **Where the rows go.** `agent_sessions` exists only in the ledger (not activity.sqlite), so sessions go there
   (`detection = hooked`, via raw SQL on the ledger lane, which also feeds L2's session attribution); `session_file_touches`
   go to activity.sqlite. Offsets are `activity_meta` rows `spool_offset:<file>`; no schema change. Both writes are upserts
   (earliest first time, latest last time), and the offset moves in the same unit as the touches, so a replay is harmless.
   A session with no event for an hour is ended at its last event (`end_reason = quiet`); any later event reopens it.
5. **Receipts: new op `agents.sessions`** (params repo_id, repo_path, session_id, limit; result `AgentSessionReceipt[]`),
   not an extension of the Today receipt or the `agents.activity` topic (those carry doc-level change facts the hook data
   cannot fill yet; ag-04 maps between them). The daemon ingests the spool before it answers. For an ended session the
   receipt is computed once and stored in `agent_sessions.receipt`.
6. **"Docs to update"** = documents in the **direct** impact tier (query.Impact over the session's written non-document files,
   on the session's worktree snapshot, else the default) that the session did not write, minus decisions, session notes,
   changelogs and meeting notes. Direct only, to keep the reminder short and credible; structural hits can be added later.
   `impact_checked = false` when the index could not answer (not registered, no snapshot, error): that is not "nothing to
   update", and the Stop hook prints nothing then.
7. **Stop line**: `{"systemMessage":"Plumb: 2 docs may need updating: a.md, b.md"}` (up to three names, then "and N more"),
   never blocks, 1.5 s call inside the 2 s hook timeout, paths limited to `[A-Za-z0-9._/-]` (terminal-safe), and the same
   line is shown once per change (marker file under `run/hook-stop/`, removed at SessionEnd). Whether Claude Code displays
   `systemMessage` for a Stop hook is **not verified** (docs name it a universal field).
8. **Install**: `.claude/settings.json` (committed) with SessionStart, PostToolUse (`Read|Write|Edit|MultiEdit|NotebookEdit`),
   Stop and SessionEnd, command `PLUMB_DATA_DIR=$HOME/.plumb-dogfood/data $HOME/.plumb-dogfood/bin/plumb-hook`,
   `"timeout": 2` (seconds, confirmed by the docs). A missing binary makes Claude Code show a non-blocking hook error per
   call until `make dogfood-up` has built it (it now builds `plumb-hook` too).

## Revisit if

- PostToolUse payloads differ from the lenient parsing (check one spool line from a real session).
- Direct-tier docs are too noisy or too quiet for our own repo (many handoffs/plans name source paths): tune
  `notUpdateIntents` or require a minimum rank.
- `PreToolUse` duplicate guard returns (v1.1): the hook still has its path; unchanged.

# sr-01: importing a Claude Code transcript

Date: 2026-11-28 · Ticket: sr-01 · APP_DESIGN 4.5.22, 9.6, 13.4

1. **Turn n = position in the timeline, one turn per kept line** (user prompt, assistant message or tool call, tool
   result, compaction, instruction load, unknown kind kept as opaque). This is what the as-01 demo serves (the
   fixture is 62 turns, turn n = jsonl line n), so the real daemon and the demo agree for the UI. The APP_DESIGN
   mock ("41 turns", "t6 Read") and Fixtures expectations.json count assistant messages only; every expectation
   also carries `jsonl_line`, which equals our n for the fixture. `transcript_events.idx` = n; `context_reads.event_idx`
   is the n of the Read call.
2. **Known bookkeeping lines are skipped, not stored as opaque** (queue-operation, data-flow-records, api-request*,
   file-history-*, attachments other than instructions, system lines other than compact_boundary, thinking-only
   assistant lines, isMeta lines, sub-agent side chains). A real session file on this Mac has ~2,400 such lines
   against ~310 conversation turns; storing them would bury the timeline. Only kinds the adapter does not know
   become opaque rows (spec: "unknown event types are kept as opaque rows").
3. **Revision at read time** = the last commit on the session's branch (HEAD when the branch is gone) at or before
   the turn's time that changed the file (`git log <tip> -- <path>`, first commit with committer time <= turn time,
   which is `git rev-list -1 --before=<t> <branch> -- <path>`), and the file's blob there. Per path, not per
   repository commit: the fixture expects 8a6bcf3 (the commit that last changed FIRMWARE_INVENTORY.md), not
   fe5d381 (the newest commit before the read). One git process per distinct path. A hooked session's Read hook
   OID (session_file_touches, same session id) wins when every read of that file in the session saw the same
   content (`hook_oid`). Outside the repository, uncommitted then, or no time: `working_tree_unknown`.
4. **Same content = already imported**, per repository: the transcript id is derived from (repo, content sha256),
   so a second import reads the hash only and answers the earlier transcript with its counts.
5. **Secrets (13.4)**: one Redactor per transcript; the same secret gets the same `⟦REDACTED:<rule>#n⟧` everywhere,
   and `redactions` counts different secrets (a key pasted twice is one secret found). It covers turn text, tool
   paths, the session folder and, with Keep a copy, every line of the kept copy (which stays valid JSON). The
   scanner lives in internal/transcripts until a second user needs it.
6. **Keep a copy** writes the redacted file to `<data dir>/transcripts/<id>.jsonl` (0600), through
   store/records/activity (only internal/store may write files). Without it only the rows and the source path are
   stored.
7. **Discovery** lists `<CLAUDE_CONFIG_DIR or ~/.claude>/projects/<folder>/` for the repository's folder and its
   worktrees, where `<folder>` is the path with every non-letter/digit replaced by '-' (Claude Code's own rule; the
   card's "/ replaced by -" is the common case). It reads directory entries only, newest first, at most 20, and
   only while `agents.discover_transcripts` is on. "Imported" = imported from that path and not changed since.

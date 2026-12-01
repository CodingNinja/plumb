# fp-01: plumb-hook records events only for repositories Plumb was told about

The user-wide Claude Code hook runs in every project on the Mac. Before fp-01 it spooled every event it was given,
so the spool held file paths from projects the person never added to Plumb (audit-dogfood.md 1.1). This is a privacy
bug, and these are the choices made to fix it.

## Decisions

1. **The daemon publishes the list; the hook only reads it.** plumbd writes `<data>/run/repos.json`, a JSON array of
   the realpath of every registered repository root and every worktree root its index knows (the same roots the spool
   ingester matches, `spoolRoots`: no git is run). Sorted, without duplicates, mode 0600, written to a temporary name
   and renamed (`datadir.WriteRepos`). It is rewritten only when the list changes. The hook reads one small file
   (capped at 1 MiB) and never opens a database, so its import graph stays as small as before.
2. **When it is written.** Synchronously in `startSpool` (so the list is current before `daemon.Open` returns), then
   at the start of every spool pass (every `spoolInterval`, 5 s). No edit of runtime.go was needed.
3. **The rule in the hook.** `hook.Registered(dataDir, cwd)`: realpath(cwd) (or the cleaned path when the folder no
   longer exists) must equal, or lie below, one listed root, by whole path elements (`within`; `/x/app2` is not inside
   `/x/app`). A relative or empty cwd never counts. It gates every spooled event: SessionStart, PostToolUse (both file
   tools and MCP calls), SessionEnd, the PreToolUse fallback, and any other event name.
4. **No list means record nothing (privacy first).** A missing, unreadable, oversized or malformed `repos.json` means
   the daemon has not said which folders count, so the hook spools nothing. An empty list (`[]`, nothing registered)
   has the same effect.
5. **What still happens in an unregistered folder.** The SessionStart briefing prints exactly as before (it has its own
   index, `run/briefing/index.json`, which only ever lists registered worktrees). The Stop hook's one daemon call and
   the PreToolUse request still run: neither writes anything on disk for that folder, and the daemon only answers
   about repositories it knows. Every path still exits 0.
6. **The list is kept when the daemon stops.** The spool exists for the time the app is closed, so `repos.json` stays
   on disk and the hook keeps recording registered repositories while plumbd is not running.

## Known limits

- **One spool interval of lag.** A repository added (or a worktree created) in the last `spoolInterval` is not
  recorded until the next write, at most about 5 s later; a repository removed is still recorded for up to the same
  time. The daemon-side ingester already drops lines outside every registered root, so a late line is not stored.
- **A worktree the index has not seen yet** (created while the repository's watcher has not reconciled) is listed only
  after the index learns it. Its events are dropped until then.
- **Case.** The comparison is byte-exact after realpath. On a case-insensitive volume, a cwd typed in a different case
  from the registered path is not matched; Claude Code reports the real case, so this has not been seen.
- **The cwd decides, not the file.** A session started in a registered repository that reads a file outside it still
  records that path (the cwd is registered). Filtering by file path is the daemon's job when it ingests.
- **Existing spool lines are not purged.** What the installed spool already holds is the PO's decision (not in scope).

# as-05: inferred agent sessions

APP_DESIGN §12.8 lists the signals and weights; this records the choices the spec leaves open.

## Engine (backend/internal/engines/sessioninfer, pure)
- Signals and weights as §12.8: a commit naming the agent (Claude trailers/marker and AgentSignatures.json, i.e. the
  L1 attribution already on `commits.agent_kind`) 0.9; branch prefix `claude/ codex/ cursor/ copilot/` 0.4; at least
  8 distinct files saved within 60 s 0.5; agent-style Markdown names 0.3. The Codex/Cursor/Copilot trailer row and
  the Claude row are one signal: both come from the same L1 attribution and have the same weight.
- Each signal counts once per stretch of work; they combine as 1 − Π(1 − wᵢ), rounded to two decimals; ≥ 0.6 opens a
  session. So a trailer alone opens one (0.9); branch + burst (0.7) and burst + notes (0.65) do; branch + notes
  (0.58) and any single weaker signal do not.
- Segmentation: all events of a repository in time order, split where two events are more than 15 minutes apart
  (exactly 15 minutes still joins).
- "Burst of agent-style names" = at least 2 new Markdown files named `*_ANALYSIS.md`, `*_SUMMARY.md` or
  `IMPLEMENTATION_*.md` (capitals, as agents write them) in the stretch. One such file is not a burst.
- Hooked and MCP sessions win: any event whose time falls inside their window (inclusive; a running session's
  window is open-ended) is dropped before scoring, so it can neither form nor strengthen an inferred session.
- Agent: the agent most commits name; else the branch prefix's agent; else `unknown` ("a coding agent").
- Reason, in plain words, strongest sign first, ending "No agent reported it to Plumb, so this is a best guess."
  Example: "Plumb thinks Claude Code did this work: a commit says it was made with Claude Code and the work is on the
  branch claude/fix-trim, a name Claude Code gives its branches. No agent reported it to Plumb, so this is a best
  guess."
- Left out (need the Mac app): "user input idle ≥ 30 s" (the burst is scored without it) and "agent GUI frontmost".

## Daemon (backend/internal/daemon/agents_inferred.go)
- Inputs, last 7 days: reachable commits from the index (newest 2000) with `commit_files`; save times (mtime) of
  each working copy's changed and new files (`git status` through the repo Source) and of files the commits changed.
  A committed file's save time counts only when it is not after its last commit, so a checkout or clone (which
  rewrites files after their commits) does not look like a burst. Save times in the future (a wrong clock) are
  ignored.
- Branch of a commit: the default branch for what it reaches; an agent-named branch for what only that branch
  reaches; else the branch of a working copy whose head reaches it. A merged agent branch's commits are on the
  default branch and lose the branch signal (their trailers usually carry them).
- Rows: `agent_sessions` with id `inf_<uuidv7>`, detection `inferred`, `confidence`, `detection_rule` = the plain
  reason (the receipt's `detection_reason`), heads from the first commit's parent to the last commit, ended (reason
  `quiet`) once 15 minutes pass with nothing new. Its files go to `session_file_touches` (created/modified) so the
  receipt lists them.
- A later pass updates the stored session it overlaps (keeping the id and, when nothing changed, the stored receipt)
  instead of adding a second one. A stored inferred session a hooked or MCP session now covers is deleted; one a pass
  simply no longer sees is kept, so an index being rebuilt loses nothing.
- When: the spool loop runs a pass on start and then about once a minute, before the documentation gate, so ended
  inferred sessions get a gate too.

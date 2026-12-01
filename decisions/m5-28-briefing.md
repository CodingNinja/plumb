# m5-28: deterministic briefing and the briefing-file writer

Context: stratum 0 of the briefing and the SessionStart file (APP_DESIGN §11.8, §12.7, §8.6 S7).

Decision:
- engines/briefing is pure: Brief(Input) -> Briefing (JSON) and SessionStart(Briefing) -> text, at most 300 tokens (estimated ceil(bytes/4)); lines are added in priority order and the first that overflows ends the text; the "+N docs with unusual names" line is kept whenever it fits. Paths pass sanitize.Valid; repository name and snapshot go through sanitize.Name.
- internal/datadir writes run/briefing/<repo>@<snapshot>.txt and run/briefing/index.json (the card's name; the spec text says roots.json) through os.Root on the data directory, temp file + rename, 0600/0700. Names are plain tokens; index entries are {worktree root -> file name}.
- The adapter (eng_briefing.go) stores the JSON in briefings(deterministic) and publishes the file for the snapshot token "<kind>-<12 hex of sha256(name)>". It does not call UpdateIndex: it does not know worktree roots; the app/M8 calls datadir.UpdateIndex.
- Agent-file problems = candidates of the instructions.* rules on the agent file (declared as Reads, so the engine runs after instrules).

Why: keeps L2 purity and the one-generation-ahead publish rule; no migration.
Revisit if: the hook needs more than the longest-prefix lookup, or the repo display name becomes available to engines (RepoName is empty now, so the text says "this repository").

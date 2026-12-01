# m2-02: read-only subcommand allowlist in the runner

Context: the runner is the one chokepoint for git calls; the §10.2 "Never" list was enforced only by caller discipline.
Decision: `GitReadOnlyPolicy` (Runner/) allows a fixed set of read-only subcommands (plus read forms of config, worktree list, stash list/show, fsmonitor--daemon status). Anything else throws `GitCommandRefused` before a process starts.
Why: never-break rule 3 should hold even when a future caller is wrong.
Revisit if: a milestone needs a new read-only subcommand (add it to the set with a test); the allowlist may then move into GitInvocation.

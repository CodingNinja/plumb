# fp-27d: derived tables fall back to the default copy when the working copy has none

Subsystems (and doc scores) are derived for the default branch's snapshot. A working copy (the main checkout's
worktree snapshot or a linked worktree with edits) only differs from it by its edits, so a read tool that finds no
rows of that table for the copy's own snapshot reads the default branch's snapshot instead. The answer's envelope
still names the copy the agent is in.

- The rule is "the copy has no rows in that table", not "the lookup missed": a copy with its own rows keeps them,
  and an unknown subsystem is still an error (no silent wrong answer).
- One helper set in service/knowledge/stores.go: defaultSnapshotOf, derivedKey, subsystemKey. get_context's
  existing fallback (on a capsule miss) now resolves the default snapshot through defaultSnapshotOf.

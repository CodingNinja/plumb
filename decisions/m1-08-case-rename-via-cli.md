### m1-08-case-rename-via-cli · 2026-11-13 · M1 · caseOnlyRename is finished with the git CLI, not the timeline
Context: on a case-insensitive volume (APFS) `git init` sets `core.ignorecase=true`, and `git fast-import` then treats `readme.md` and `README.md` as one path. A planned `rename("readme.md", to: "README.md")` therefore produced an empty commit and the tree kept `readme.md`.
Decision: the caseOnlyRename scenario plans only the first three commits. After import it runs `git mv readme.md README.md` and two more commits through the CLI, with dates a fixed number of hours after the last planned commit.
Why: Core (m1-01) is out of scope for this task, and `git mv` handles case-only renames on both kinds of volume. The result is the same history on any machine.
Revisit if: Core's `initRepository` sets `core.ignorecase=false` before the import; then the rename can be planned again.

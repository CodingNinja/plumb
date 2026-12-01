### m2-02-fix-line-quoting · 2026-11-13 · M2 · safe.directory fix line quotes the path only when needed
Context: §4.5.1 shows `git config --global --add safe.directory <path>`; git 2.40.1 prints the path unquoted, which breaks when pasted for a path with spaces or quotes.
Decision: `GitFailure.safeDirectoryFixLine` prints the path bare when it uses only `[A-Za-z0-9/._-+@%:,=]`, and otherwise in single quotes with `'\''` for embedded quotes. The path itself is taken from the `fatal: detected dubious ownership in repository at '` line up to that line's last quote.
Why: The line matches git's own for ordinary paths and is still safe to paste for any path.
Revisit if: a newer git quotes or escapes the path in the fatal line.

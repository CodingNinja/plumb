# m2-go-09: history package shape (port of Swift m2-07)

Context: the Go core's `repo.Commit` carries no files and `repo.FileChange` no similarity score, and git work goes through `contract.Runner`.

Decision:
- `history.Walker` yields `Entry{Commit repo.Commit, Files []repo.FileChange}` as `iter.Seq2[Entry, error]`; `TreeDiffer` yields `repo.FileChange`. The pass structure, `--diff-merges=first-parent`, the missing-object retry, the partial-clone presence filter and the rule-2 attribution are those of decisions/m2-07-history-walk-shape.md unchanged.
- Rename similarity is parsed and validated but not kept (the Go `FileChange` has no field for it).
- Invalid UTF-8 in names, subjects and bodies becomes U+FFFD; a path that is not a valid `core.RepoPath` is a malformed record (`ErrMalformedRecord`) and ends the walk.
- `AgentKind` is the string "claude", `AgentRule` is "trailers" (constants in the package); `TrailersJSON` renders commits.trailers (sorted keys, empty string for none).
- Every revision list ends with `--` so an oid can never be read as a path. All commands run in lane P3.

Why: keeps the core types stable for other tasks; the walker reports what git says and the store decides what to keep.

Revisit if: the store needs the similarity score (add a field to `FileChange`), or refs outside branches/remotes/tags need walking.

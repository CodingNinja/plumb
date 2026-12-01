# m8a-03: choices in getDocument and decisionDocs

## Decision
- **Order of decisionDocs: by path** (the card), though the published schema text says "newest date first, then by
  path". The cursor is `g<snapshot generation>.o<offset>`: another generation answers cursor-expired (stale_snapshot).
  The schema comment cannot be edited here; the lead may fix the text or ask for date ordering.
- **Repository resolution** compares cleaned and symlink-resolved paths (a missing tail is resolved at its nearest
  existing parent). Candidates: each repository's root and each non-evicted worktree snapshot name. The main root
  answers with the working-tree scope (fallback: default snapshot), a linked worktree with its worktree snapshot.
  `Envelope.head` is the first 7 characters of the snapshot tip (the spec's example).
- **A path argument that is absolute** implies its own repository when repo_path is absent (§12.2 step 1).
- **Outline pruning** drops the deepest heading level until the estimate (anchor + heading + 40 bytes per entry)
  fits; with one level left it keeps the first entries that fit (at least one). There is no field to say "N more".
- **Status words** come from front matter `status`, a trailing `(WORD)` or `Status: WORD` in the first heading, or a
  `Status: WORD` line of first_paragraph. A Nygard `## Status` section with the word on its own line is not read
  (it would need the blob per document); revisit with the engines.
- **Dates** need to be real calendar dates (YYYY-MM-DD parsed); first_seen is the document record's creation time
  (git), else the untracked-file first-seen time.

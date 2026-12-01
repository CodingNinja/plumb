# an-05: a re-added repository gets its old id back

**Decision.** Removing a repository keeps a tombstone of its identity in a new ledger table,
`removed_repositories` (additive migration `0002_removed_repositories`, schema version 2). Adding a folder
again reuses the tombstone's id, so every judgment the ledger keeps under that `repo_id` (verifications,
refutations, finding states, overrides, aliases, renames, watches) is attached again.

- **Match:** same org, then the stored root path equals the new root (through symlinks); failing that, the
  tombstone's locator (bookmark or file id) now resolves to the new root (the folder was moved while removed).
  Most recently removed wins. A tombstone whose locator cannot be resolved is skipped, never an error.
- **What comes back:** the id only. Name, path and locator come from the folder as it is now; `added_at` and the
  quiet-start week start again (it is a fresh registration and a fresh index). Settings do not come back: Remove
  already said they go with the row.
- **Where:** the store writes the tombstone inside `DeleteRepository` (same unit as the delete and its feed
  row) and clears it inside `InsertRepository` when the id is live again. The registry reads tombstones through
  an optional interface, `registry.RemovedLister`, implemented by `*records/ledger.Ledger`, so the shared
  `store.LedgerStore` contract did not change (seam: a store without tombstones keeps the old behaviour).
- **No `removed_at` column:** the ledger store has no clock (S14 forbids SQL time), so recency is the row order
  (`INSERT OR REPLACE` gives a re-removed id a new rowid). Add a time when an "undo remove" list needs one.

**Why not keep the repositories row with `removed_at`:** every reader of `repositories` (listing, feed,
open-at-start) would need a filter; a separate table leaves them untouched.

**Limit (plain folders):** a plain folder's documents have provisional ids minted from the time they were first
seen (`core.ProvisionalDocUID`), so after a re-add they get new document ids and per-document judgments do not
show again unless the reattach engine matches them. Git repositories' committed documents have ids from their
origin commit and path, which survive the re-add (tested end to end).

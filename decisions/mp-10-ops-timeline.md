# mp-10: how timeline.list and repo.changes read the index

**Context.** The Timeline (APP_DESIGN 4.5.12) lists commits that touch documents with their document changes, and the working tree on top. Agent sessions and change reports are M5/M8.

**Decisions.**

1. **Commits.** Pages walk `IndexReader.Commits` (newest first) and keep commits with `TouchesKnowledge` and at least one mapped document change. Each store read asks for just the entries still missing, so the cursor is a store cursor right after the last commit read; a page reads at most 500 commits (S10) and returns what it has with a cursor.
2. **Path to doc_uid.** A commit's knowledge files map to documents through the documents' revisions (a revision names the commit, path and change, so a reused path maps to the right document). Revisions follow the default history, so a commit on another branch (for example the branch merged later) has none: then the one document that ever had the path stands for the file, with git's change letter. A rename that git lists as an added and a deleted file is one `renamed` change with `renamed_from`; a restored document is `added`.
3. **Working tree.** First on the first page when the active worktree's snapshot has knowledge rows that are `modified` or `untracked`, or tombstones that `git status` lists (a tombstone also stands for a deletion the worktree's branch committed against the default, which is not uncommitted). Entry id `working_tree`, `at` the snapshot's index time. It counts toward the limit; with limit 1 the page holds only it and the cursor continues with the commits.
4. **Document filter.** `doc_uid` pages the document's revisions (one entry per reachable commit, one change) and puts the working-tree entry first when that document has uncommitted changes.
5. **repo.changes.** Snapshot is the first page of timeline.list. A feed `commit` row becomes `timeline.entry.added` (kind `commit`) once all its knowledge files map to a document; until then it waits (at most 256 commits, 50 retries each) and is retried on later document changes, because the commit row can land before the document records. A change of the active worktree's snapshot rows sends the `working_tree` entry again (same id, so a client replaces it) when its documents changed; an empty `docs` list says the working tree is clean again. Events are at-least-once (a re-upserted commit sends again).
6. **Kind stays open.** Only `commit` and `working_tree` are produced; clients render other kinds generically (S53, S54).

**Revisit if** revisions gain a per-commit lookup (the path mapping could drop the document scan), or commit rows are written after document rows (the waiting list can go).

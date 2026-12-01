# dg-02: a watch hit counts only for text added after the decision

Builds on dw-01 / dw-02 (decisions/dw-01-watches.md, decisions/dw-02-watches-ui.md). Today a watch hit counts anywhere
in the watched text, so a word that was already there when the decision was made (and that the decision knew about)
raises a false alarm. Now a hit counts only when its matching line was added after the decision.

## Data used (all already in the index; no new table, no git blame)
- **Decision date** = the earliest, over the decision's rows, of `decisions.decided_time`, else the committer time of
  `decided_commit_oid`, else the committer time of the decision document's origin commit
  (`documents.origin_commit_id` of `source_doc_id`: the commit that added the decision). A date at exactly midnight UTC
  is a day without a time: the whole day counts as the decision's (text written that day was part of making it).
- **File history** = `commit_files` rows of the hit's path (index `commit_files_path(path, commit_id)`, joined to
  `commits` for the time). One query for the changes after the decision (oldest first, at most 4,096) and one for the
  newest change at or before it. The version at the decision date is the old blob of the first change after it (a
  rename's old blob covers a rename), else the blob of the last change before it; an add after it means the file did
  not exist then. Works the same for documents and for code (m89-09's import/dependency/path hits), which is why
  commit_files is used rather than `revisions` (documents only).
- **Blobs** through `Env.Extractor.Bytes` (the run's reExtractor: one `git cat-file --batch`, no process per commit).
- Blame was the fallback in the brief; it is not needed (commit_files already names every version of the path), so
  no blame call is made.

## Rule
- A document hit: among the lines of the current text that contain the watched word, the first one whose trimmed
  text is not a line of the version at the decision date is the hit (its line and excerpt replace the first match's).
  None: every mention was already there, so it is not a hit.
- An import or dependency hit (code): the hit line counts unless a line of the version at the decision date contains
  its excerpt. A path hit ("a file that matches turns up"): counts unless the file existed at the decision date.
- When it was added: a binary search over the versions after the decision date for the first that has the line
  (at most 13 blob reads; history over 4,096 changes since the decision says "after this decision" with no date).
  In none of the committed versions: it is in changes not committed yet.

## Cost on a huge repository (not measured)
- Per hit: two indexed queries (rows for one path; a path with 50k changes reads 50k index rows) and at most
  1 + 13 blob reads. Hits are already capped (20 per watch, 50 per decision).
- Per pass bounds: 64 MiB of blob bytes and 4,000 hits checked; past them a hit is "not checked yet" (shown, counted).
- Answers are remembered across passes (`derive.WatchHistory`, one per index database like integrity's
  SymbolHistory, 20,000 entries): keyed by path, pattern, line, decision date, newest change and current content, so a
  pass at a new tip with unchanged files reads no blob. No per-commit work, no history walk, nothing on the UI path.

## States shown (TripwireHit.since, additive protocol field, open string; added_at date-time)
- `after`: "Added on 3 Nov, after this decision" (no date known: "Added after this decision").
- `uncommitted`: "Added in changes not committed yet, after this decision".
- `unchecked`: "Not checked against the decision date yet": the history is still being read (no refs yet), the
  clone is shallow and stops after the decision date, or the per-pass bound was reached. Counted, never dropped.
- `undated`: "Plumb doesn't know when this decision was made, so this counts wherever it appears."
- absent (a finding written before this change): no line shown, counted as before.
A mention that was there before the decision is not a hit, so it is neither counted nor shown (the point of the rule).

## Choices (convention, not asked)
- Line-level comparison, like `git blame`: an edited line counts as new text, a moved line does not. Whitespace at the
  ends of a line is ignored.
- Order by committer time, not first-parent: merges of old side branches may date a line by its branch commit, which
  is what blame does too.
- Engine version 4 to 5 (m89-09's version 4 when merged; else 3 to 4) so every snapshot is checked again.

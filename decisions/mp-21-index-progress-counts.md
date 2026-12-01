# mp-21: real indexing progress

## Context
PO 2026-11-26: indexing a 2,147-note folder showed no progress. mp-04 published only a start (0/0) and an idle event.

## Decision
- The pipeline reports `Progress{Phase, Done, Total}` through `Deps.Progress` (indexer/pipeline/progress.go): at phase
  boundaries and each time a content batch commits. Phases are protocol IndexPhase values: `identify` (git ingest,
  snapshots, documents pass; no count), `parse` (reading files; counted), `derive` (links, L1, reattach, L2; no count).
  The units are files: Total is the number of files the tier's match selects (counted from the index before the pass),
  Done is the number the content pass has handed to a batch (the scope's Match is counted, and every batch commit
  reports). That includes files a re-run skips as already extracted, so a re-index counts as honestly as a cold one.
- Each tier counts for itself (knowledge files, other files, each source tier), so a progressive cold run shows
  "412 of 2,300" three or more times, then "Indexing..." through derive. Symbol tiers (mp-23) count their own files.
- The daemon keeps the latest report in `Status` (Phase, Done, Total), so the `index.progress` topic snapshot and the
  repository summary carry the current counts for a client that connects mid-index. It publishes an `index.progress`
  event at most every 250 ms (`progressGate`), and at once on a phase change or when a job starts. The held-back report
  is in the status; the next event or the next phase carries it. Reports after the job ended are dropped.
- Derive has no count: the runner reports per snapshot, and the honest unit (engines done) would read "3 of 12 files".
  The footer shows "Indexing..." (indeterminate bar) with the phase in plain words ("Linking and scoring").
- Mac footer (finding-cards.md plain words): "Indexing 412 of 2,300 files", a second line with the phase ("Finding
  documents", "Reading files", "Linking and scoring", "Finishing up"), a determinate bar; "Indexing..." with an
  indeterminate bar while the total is 0 (unknown), never 0 of 0. A total of 0 is "unknown", also in All
  repositories when one of several runs has none. Static caption, never an animated count (APP_DESIGN 1368).

## Why
Counts must be units actually processed, the event rate bounded (S10), and no timing assertion. Counting through
the existing scope `Match` and `OnBatch` keeps the content package unchanged, and the pipeline seam is one callback.

## Revisit if
The derive runner gains a per-engine or per-snapshot callback (then derive can carry a count and the footer a bar there),
or the first scan's stage 1 changes shape (lead-86): its tiers must call `trackTier` the way `ingestTier` does.

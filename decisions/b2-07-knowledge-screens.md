# b2-07: the designed Systems, Decisions and Ideas screens (and the visibility-view fix)

## Context
b2-11 shipped plain tables for Systems, Decisions and Ideas on three list ops. This task is the designed pair per
APP_DESIGN 4.5.4 to 4.5.7: a list on the left, the selected row's page on the right. It also fixes lead-87: the
`decisions_visible` and `ideas_visible` views joined `snapshot_documents` only, so a decision or idea whose source is a
code comment (a `DECISION:` or TODO comment, source content = a source file) was never visible in any snapshot.

## Decisions

### 1. Schema epoch 2 to 3 (the PO's index rebuilds)
- The two views live in `0001_init` (`backend/internal/store/schema/index/index.sql`, marked `-- DEVIATION (b2-07 ...)`).
  The repo's way to change a derived structure that migrations do not patch is the epoch: `index.Epoch` 2 became 3.
  A different `meta.schema_epoch` makes `files.IndexFile.openCurrent` open the old file read-only and rebuild into
  `index.sqlite.building`, then swap (section 9.1). No migration step was added: 0001 is never edited for released
  schemas, but the index is derived and pre-release, so the rebuild is the intended path.
- Consequence for the PO's try-real data dir: its next daemon start sees epoch 2, rebuilds every repository's index
  from scratch (a full index run per repository), and only then shows source-comment decisions and ideas.
- The views now have four arms: documents through `snapshot_documents` (as before); the snapshot's own non-tombstone
  `snapshot_files` rows joined to `contents` by oid (source files); for an overlay, the base snapshot's non-tombstone
  files whose path the overlay does not name (depth is 1, as `EffectiveFiles` and the findings overlay read); and
  `knowledge_visibility` (commits, agents). A document sits in the first two arms, so the reader's `SELECT DISTINCT`
  (on the decision columns, without `snapshot_id`) deduplicates it. Test: `TestVisibleViewsCoverSourceFilesAndOverlays`
  (default, an overlay that changes a file, an overlay that deletes one).
- Not measured: the view's cost on a repository with hundreds of thousands of files (the filter `snapshot_id = ?` is
  pushed into each arm and `snapshot_files_oid` / `decisions_source_content` exist; no EXPLAIN or timing was run).

### 2. Protocol: two detail ops, a few fields on the list rows
- New (own entries after `ideas.list`, area `knowledge`): `systems.get` (a system with its documents, decisions and
  ideas) and `decisions.get` (a decision with its options, assumptions, what it replaced and what replaced it).
  Not served by the demo daemon, like the three list ops.
- Row fields added where a screen needs them: `DecisionRow.source_doc_uid`, `.subsystem_title`; `IdeaRow.source_doc_uid`,
  `.related_paths`, `.related_decision_title`, `.subsystem_title`. Titles are resolved by the daemon (a bounded read of
  the snapshot's systems, at most 2,000) so the client shows "Engine Trim", not a slug.
- `systems.get` documents are the system's `doc` members, direct tier first, then weight, then path, at most 200 of the
  first 1,000 members (the store lists them by id, not by closeness); decisions and ideas are those filed under the
  system's key, at most 200 each. The capsule is NOT served: the `ViewReader` is not on the daemon's index handle
  (`daemon/runtime_repo.go`, outside scope) and the PO's index has no capsule rows anyway. The page says so.
- `decisions.get` "what did this replace" scans at most 1,000 visible decisions for `superseded_by == key` (the store has
  no reverse read); "replaced by" follows `superseded_by` for at most 10 steps and stops at a loop.
- Status shown is the stored status (`decisions.status`), not `decision_effective` (the ledger's accepted
  registrations): the list ops of b2-11 read `Visible`, and the effective read is a separate store call. Left as is.

### 3. Mac screens (PlumbShell/Knowledge)
- Shape: `HSplitView`, list left (Systems: a sortable `Table`; Decisions and Ideas: a grouped `List`), page right.
  Documents' patterns are reused: host owns the model, library loading/failure states, `.id(scope)` in the window,
  documents open in the reader through `DocumentOpening` and the button is absent (not disabled) without one.
  PlumbDesign pieces: `DSPill` (every status word has a tooltip), `DSBasisMark`, `InspectorSection`, `Font.ds`/`Color.ds`.
- Decisions: group by system or by status, filter by status (Mail-style menus above the list). Ideas: grouped by status
  in the order "worth a second look first" (deferred, proposed, exploring, open questions, abandoned, rejected,
  implemented), filter by status and system. The list model reads the rest of a list itself (pages of 200, up to 5,000
  rows, `autoLoadLimit`), because grouping and filtering over half a list would be wrong; Findings keeps "Load more".
- The detail pane is fetched by key each time the selection (or an index run) changes, newest request wins
  (`KnowledgeDetailModel`). Ideas need no read of their own.
- Copy: plain words in `KnowledgeWords.swift` (Replaced, Reversed, Being explored, Planned, no code yet, ...) and
  `Knowledge.xcstrings`; no rule ids, no "ADR" on screen, no "supersedes" (it says Replaces / Replaced by).

## Not built, and the page says so (no hiding unbuilt features)
- Systems: the capsule, the freshness and validity line, source of truth, claims at risk, the Coverage map and the
  Attention sort, "Show implementation", Alignment, Connections, the "Why a system?" buttons (Rename, Merge, Split).
- Decisions: tripwires and Deja vu, "implemented in", the timeline, the branch badge, possible decisions in their own
  dashed group, the "source missing" strike.
- Ideas: "Copy as agent brief", abandoned-because-quiet inference (the status is shown as stored), revisit watching.

## Needs recording
No screenshot or snapshot test exists for these screens, so nothing was re-recorded. When snapshots for Systems,
Decisions and Ideas are added they need a first recording.

## Revisit if
The capsule reader is put on the index handle (a grant for `backend/internal/daemon/*`): add the capsule to
`systems.get`. `decision_effective` should drive the status word when ledger registrations matter.

# b2-27: Documents screen (cards, list, folders) — spec deltas and choices

Task: APP_DESIGN 4.5.8 "Documents (Knowledge Cards and List)", extended by the PO on 2026-11-27 with View as /
Group by / Sort by / Show summary (Mail and Finder conventions).

## Protocol
- `DocumentRow` gains two optional members: `words` (the content record's word count) and `summary` (the document's
  first paragraph as plain extracted text, at most 280 characters, cut at a word). Both come from the content record
  the list already loads for the title, so the cost is zero extra queries; no per-row work.
- `summary` is extracted text, never labelled AI (the AI summary is M9 and will be a separate member).
- NOT added (no cheap, bounded source): reference and source-file counts, and the systems a document belongs to.
  Both need graph / membership lookups per document. The cards omit them, the List has no Systems column, and
  grouping by System shows one group "Not assigned to a system" until a system column exists on the row.
  A Branch column is omitted too: a list is already one branch or scope, so the column would be constant.

## Views
- View as: Cards | List | Folders (segmented control in the toolbar, items in the View menu). Folders is a native
  `Table` with `children:` (disclosure triangles); every folder row shows how many documents sit under it.
  Folder expansion is the table's own and is not remembered (SwiftUI offers no binding for it).
- Group by: None, Kind (intent), Folder, System, Trust (authority), Freshness, Last changed, Author. Headers show
  counts and collapse; the collapsed set is remembered per window and per grouping. Grouping is disabled in Folders
  (the outline is the grouping). "Last changed" buckets: Not committed yet, Today, This week, This month, Older.
- Sort by: Title, Last changed, Kind, Trust, Freshness, Size, ascending or descending, from the menu or the List's
  column headers. Within a group, ties fall back to title, then path.
- Show summary: None / 1 line / 2 lines (Cards and List; default 2).
- List columns: Title, Path, Kind, Trust, Freshness, Validity*, Changed, Words*, Size*, Author (*hidden by default).
  The header's context menu shows and hides them, remembered per window. (SwiftUI's TableColumnBuilder takes at most
  ten columns, so the file-type column was dropped; it was always "markdown".)
- Persistence: `SceneStorage` per window for the options, the collapsed sections and the column choice (like Mail).
- Sorting, grouping and the folder outline are built in `DocumentsLayoutBuilder` on a background task and published
  to the model; no view body sorts, filters or groups. The folder outline is built once per change (O(n)), rendered
  lazily by the table.
- Cards use a PlumbShell `DocumentCard` built from PlumbDesign's public parts with the knowledge card's anatomy,
  because `KnowledgeCard`'s summary is fixed at three lines and "Show summary" needs 0 to 2. PlumbDesign was not
  edited (outside this task's scope). Reconcile later by giving `KnowledgeCard` a `summaryLines` parameter.

## Shortcuts: conflict, needs the PO
- The PO asked for ⌘1 ⌘2 ⌘3 (Finder's view-mode keys). ⌘1 to ⌘9 already open the sidebar rows
  (decisions/lead-23-shortcuts-follow-sidebar.md, PO 2026-11-25), so the three View as items use ⌥⌘1, ⌥⌘2, ⌥⌘3.
  ⌥⌘1 to ⌥⌘3 are also the reader's Rendered/Source/Changes, but only in the reader (context-enabled), so they never
  both apply. If the PO prefers ⌘1-⌘3 here, the sidebar rows must move.
- The menu items live in `DocumentsViewMenuItems` (View menu) and are not registry entries
  (`CommandRegistry`), so they do not appear in the Keyboard Shortcuts window yet.

## States
- Loading, first-index wait (`indexing` answers keep the screen on "Still reading this repository" with a count when
  the daemon sends one), empty, offline ("Plumb isn't responding", Retry), error, and a one-line status at the foot
  while the index runs or a reset is awaiting its snapshot.

## Open actions
- Open / Open in New Tab / Open in New Window, Return, ⌘↩ (tab), ⌥↩ (window), double-click: the same rule as links
  (`DocumentOpening.Placement`, "Open links in"). Show in Finder, Copy Path and Quick Look (Space, or the eye on a
  hovered card) exist only when the repository has a local root (`local_root`, S48).

## Revisit if
- The row gains system / references / branch data: add the Systems group and card meta.
- `KnowledgeCard` gets `summaryLines`: drop `DocumentCard`.

## Category lenses (PO direction, 2026-11-27)
- `Components/CategoryBar.swift` (PlumbShell): `CategoryBar(items, selection:)` with `CategoryItem(id, title, symbol, count?)`,
  and `ListHeader(title:subtitle:trailing:)` (large title, counts line, filter and more buttons at the trailing edge).
  System Liquid Glass buttons (`.glassProminent` selected, `.glass` others) in a `GlassEffectContainer`, capsule shape;
  the selected capsule shows symbol and title, the others the symbol only (tooltip + VoiceOver label "Decisions, 3 of 6",
  `isSelected` trait); Left/Right Arrow move the selection; a bar wider than its room scrolls sideways. Strings in
  `Resources/Components.xcstrings`. Reusable by Findings, Decisions, Ideas and Systems.
- Documents lenses: All, Specs and designs (architecture, specification, API reference, design proposal, policy, README,
  guide, generated reference, test docs), Decisions, Plans (plan, to-do), Agent files, Notes (investigation, research,
  session and meeting notes, changelog, anything not classified yet). A lens filters; it is not a grouping.
- Subtitle: "148 documents, 9 need attention" or "Decisions · 12 documents". "Needs attention" = freshness stale, or
  validity evidence broken or suspected inaccurate. The filter button holds "Needs attention" (a filter); the more
  button holds View as, Group by, Sort by, Show summary. The window toolbar keeps the View as segmented control.
- Shortcuts: lenses are ⌃⌥1 to ⌃⌥6 (View menu, Category). ⌘1-⌘6 are the sidebar rows (lead-23), ⌥⌘1-⌥⌘3 are View as,
  ⌃⌘1/⌃⌘2 are the lenses of the window; ⌃⌥ digits are unclaimed.

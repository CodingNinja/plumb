# qa-04: lists (right-click, ⌘C, Quick Look, drag-out)

## Rules chosen by convention (PO may overrule)
- **⌘C on a list copies a link** (Edit > Copy Link, the m7a-12 rule: the item is enabled only when a `CopyLinkTarget` is
  focused, so the system Copy keeps ⌘C for text). Each list publishes the selected row's `plumb://` link
  (`copiesLink(of:)` in `Library/RowCommands.swift`): Documents (document), Timeline (a document line), Findings
  (finding), Decisions (decision), Systems (system). Ideas have no link target, so ⌘C there is the system Copy of the title.
- **Space is Quick Look** on a document row (Documents cards and table, Timeline, Findings, Decisions, Ideas, Systems
  source of truth), via `.quickLookPreview`. Absent without a checkout on this Mac (never disabled).
- **Right-click menu order** (Finder's): Open, Open in New Tab, Open in New Window, then Quick Look, Show in Finder, then
  the copies (Copy Path, Copy Link, Copy for an AI Assistant). Show in Finder and Quick Look need the repository's
  `local_root`; the lists read it from the environment (`\.repositoryLocalRoot`).
- **Drag out**: a document row (Documents cards, table List view, Timeline lines) drags its file to Finder, Mail or
  another app. The Folders outline of Documents is a data-driven Table, which SwiftUI cannot attach a per-row drag to: not
  done there.
- **Copy for an AI Assistant** on a document is a short pointer (title, full path, summary, link). On a commit it is the
  subject, short id, author and the documents changed. On a system it is the capsule the System page copies.
- **"Coming in a later version."** is added to the placeholder screens (AGT-01), which the sidebar rule "never coming soon"
  had forbidden; the audit asked for it. The planning task is in the tooltip only.

## Page motion
Dropped from this task by the lead (2026-11-27): session 6a owns drill-in navigation and motion (nav-00..12). Nothing here
changes transitions or matched geometry; the earlier symmetric-Back and page cross-fade edits were reverted.

## Needs a one-line change outside this task's scope
`Window/Views/ShellWindowRoot.swift` must hand the repository's checkout to the content so Show in Finder, Quick Look and
drag-out work in Timeline, Findings, Decisions, Ideas and Systems (Documents already gets it as a parameter):
`.environment(\.repositoryLocalRoot, sidebar.currentRepo?.localRoot)` on the content in `ShellWindowRoot.body`.
Until then those items are absent there (by design: no checkout, no item).

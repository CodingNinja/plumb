# m7a-12: command registry and menus

## Context
APP_DESIGN §4.7 (shortcut map) and §4.8 (menu bar) must be wired without placeholders (rule 7), and later
milestones must not be handed a shortcut that is already taken.

## Decision
- `ShellCommandRegistry.all` is one data table: every §4.8 item and every §4.7 key, each with menu, §4.7 group,
  chord (+ alternates such as J for ↓ and ⌫ for X), owner milestone and the focus it needs. Items of other owners
  stay in the table (their keys are reserved and conflict-tested) but ShellCommands draws only what M7a owns.
  Owner labels of later milestones are planning labels and may move.
- Handlers exist only for M7a-owned ids (`ShellCommandHandlers`). The system's items (Close Tab, Undo/Redo, Cut/Copy/Paste,
  Services) are recorded with owner `.system` and not re-implemented. Undo/Redo are the window's UndoManager.
- Titles are catalog keys `cmd.<id>` (and `.alt` for Show/Hide toggles) in Commands.xcstrings, looked up by key at run time
  because the table is data. Keys exist for M7a, system and M6b entries only.
- The Judge items and Copy Fix Prompt are enabled only while the focused `TriageTarget` offers the action, so bare-letter keys
  cannot steal typing (the triage controller publishes no target during text input). Why?, Next and Previous need the new
  `TriageNavigating` extension of `TriageTarget` (Core's protocol has no such methods and is not in this task's scope).
- View > Sidebar and Inspector are our own items calling `WindowCommandTarget.toggleSidebar/toggleInspector`, with the
  system's `.sidebar` group replaced, instead of SidebarCommands/InspectorCommands: the window model is the source of truth
  (state restoration, "All repositories" collapses the sidebar) and the items are testable.
- ⌘C Copy Link is a menu item with ⌘C that is disabled without a focused `CopyLinkTarget`, so the system Copy keeps ⌘C for text.
  The registry lists no key for Cut/Copy/Paste.
- Modifiers print in the order the spec writes them (⌃⇧⌥⌘, so ⇧⌥E).
- Key-only rows: ↑↓/J K are Judge Next/Previous (one entry, alternates); ⇧↑/⇧↓ selection is the system list's (`.system`);
  Open and Quick Look belong to M7b screens.
- The Keyboard Shortcuts window lists `present(shipping:)`; the host adds `.m6b` when its Reader commands exist.

## Why
One table makes "every item once", "no shared key" and "⌘0 is never navigation" testable, and keeps each later task from
inventing its own keys.

## Revisit if
M6b or a later milestone moves an item between owners, or SwiftUI Commands cannot enable bare-letter equivalents reliably.

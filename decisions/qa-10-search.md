# qa-10: search (SRC-01, SRC-02)

## Status of the audit items on master (re-checked 2026-11-28)
- SRC-01 "no `.searchable` anywhere": CHANGED. b2-34 added `listSearch` (toolbar `.searchable`, ⌘F focus, Esc clears) on
  Documents, Findings, Safe to archive, Systems, Decisions, Ideas, Agent Context and Today. Still open: folder, file,
  Timeline and Agents pages had no field; nothing offered a whole-repository search from a list; the toolbar had only a
  magnifier button; ⌥⌘F did nothing.
- SRC-02 "no list has a filter": FIXED-ALREADY (b2-34). Type-to-select (`List(selection:)`) is not done.

## Decision
One search engine: the command palette (⌘K), which already matches on this side and calls `knowledge.search`. So no
`ShellBackend+Search.swift` wrapper was added (it would be a second route to the same call).
- Screens with their own list field keep it (it filters as you type). The old magnifier button stays beside it, now
  labelled "Search Repository", with a tooltip saying it searches the whole repository and that the field narrows the list.
- Screens without a list (folder, file, Timeline, Agents) get a toolbar field "Search Repository"; Return opens the
  palette with the words typed. (Mail/Finder filter the page as you type; there is no list to filter on these pages, and
  opening a modal panel on the first keystroke would steal focus.)
- A list narrowed to nothing offers "Search Whole Repository" beside Clear Search.
- ⌥⌘F focuses the field (the list's own field on lists); ⌘F reaches it through Edit > Find on every page.

## Spec delta / for the lead
- Edit > Search Repository (⇧⌘F) is still `.m7c` in `CommandRegistry` (outside my scope). It should call
  `RepositorySearch.start("", in: window)` (Search/RepositorySearch.swift). ⌥⌘F has no menu item for the same reason:
  it is a hidden shortcut in the toolbar item; add "Focus Search Field" under Edit > Find in `CommandRegistry` and delete
  the hidden buttons in Search/RepositorySearchToolbar.swift.

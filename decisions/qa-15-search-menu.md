# qa-15: search menu (finishes qa-10's menu side)

- **Edit > Search Repository… (⇧⌘F)** is live (was `.m7c`, not drawn). It opens the window's palette empty,
  the same search as ⌘K and the toolbar field (`RepositorySearch.start("", in:)`). If the palette is already open it
  stays open (a menu item should not close what it names; ⌘K and the toolbar button are the toggles).
- **Edit > Find > Focus Search Field (⌥⌘F)** is new, as Mail's and Notes' "Search" item under Find. It focuses the
  toolbar field: the list's own field on list pages, the Search Repository field elsewhere. It is enabled only when
  the focused find target is one of those toolbar fields (`ListFindTarget`), so in a reader window (whose find
  target is the reader's find bar) it is greyed out and ⌘F still finds in the text.
- The hidden ⌥⌘F buttons in `RepositorySearchToolbar.swift` are gone; the menu items own the keys.
- Key clashes: none. ⌥⌘F and ⇧⌘F are each used once in the registry (test `SearchMenuTests.registered`).
- Disabled-state tooltips in plain words: "This page has no search box." / "Open a repository to search it."
- No new spec delta: ⇧⌘F was already in §4.7; ⌥⌘F is an addition to the Global group (convention: Mail, Notes).

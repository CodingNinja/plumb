# b2-28: the command palette (⌘K) and its search

## Context
APP_DESIGN 4.5.18 designs one palette: a glass panel (640 wide, radius 20, 18 % below the window's top) with one field,
rows grouped by kind, and a footer. Before this task nothing existed: `global.palette` was reserved in the registry for
M7c and no view drew it. Only data that exists today is searched.

## Decisions

1. **Where the data comes from.**
   - Documents and sections: `knowledge.search` (exact mode) through a new `KnowledgeSearching` protocol that
     `PlumbClientShellBackend` adopts. It is a separate protocol, as `IndexActivityReading` is, so no other area's
     `ShellBackend` test double changes. No protocol or Go change.
   - Systems, Decisions, Ideas and document titles: one catalog per repository and scope (`documents.list`,
     `systems.list`, `decisions.list`, `ideas.list`, each read to the end, at most 5,000 rows), read when the palette first opens
     and read again when the repository's index run ends (`index.progress` idle event). Matching is on this side, in a detached task.
   - Commands: `ShellCommandRegistry.present()` filtered to what is enabled in the window now.
2. **Section order** follows the spec's example (Systems, Documents, Decisions, then Commands), with Ideas after Decisions.
   The order is fixed: sections that jump about while typing are worse than a first row that is not the best match.
3. **Search runs in two steps.** The title, path and catalog matches show at once (no debounce); the daemon is asked 80 ms
   after the last key, and an answer that a newer key has overtaken is dropped (a generation counter plus task
   cancellation). The panel never waits on the daemon to show something.
4. **Ranking findings** (checked with the daemon's own search on this repository, 27 Nov):
   - Whole-word match only: `palet` finds nothing, `command palette` does. Type-ahead on a word being typed therefore
     depends on this side. Document titles and paths are matched here by word start, so `palet` finds a title
     containing "palette". For two or more words, an empty answer is asked again without the last word and the hits that
     contain the last word anywhere are kept. The real fix (prefix match on the last word in `knowledgesearch`) is a
     backend change, left for whoever owns it.
   - Ranking by full-text weight put a body match above a section whose heading held the word more than once. The palette
     adds a small title boost: a hit whose heading (or, for a document hit, title) holds every word goes first; the
     daemon's order decides between equals. Not measured on a large repository.
5. **Prefixes** are the ones whose data exists: `>` commands, `#` systems, `!d` decisions, `/` document paths. `?` (Ask,
   M9) is plain text: no placeholder row. `!` findings, `~` switch repository and `@` commit are not built.
6. **Return**: documents open through `DocumentOpening` and its `LinkOpener` rules (b2-14): ⌘↩ a new tab behind the
   current one (⇧⌘↩ in front, as ⌘-click and ⇧⌘-click), ⌥↩ a new window, plain Return the "Open links in" choice.
   Systems, Decisions and Ideas open their screen and select the row (`KnowledgeFocus`, taken once the list holds the
   row); in a new tab or window the screen opens on the list without the row selected (the route carries no item).
   Commands run after the panel has closed.
7. **Scope.** The footer names the repository and scope ("telltale · main"). `knowledge.search` takes a checkout path, not
   a scope, so for a branch, worktree or commit scope the words inside documents are searched in the main checkout; the
   footer says so ("document text from the main checkout"). Titles, systems, decisions and ideas follow the real scope.
   "All repositories" shows commands only (the catalog is per repository; cross-repository search is M7c).
8. **Menu.** ⌘K is in the Go menu as "Command Palette…" (the registry entry moves from keys-only to `.go`, owner `.m7a`);
   the quality bar wants every action in a menu, and the spec lists it only as a key. ⇧⌘P is bound by a hidden button in
   the window. A search button joins the toolbar (the spec's "Search or ask…" field is replaced by a plain button until the
   toolbar can hold a field that opens the palette). **Spec delta for PO approval:** palette in the Go menu; toolbar button.
9. **Recents** (field empty): the last 8 opened rows per repository, in `UserDefaults` (`plumb.palette.recents.<repo>`).
   A recent command that is not enabled now is left out.
10. **Not in the palette (honest gaps):** triage commands (they need a focused card), repository commands (Reconcile Now,
    Reveal in Finder: the repository command target is not published to the menus yet, so they are disabled there too),
    and Switch Repository (a submenu).

## Revisit if
The daemon gains prefix matching or a scope parameter on `knowledge.search` (drop the client-side fallback and the
checkout note); the toolbar gets a real search field; the repository command target is published (add its commands).

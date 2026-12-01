# b2-31b: Repository management lives in Settings › Repositories

## Context
PO: "a real repository management panel, reachable from the File menu, that lets you delete a repo, add a repo or
edit a repo." The b2-31 plan already put per-repository settings in Settings › Repositories.

## Decision
- One place: Settings › Repositories, in Mail's Accounts / Safari's Websites layout (list left with + and − under it,
  the selected repository's settings right). No separate window.
- File > Manage Repositories… (right after Add Repository…, no shortcut: Mail's Accounts has none and it is rarely
  used) and Repository > Repository Settings… (APP_DESIGN §4.8, owner moved m7c → m7a) open it on the key window's
  repository (`RepositoriesSelection.key` in UserDefaults, then `SettingsPane.repositories.show`).
- Add (+, the empty state's button, a folder dropped on the list) runs the shared qa-12 flow with a new
  `AddRepositoryOrigin.settings`: the new repository is selected in the list and no main window opens (Mail selects a
  new account in its list).
- Remove (−, ⌫, row menu, Actions › Remove…) always confirms with a destructive Remove and Cancel as the default
  (HIG: the destructive button is never the default). A failure keeps the question open with Try Again.
- Rename: a new op `repos.update {repo_id, name?, _meta}` (optional fields, so later fields need no new op; human-only,
  repo:admin). Names are trimmed and whitespace runs folded (core/repo.CleanDisplayName, also mirrored in the app);
  empty and over 100 characters are refused. Because generated Go fields use omitzero, an empty `name` means "not
  given": the app refuses an empty name itself, and a name of only spaces is refused by the daemon. The answer is the
  row, also published as repo.updated.v1 on the repos topic (sidebar, scope pill, jump bar and menu bar follow).
- The list is sorted by name (Finder, Safari's Websites); a renamed row moves to its place.
- Watching, indexing settings, Check for Changes Now and Rebuild Index use the existing ops; failures show one line at
  the bottom of the detail with Try Again; values set by policy or a launch option show a lock and why.
- Advanced (index location, check interval, log level, Reset Plumb…) stays out of scope (b2-31 part 2 leftovers).

## Revisit if
- People look for repository management outside Settings (then add a window that hosts the same view).
- A later field of repos.update needs "clear" semantics (switch the param to a pointer/nullable).

# qa-12: Add Repository

- Key: File > Add Repository… is Cmd-O (already reserved in the registry; Open Quickly keeps Shift-Cmd-O). Its registry owner
  moved from `.m7c` to `.m7a` so the item is drawn in the File menu.
- One shared action: `AddRepositoryCoordinator.shared.begin(opening:)`. File menu, welcome pane, sidebar switcher and menu bar
  panel all call it. The host (`ShellAppModel`) configures it once. A caller with a window passes `opening` (select the new
  repository in that window); without one the host opens a window on the repository.
- `RepositoryAdding` is a small protocol next to `ShellBackend` (Backend/ShellBackend+Repos.swift), adopted by
  `PlumbClientShellBackend`, rather than a new `ShellBackend` requirement: Core/ShellBackend.swift is outside this task's scope and
  the other backends need no change. Fixture backends get no working flow (the menu item is dimmed).
- Already added: opens the repository, no message (Finder/Mail behaviour: the person wanted to see it).
- Progress and failures are one sheet (frontmost window's sheet, or a small panel when no window is open). Try Again resends the
  same params (same idempotency key); Choose Another Folder is a new intent.
- Not a git repository: `repos.add` registers plain folders too, so the daemon never says "not a repository" today. The app
  already maps `error.repos.add.not_a_repository` (and `..not_a_git..`) to the plain sentence, for when the daemon starts refusing.
- Security-scoped bookmark: not stored. The app is Developer ID and not sandboxed; the folder path is all repos.add takes.
- Dropping a folder on the window or Dock icon: not built (needs an app-level open-URLs handler and per-window drop targets).

# m7a-15: host choices

## Context
The Mac app hosts PlumbShell: one connection, windows keyed by WindowRoute, a menu bar extra, notifications, openers.

## Decision
- One `ShellAppModel` (a `@State` of `ShellScenes`) owns the `PlumbClientShellBackend`, the shared `ConnectionModel`, the `MenuBarModel` and the `NotificationDelivery` with a `UserNotificationsSink`. Everything starts once, from the first `.task` of a window or of the menu bar label.
- A window with no route (new window from the dock, first launch) resolves it with `repos.list`: All repositories for 0 or several repositories, the repository for exactly one. `-PlumbOpenRoute` is used once, first.
- Open in Editor: `NSWorkspace.open` of `local_root` + path, rejecting absolute and escaping paths. The line number and the editor CLI table (APP_DESIGN 4.9) are later polish: the system default app opens the file. A notification's Open in Editor resolves the path with `documents.get` (default scope).
- DocumentOpening is nil: m6b-27's DocumentWindow has not landed, so Open and document-level Verify stay absent. Register it in `ShellAppModel.init` when DocumentRoute lands.
- "Keep running in menu bar" has no toggle yet (Settings is M7c). No termination logic is added: with the MenuBarExtra present SwiftUI keeps the app alive after the last window closes (not observed by eye, see handoff).
- In a test host (`XCTestConfigurationFilePath`) the model never connects and windows render a spinner, so tests never touch the user's data directory.
- The window publishes `focusedSceneValue(\.windowCommandTarget)`, which enables Go and View commands and Cmd-1..9. The repository, scope picker, triage and copy-link targets live inside PlumbShell's window root and are not published yet.

## Why
Thin host: all rules live in testable pure functions (`ShellRouting`) or in PlumbShell.

## Revisit if
Settings lands (add the keep-running toggle), DocumentRoute lands, or ShellWindowRoot publishes its own focused targets.

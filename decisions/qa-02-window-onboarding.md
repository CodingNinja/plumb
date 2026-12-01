# qa-02: window, launch and onboarding choices

Choices made by convention (HIG, Mail, Finder). The PO may overrule any of them.

- **Restoration (WIN-01).** The full window state (route, back/forward, scope per repository, sidebar, inspector,
  hypotheses, lens) is kept in `@SceneStorage("plumb.window.restoration")` as JSON. The route is also written back
  to the `WindowGroup(for:)` value, keeping the window's own `instance`. Because of that, a link to a place that a
  window already shows brings that window forward, as Finder does. State saved by an older build that no longer
  decodes is dropped, and the window opens on its route.
- **Launch window (WIN-05).** A window with no saved route opens at once on the default for the repositories plumbd
  reported last time (`KnownRepositories`, a per-device list of ids). It does not wait behind a spinner. When
  plumbd answers, the window settles on the fresh default, but only if the user has not moved yet, and it never
  adds a history step. The 700 ms launch check in `AppDelegate` stays. SwiftUI gives no "restoration finished"
  callback to replace it, and it only opens a window when none exists (open -g, XCUITest). Not measured.
- **Dock reopen (WIN-06).** Only windows that host `ShellWindowRoot` count, tracked in a weak registry. The registry
  doesn't rename the NSWindow, because SwiftUI's identifier drives restoration. A Dock click with only a reader
  window or the Keyboard Shortcuts window open now opens the main window.
- **Sizes (WIN-04).** Minimum 760 x 480, the same as the reader window. Default 1180 x 760.
- **Login Items (ONB-01).** The launch's `ensureRunning` result now reaches the connection. "Turned off" shows the
  pane at once, with a sentence on why Plumb runs in the background and a default button, "Open Login Items
  Settings". Apple's own wording for this pane is "Login Items"; it opens another app, not a dialog, so there is no
  ellipsis. When Plumb becomes active again (back from System Settings), it tries again at once. A failed register
  is a new state: "Plumb's background service didn't start", with Try Again.
- **Try Again vs Reconnect Now.** The whole-window pane says "Try Again", as Apple's unavailable views do. The
  compact footer and banner keep the existing Reconnect Now icon button and menu item.
- **Stopped (ONB-03).** When the client has given up, the pane and the banner offer "Quit Plumb", because the copy
  says to reopen Plumb. A Relaunch action was not added. A self-relaunch needs a helper process, and Apple's own
  apps ask you to quit and reopen.
- **Notices (ONB-10).** After an update replaces the service, or after a drop the user saw (longer than the 3 s
  quiet period), the banner shows one quiet line for 6 s. VoiceOver announces it once. It is not shown for a blip.
- **Welcome (ONB-02).** In All repositories, when plumbd reports no repositories, the window shows "Welcome to
  Plumb" and one sentence. The Add Repository flow is qa-12 (`repos.add`, not built yet). The hook is
  `ShellEnvironment.addRepository`. While it is nil, the pane shows "Adding a repository from this window is coming
  in a later version." instead of a button that would do nothing (quality bar section 7). qa-12 sets the closure in
  `ShellAppModel` and the button appears.
- **Errors (ONB-05).** JSON-RPC -32601 maps to a new client key, `client.not_available` ("This isn't available with
  the version of Plumb's background service that's running"). Before, it mapped to "out of step". Protocol faults
  carry `ShellError.recovery == .quitAndReopen` for alerts to offer Quit Plumb. The "Choose Add Repository" copy
  became "Add it to Plumb, then try again" until qa-12 ships the command.
- **Toolbar (APP-09).** The menu owns ⌘[, ⌘] and ⌥⌘I. The toolbar buttons name the key in their tooltip.
- **Reader containers (WIN-07, partly).** The one-second timer that walked the view tree is gone. The labels are
  reapplied once when the Thread, the inspector or a sheet changes, and once 0.5 s later. The container labels stay
  until X-02 fixes the audit roles at the source, because the UI accessibility audits rely on them.

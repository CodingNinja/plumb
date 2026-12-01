# m6b-28: launch window with -PlumbOpenDoc

Context: with `-PlumbOpenDoc`, both the shell WindowGroup and the reader WindowGroup(for: DocumentRoute) present a window at launch. Run by hand and under XCUITest, SwiftUI showed only one of them, by chance: the shell's "Plumb" window (900x450) or, in UI tests, often no window at all, so the Reader UI suites could not start.

Decision (superseded by the handoff below): the shell WindowGroup was suppressed with `-PlumbOpenDoc`; SwiftUI ignored it.

Why: a launch argument that names a document should open that document's window and nothing else; it makes the launch deterministic.

Revisit if: M7a wiring gives the shell its own launch route for tests (then both can be addressed by the route).

## Addendum: no LaunchAgent with -PlumbSocket

Context: under XCUITest (where the app's environment has no `XCTestConfigurationFilePath`) the reader window often never showed. `PlumbApp.init` starts `DaemonController.ensureRunning()` in a Task on the main actor (the app target is MainActor by default); its synchronous `SMAppService.register()` and the socket wait block the main thread (the log shows "plumbd is not serving ...; registering it again" and "predates the bundled binary; restarting it" at each launch, and the system's "App Background Activity" banner), so no window appears for tens of seconds or more.

Decision: with `-PlumbSocket` on the command line, `ensureRunning()` returns `.skipped`: the app was told which daemon to use, so it does not register or restart the user's LaunchAgent (DaemonController.swift).

Why: UI tests and screenshots must be deterministic and must not touch the user's agents.

Revisit if: ensureRunning is moved off the main actor (then the skip is still right for tests).

## Final: the shell window hands the route over

SwiftUI presents the first scene's launch window reliably and the second scene's only by chance (cold launches under `open -n` showed the reader window 1 time in 3; `.suppressed` on the shell was ignored). Decision: `DocumentWindowScene` is `.suppressed` at launch; the first shell window that appears takes the `-PlumbOpenDoc` route once (`ReaderLaunchHandoff`), calls `openWindow(value:)` and dismisses itself (MainWindowScenes.swift). Normal launches have no route and are unchanged. Revisit if M7a wiring gives the shell a launch route of its own.

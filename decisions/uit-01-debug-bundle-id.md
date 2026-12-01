# uit-01: the Debug app is `app.plumb.mac.dev`, and every UI test launch goes through a safety gate

**Context.** The PO's installed Plumb (/Applications/Plumb.app, Release) and its daemon (`plumbd -mode standalone`,
LaunchAgent `app.plumb.plumbd`) run on the same Mac as the swarm's builds and UI tests. Before this change the Debug
build had the same bundle id, `app.plumb.mac`. What a Mac UI run did to the installed app, read from the code and
Apple's documentation (not tried on the PO's app):

1. **Quit it.** `XCUIApplication.launch()` terminates a running instance of the target application before launching,
   and XCTest finds that instance by bundle id. Every UI test launch (and `app.terminate()`) could quit the installed
   Plumb. The same goes for a unit-test run hosted in the Debug app (`make test-mac`).
2. **Talk to its daemon.** `LaunchTests` launched the app with no `-PlumbSocket`; `TodaySupport.launchToday` added it
   only when `PLUMB_SOCKET` was set; plain `make ui` started no demo daemon at all. Without `-PlumbSocket` and
   `PLUMB_DATA_DIR` the app connects to `~/Library/Application Support/Plumb/run/plumb.sock`: the installed daemon.
   Its on-device AI worker would register there and claim the PO's jobs; any write a test made would land in the PO's
   data. It also writes `~/Library/Application Support/Plumb/shell/system-icons.json`.
3. **Change its settings.** UserDefaults (`defaults read app.plumb.mac`), `@AppStorage`, SceneStorage and saved window
   state (`~/Library/Saved Application State/<bundle id>.savedState`) are keyed by bundle id: a Debug app shared all of
   them with the installed app.
4. **Register a login item under the PO's app.** Without `-PlumbSocket`, `DaemonController.ensureRunning()` registers
   the Debug LaunchAgent (`app.plumb.plumbd.<WT_ID>`) with `SMAppService`; Background Task Management keys its record
   by bundle id (decisions/m0b-08-debug-agent-per-worktree.md, "Revisit if"), and the Debug plist kept
   `AssociatedBundleIdentifiers = app.plumb.mac`.
5. **LaunchServices.** `lsregister -dump` lists about 30 Debug copies of Plumb.app (old worktrees, DerivedData, a
   scratch folder) under `app.plumb.mac`, so "Open With > Plumb" for a folder and `open -b app.plumb.mac` can resolve
   to any of them instead of /Applications. (Plumb registers no URL scheme: there is no CFBundleURLTypes, so plumb://
   links are not at stake.)

**Decision.**
- `clients/apple/project.yml`: the Plumb target's **Debug** configuration has `PRODUCT_BUNDLE_IDENTIFIER =
  app.plumb.mac.dev`. Release (what `make install` builds) keeps `app.plumb.mac`. This is the usual convention
  (a separate id per configuration, as Apple's own sample projects and most shipping Mac apps do for dev builds).
- `scripts/build-plumbd.sh`: in non-Release builds the bundled agent plist's `AssociatedBundleIdentifiers` is the
  Debug app's id, so the per-worktree agent's BTM record belongs to `app.plumb.mac.dev`, not the installed app.
- `clients/apple/uitests/MacUITests/UITestApp.swift`: the only way a test gets an app. It **refuses to launch**
  (fails the test, launches nothing) when the built Plumb.app beside the runner carries `app.plumb.mac`, or when
  `PLUMB_SOCKET` is empty. It always passes `-PlumbSocket` (so the app registers no LaunchAgent and talks only to the
  worktree's demo daemon), sets `PLUMB_DATA_DIR` to the worktree's UI data folder, and `-ApplePersistenceIgnoreState`.
  ReaderHarness, TodaySupport and LaunchTests all launch through it.
- `make ui` now starts a demo plumbd for the worktree (like `ui-reader`) and passes `TEST_RUNNER_PLUMB_SOCKET` and
  `TEST_RUNNER_PLUMB_DATA_DIR`; `ui-reader` and `ui-today` pass the data folder too. It takes a heavy slot, then the
  Xcode lock.

**What still depends on the id, checked.** Entitlements: none name the id. Logger subsystems (`app.plumb.mac`) are
labels only. `UI_REAP` and ~/plumb-scratch/ui-focus-keeper.sh match the worktree's build path, not the id. No unit
test hard-codes `app.plumb.mac`. The backend never names it. Keychain: the Mac app uses none. Notifications: the
Debug app asks for its own permission (it is a different app to macOS), which is what we want.

**Not done here.** The ~30 stale LaunchServices registrations of old Debug builds under `app.plumb.mac` are left
alone (they belong to other worktrees; unregistering them is the PO's call). New Debug builds no longer add to them.
Debug apps of different worktrees still share the `app.plumb.mac.dev` defaults domain with each other (not with the
PO); UI tests start from `-ApplePersistenceIgnoreState` and the demo daemon, so runs stay independent.

**Revisit if** a test needs the Release bundle (then copy it under a test id, never launch /Applications/Plumb.app),
or if Debug builds of several worktrees need separate settings (then a per-worktree suffix, `app.plumb.mac.dev.<WT_ID>`).

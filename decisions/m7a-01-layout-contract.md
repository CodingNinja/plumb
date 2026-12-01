# m7a-01: PlumbShell layout contract

**Context.** M7a runs up to three builders in parallel on one new Swift package and a thin Mac host. Every scope glob in design/plans/M7a.json depends on where files live, and the shared files (Makefile, project.yml, PlumbApp.swift, Package.swift) must be touched once.

**Decision.**
- Package `clients/apple/packages/PlumbShell` (swift-tools 6.2, Swift 6 mode, macOS 26, `defaultLocalization: "en"`). Products: `PlumbShell` (deps: PlumbKit's PlumbDesign and PlumbCore by path, PlumbClient by path; `resources: [.process("Resources")]`) and `PlumbShellTestSupport` (PlumbShell + PlumbClient). Test target `PlumbShellTests`. No other dependency (swift-snapshot-testing is m7a2-01's). Package.resolved is committed and pins the same versions as PlumbKit's.
- `Sources/PlumbShell/Core/*` holds only contracts (value types and protocols); areas get their own folders as listed in the plan (Backend, Window/Model, Lenses, Today/Model, Sidebar, Scope, Today/Triage, MenuBar, Notifications, Commands, Window/Views|Chrome|Content, Today/Undo). Tests mirror them under `Tests/PlumbShellTests/<Area>/`.
- `PlumbShellTestSupport/DemoFixtures.swift`: the fixtures-demo locator (`PLUMB_DEMO_DATA`, else walk up from `#filePath`); a missing root or file throws. m7a-03 adds FixtureShellBackend and ShellDemoDaemon beside it.
- Mac host: `PlumbApp.swift` registers `ShellScenes()` (defined in `clients/apple/mac/Sources/Scenes/MainWindowScenes.swift`, which holds the scaffold window moved unchanged with its SCAFFOLD(M7a) marker) and keeps `init` (DaemonController) and the Debug DSCatalog window. PlumbApp.swift is not edited again by M7a or M7a2; m7a-15 changes Scenes/MainWindow*, MenuBar/* and Features/Shell/*.
- project.yml: local packages PlumbClient and PlumbShell; products PlumbClient and PlumbShell linked into the Plumb target (m6b-30/m6b-27 also link PlumbClient: on rebase keep one declaration).
- Make: `test-shell` (needs demo-bin; also appended to `test-apple-pkg`, log test-apple-shell.log) and `lint-shell` (swiftformat --lint --lenient, lint-stubs, check-catalogs, DesignLint over PlumbShell/Sources and mac/Sources), a prerequisite of `lint`.

**Why.** One folder per task keeps parallel scopes disjoint; a thin host keeps everything testable with `swift test` instead of Xcode (only one Xcode build may run at a time on this machine).

**Revisit if** an area needs a second package (for example an iOS shell), or the plan's folder list changes.

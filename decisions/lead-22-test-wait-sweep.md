# lead-22: sweep of short test waits (PlumbShell, PlumbKit, PlumbClient)

Rule (lessons.md 9, 10): a wait on a condition uses a 30 s ContinuousClock deadline and returns the moment the condition holds. Only the waits changed; no assertion, test or timing budget was touched. Paths are under `clients/apple/packages/`.

## Changed (old wait -> new wait)

PlumbShell/Tests/PlumbShellTests:
- Sidebar/SidebarModelTests.swift `advance(_:until:)`: 200 steps x 8 ms (1.6 s of sleeping) -> 30 s deadline, same step.
- MenuBar/MenuBarModelTests.swift `eventually`: 500 x 10 ms -> 30 s deadline.
- Backend/FixtureShellBackendTests.swift `eventually`: 500 x 10 ms -> 30 s deadline.
- Backend/PagedFetchTests.swift `observing`: 200 x 10 ms -> 30 s deadline.
- Backend/ShellBackendDemoTests.swift `eventually`: default 10 s -> 30 s; explicit `eventually(20)` (2 calls) -> 30.
- Commands/CommandHandlerTests.swift `eventually`: 500 x 10 ms -> 30 s deadline.
- Notifications/NotificationDemoTests.swift daily-summary wait: 20 s -> 30 s.
- Today/Triage/TriageDemoTests.swift, Today/Undo/UndoDemoTests.swift, Today/Model/TodayModelDemoTests.swift: `eventually(20)` -> `eventually(30)` (`eventually(40)` kept).

PlumbKit/Tests/PlumbRenderTests:
- Support/SessionTestSupport.swift `waitUntil`: default 10 s -> 30 s.
- Reader/Session/ReaderDemoIntegrationTests.swift: two `waitUntil(timeout: 20 s)` -> 30 s (the 30 s and 60 s ones kept).
- Reader/Session/ReaderSessionPagingTests.swift (textSizeStepsThroughThirteenToTwentyOneAndRebuilds): added `waitUntil` (30 s) for the rebuild result (layoutGeneration, last context base size, block count) before the existing assertions at 16 pt, and for the last context base size 13 before the final assertion. Assertions unchanged.
- Diagrams/MermaidRendererTests.swift `nothingReachesTheNetwork`: fixed `sleep 300 ms` before `hits >= 1` -> `waitUntil` (30 s) on `hits >= 1`.
- Diagrams/MermaidAttachmentTests.swift `settle`: 400 x 50 ms (20 s) -> 30 s deadline.
- Diagrams/DiagramFixtures.swift HitCounter ready: `DispatchSemaphore.wait` 5 s -> 30 s.
- Gutter/GutterTests.swift hit view raised: 20 s -> 30 s.
- TextKit/ReaderTextViewTests.swift scroll stop: 20 s -> 30 s.
- Support/ReaderDemoDaemon.swift: socket wait 10 s -> 30 s; SIGTERM exit wait 5 s -> 30 s (x2).

PlumbClient/Tests/PlumbClientTests:
- Daemon.swift: socket wait 10 s -> 30 s; exit after SIGTERM / SIGKILL waits 10 s -> 30 s.
- Demo/DemoDaemon.swift: socket 10 s -> 30 s; SIGTERM exit 5 s -> 30 s; after SIGKILL 10 s -> 30 s.
- Demo/DemoShellTests.swift: `eventually(10)` x4 and `eventually(2)` -> `eventually(30)`.

## Already 30 s or more, left as is
TodayTestSupport `eventually` (30 s), PlumbClientFakeServerTests `waitUntil` (30 s), ReaderScreenHarness (30 s), ReaderDemoDaemon/DemoDaemon session deadline (30 s), ReaderDemoIntegrationTests 30 s / 60 s, TodayViewDataTests (30), TodayModelDemoTests (40).

## Negative waits (assert something did NOT happen), left and listed
A fixed window cannot make these fail under load; load can only make them pass more easily.
- MenuBar/MenuBarModelTests.swift `events`: 50 ms after a reset + remove, rows unchanged.
- Backend/FixtureShellBackendTests.swift: 50 ms after `clock.advance`, no third update.
- Backend/ShellBackendDemoTests.swift: 200 ms after the judged removal, still one removal event.
- Notifications/NotificationDemoTests.swift: 1 s after the first summary, not delivered again.
- Reader/Inspector/ReaderInspectorSessionTests.swift: 200 ms, the About tab makes no calls.
- Diagrams/MermaidRendererTests.swift: 500 ms after the diagram render, no network hits.
- PlumbClient PlumbdIntegrationTests.swift: 600 ms heartbeat window (session id unchanged).
- Short fixed sleeps that are not waits on a condition: PlumbdIntegrationTests 800 ms restart delay and 200 ms "request before daemon" head start, FakeServerTests 100 ms pacing, FocusRingTests run-loop spin, ProcessExit `waitBlocking` in deinit (3 s / 5 s, no assertion).

## Not touched
- Shell `Window/*` tests: owned by lead-21 (scope note). Any short wait there is for lead-21 to fix.
- Timing budget (performance) asserts: left as they are (they WARN, PO decision).
- `PlumbdIntegrationTests.waitFor` has no deadline (cannot time out falsely).

## Suite and test time limits
Swift Testing `.timeLimit(.minutes(1|2|3))` on 12 suites/tests -> `.minutes(5)` (PlumbShell Triage/Undo/TodayModel/ShellBackend demo and notification suites, PlumbClient suites). Found when a first 3x proof run failed: under load every test of TriageControllerTests recorded "Time limit was exceeded: 60 s" at once (a stall of the whole process, not one wait), while the same suite passes in 42 s on a calmer machine. A limit shorter than the 30 s waits plus a loaded machine makes the limit, not the wait, the flake.

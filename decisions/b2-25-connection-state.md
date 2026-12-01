# b2-25: connection state, offline footer, Reconnect Now

PO request 2026-11-27 (screenshot "Reconnecting to Plumb's background service (attempt 6)."). Decided by best practice
(Mail's offline account, Xcode's status, Messages' "Not delivered"); no questions asked.

## What the user sees
- **Sidebar footer, offline**: a warning glyph, "Can't reach Plumb's background service", and under it "Trying again in
  12 seconds" counting down (plural-aware catalog string). No attempt number: it is only in the tooltip ("Attempt 6").
  A small borderless `arrow.clockwise` button at the trailing edge is "Reconnect Now" (VoiceOver label, tooltip, hint).
  While an attempt runs the button is replaced by a small spinner of the same 20 pt frame (nothing moves) and the
  second line reads "Trying to connect…".
- **Quiet period**: a drop younger than 3 s (a daemon restart, a launch) reads "Connecting to Plumb's background
  service…" with a spinner, not an alarm (Mail does not flash "offline" for a blip).
- **After a minute**: second line becomes "Still not reachable. Try Reconnect Now, or quit and reopen Plumb."
- **Service turned off** (Login Items, only learnt after a Reconnect Now): "Plumb's background service is turned off" /
  "Turn Plumb on in System Settings, under General, Login Items." with an "Open Login Items" link button.
- **Stopped for good** (refused, version mismatch): the existing sentence with the glyph, no button (retrying is useless).
- **Screens**: Today and every other shell screen keep what Plumb last knew with a slim banner above ("Can't reach...",
  "Showing what Plumb last knew.", Reconnect Now), so a hidden sidebar still tells the truth. A window that never
  connected shows the system unavailable view with a Reconnect Now button. Reader windows: the same banner over an open
  document; a reader window with no document yet shows the unavailable view instead of an endless spinner.
- **Menu**: Repository > "Reconnect to Background Service" (enabled while offline and backing off), in the registry as
  `repository.reconnect`, no shortcut (every §4.7 chord is spec; the footer and banner buttons are in the Tab order).
  Titled "Reconnect to Background Service", not "Reconnect Now", because it sits under "Reconcile Now".
- Reduce Motion: nothing animates (the footer already drops animations; the banner too). The countdown is plain text
  ticking once a second (no numeric transition, no pulsing glyph); the spinner is the system's.

## Does the app start plumbd? Yes.
`DaemonController` (mac/Sources/Support) registers the bundled plumbd as a per-user LaunchAgent with `SMAppService` and
launchd keeps it alive (`KeepAlive`). So **Reconnect Now first calls `DaemonController.ensureRunning()`** (registers the
agent if needed, waits up to 5 s for the socket, re-registers if launchd dropped it), **then** tells the client to stop
waiting (`PlumbClient.reconnectNow()`). Where `ensureRunning` returns `.skipped` (a `-PlumbSocket` daemon of its own,
UI tests, a test host) it only retries. `.requiresApproval` becomes the "turned off" state above. The calls run detached,
off the main actor (SMAppService blocks for seconds).

## Client
`PlumbClient.reconnectNow()` cancels the back-off sleep (it sleeps in its own task so the runner is not cancelled) and
the loop retries at once; it does nothing while connected, while an attempt runs or after `stop()`. The attempt counter
is kept, so a failed manual retry goes back to the normal back-off. The reader has its own client and its own
`ConnectionModel` (`ReaderAppModel.connection`).

## Not a log button
The brief offered "Show Log" if a log path is known. None is: the LaunchAgent plist has no StandardErrorPath and plumbd
logs to the unified log, so there is no file to reveal. The long-offline line says what to do instead. If the daemon
gets a log file, add a "Show Log" action to `ConnectionFooterContent`.

## Spec deltas (for PO approval)
- APP_DESIGN 4.8 Repository menu gains "Reconnect to Background Service" (no shortcut). `CommandRegistryTests` menuRows updated.
- APP_DESIGN 4.5.24 (connection footer): attempt number replaced by a countdown; attempt kept in the tooltip only.

# fp-03: on the first launch after an update the app runs plumbd itself

Date: 2026-11-28 · Ticket: fp-03 · Evidence: decisions/verify/V58.md

## The problem
After the app bundle is replaced, macOS refuses the new helper ("Launch Constraint Violation", `needs LWCR update`)
until every process of the new build has quit. The app stops the old daemon (it predates the bundled binary), so
plumbd was down for the whole first session after an update.

## The two fixes V58 names
- (a) The old app unregisters its helper before the update, at Sparkle's will-relaunch point.
- (b) The new app runs plumbd itself for that one session.

## Choice: (b) now, (a) left as a seam
(b) needs no Sparkle, which is not built yet, and it also covers updates that do not go through Sparkle (a Finder
drag, `ditto`, a rebuild in Debug). (a) is a one-line seam comment on `DaemonController.reRegister`; when Sparkle
lands it can add the unregister and the gap may never open, but (b) stays as the safety net.

## How it works
- `DaemonLaunchPlan.next(Facts) -> Step` is a pure function that decides every step of `ensureRunning`
  (register, look, replace an older daemon, register again, stop a leftover copy, run our own copy, finish).
  `DaemonController` only carries the steps out. Unit tests: clients/apple/mac/Tests/DaemonUpdateTests.swift.
- When nothing serves after registering again, the app starts `<bundle>/Contents/Helpers/plumbd` as its own child
  (`OwnDaemon`) with the agent plist's `ProgramArguments`, so it uses the same data folder and socket as the agent.
  The state is the normal `.running(restarted: true)`, which the window shows as the usual "updated" connected state,
  never an offline one.
- The registration is kept. The child gets SIGTERM when the app quits, so on the next launch nothing serves, the
  plan registers the agent again and launchd runs the new helper (V58 measured that this works once the new build's
  processes have all quit).
- A force quit leaves the child running. Its pid and start time are stored in user defaults
  (`PlumbDaemonOwnCopy`), so the next launch recognises it, stops it and hands plumbd back to launchd.
- Under XCTest and under `-PlumbSocket` `ensureRunning` returns `.skipped` before any of this, so tests never
  register or start a process.

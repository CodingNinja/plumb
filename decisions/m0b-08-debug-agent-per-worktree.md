# m0b-08: a Debug agent is per worktree, and test hosts don't register it

**Context.** Several worktrees build Plumb.app with the same bundle id. A LaunchAgent label is unique per user, and agents must never use `~/Library/Application Support/Plumb` (APP_DESIGN §8.9).

**Decision.**
- In every configuration except Release, `Scripts/build-plumbd.sh` makes three changes to the bundled plist:
  - It sets the label to `app.plumb.plumbd.<WT_ID>`.
  - It appends `-data <PLUMB_DATA_DIR or <worktree>/.build/plumb-data>` to plumbd's arguments.
  - It sets `StandardErrorPath` to `<data>/plumbd.log`.
- The plist file name stays `app.plumb.plumbd.plist`, so the app code is the same in every configuration. DaemonController reads `-data` from the bundled plist to find the socket.
- `ensureRunning()` returns `.skipped` when `XCTestConfigurationFilePath` is set, so `make test-mac`, which hosts the unit tests in Plumb.app, never registers a login item.

**Why.** Each worktree gets its own daemon, socket and data, as for every other resource in §8.9. A test run must not leave a background item behind on the developer's Mac.

**Revisit if** UI tests need a live daemon (then register under XCTest too, with the worktree label). Or if Debug apps from several worktrees confuse Background Task Management: the BTM record is keyed by the bundle id, and only one worktree was exercised here.

**Cleanup is required.** Each worktree whose Debug app has been launched leaves a KeepAlive + RunAtLoad agent (`app.plumb.plumbd.<WT_ID>`) and a Background Task Management login item pointing into that worktree's `.build`. Removing the worktree without removing these makes launchd retry a missing binary at every login. Worktree teardown (or a `make daemon-stop` target) must run `launchctl bootout gui/$(id -u)/app.plumb.plumbd.$WT_ID` before the worktree is deleted; see the handoff, Needs.

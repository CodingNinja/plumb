# m6b-04: ShellDemoDaemon waits for plumbd's exit through a termination handler

**Context.** After rebasing on master, `make test-apple-pkg` timed out twice (exit 124) in the PlumbShell package, which this task does not otherwise touch. A sample showed `ShellBackendDemoTests.honestError()` blocked in `ShellDemoDaemon.terminateDaemon()` -> `Process.waitUntilExit()` inside a nested run loop, with no plumbd child left. `ShellDemoDaemon` is an actor: it launches the process on an executor thread with no run loop, so `isRunning` and `waitUntilExit()` never observe the exit. The lead granted the file and chose the fix.

**Decision.** Set `process.terminationHandler` before `run()`; it flips a lock-guarded `ProcessExit` flag. `terminateDaemon()` is async and takes the process before signalling, so repeated or concurrent `stop()` calls are no-ops: SIGTERM, wait up to 5 s on the flag, then SIGKILL and up to 5 s more. `launch()` checks the flag instead of `isRunning`. `deinit` only sends SIGKILL. Nothing calls `waitUntilExit` or `isRunning` any more.

**Why.** Foundation calls the termination handler on its own queue, whatever thread launched the process, so the exit is seen without a run loop. Polling a flag every 20 ms in an async loop stays cancellable and never blocks the actor.

**Revisit if** the PlumbClient demo harness (DemoDaemon) shows the same hang: it may use the same pattern.

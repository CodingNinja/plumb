# lead-17: the PlumbClient test hang was Process.waitUntilExit, not the resubscribe throttle

## Context

On 2026-11-25, `make test-apple-pkg` hung in PlumbClientTests until `SWIFT_TEST_TIMEOUT` (15 min, exit 124) for
m6b-14 and m6b-10. The last line in their logs was the start of "after a reconnect, subscribes are limited to half
of max_inflight at a time" (`resubscribeWaves`). That line is misleading: when stdout is a file, the test helper
buffers it in 8 KiB blocks (m6b-10's log is 8,311 bytes: 119 bytes of build output plus one 8,192-byte block), and
the timeout's kill loses the rest. The last visible line only shows how far the first block got.

## What was measured

- The test run directly through `swiftpm-testing-helper`, 4 loops at once (no SwiftPM lock), load 70-140:
  **17 hangs in about 120 runs**. Each one got a 3 s `sample` before it was killed. **All 17** were stuck in
  `-[NSConcreteTask waitUntilExit]`, in `Daemon.deinit` (requestWaitsForSession 8, refusedStops 3, heartbeat 2,
  backOffUntilBack 2) or `Daemon.kill()` (backOffUntilBack 2). None were in `resubscribeWaves` or in client code.
  plumbd was already gone from the process table, so it had exited and been reaped: `waitUntilExit()` missed the
  exit.
- `resubscribeWaves` alone: 30 of 30 passed before the fix.
- Also seen: `handshakeDeadline` and `helloDeadline` failed 3 times (no hang). The last error was not "timedOut".

## Cause

1. **The hang.** `Process.waitUntilExit()` (and `isRunning`) depend on the calling thread's run loop. Swift
   concurrency threads have none, so under load the exit notification can be lost and the call blocks the thread
   forever. It is a synchronous wait on a cooperative thread, so the suite's `.timeLimit(.minutes(1))` cannot end
   it: the time limit cancels the test task, then waits for it. One backOffUntilBack run did report "Time limit was
   exceeded: 60 s" and still never finished. PlumbShell's demo daemon hit the same cause
   (decisions/m6b-04-shell-demo-daemon-exit.md).
2. **The flaky deadline tests (a real client race).** In `PlumbClient.withDeadline`, the timer cancels the stream,
   and that makes the handshake/hello work throw too (`cancelled` or `connectionLost`). If that error reached
   `group.next()` before the timer's `.timedOut`, the attempt was reported as cancelled or connectionLost instead of
   `ByteStreamError.timedOut`. Back-off behaved the same either way; only the reported error was wrong.

The throttle was also checked for starvation. Every `acquireBindSlot` is paired with a deferred `releaseBindSlot`.
A slot is held only while a subscribe is in flight or during a transient back-off. A lost reply on a live session
holds one slot until the connection ends, because `finish` fails every pending slot. No path was found that leaks
a slot or a waiter.

## Decision

- Tests: a new `ProcessExit` (Tests/PlumbClientTests/ProcessExit.swift) is set as `terminationHandler` before
  `run()`, which Foundation calls on its own queue. `Daemon` and `DemoDaemon` wait on it with deadlines, never
  `waitUntilExit()` or `isRunning`. `kill()` and `terminate()` are async (10 s, then an issue). `deinit` blocks for
  at most 5 s.
- Client: `withDeadline` sets a flag before the timer cancels the stream. If `group.next()` throws after the flag is
  set, the result is `ByteStreamError.timedOut`.
- Client: in `bind`, a stale `connectionLost` no longer clears `subscribing` once a newer session is attached
  (`detach` already cleared it, and a newer bind may own it). Without this, a duplicate subscribe was possible. It
  could not cause a hang.
- `resubscribeWaves` has its own `.timeLimit(.minutes(1))`. `waitUntil` returns at once when the test is cancelled
  (it used to hot-spin until its deadline) and its default deadline is 30 s (lessons rule 9). No assertion was
  changed.

## Result

After the fix: 160 of 160 full-suite runs passed (4 loops at once, load 57-140); `resubscribeWaves` passed 50 of 50
in isolation; `swift test --parallel` passed 5 of 5.

## Revisit if

A PlumbClient test hangs again: take a `sample` of the `swiftpm-testing-helper` process before trusting the log's
last line. PlumbKit's `ReaderDemoDaemon` (Tests/PlumbRenderTests/Support) still calls `waitUntilExit()` and can hang
the same way.

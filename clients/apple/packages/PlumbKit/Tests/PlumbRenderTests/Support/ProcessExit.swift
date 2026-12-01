import Foundation

/// Whether a launched `Process` has exited, set from its `terminationHandler`, which Foundation calls on its own
/// queue whatever thread launched the process. Waits poll this flag with a deadline, never `waitUntilExit()` or
/// `isRunning`: those depend on the calling thread's run loop, and a Swift concurrency thread has none, so under
/// load `waitUntilExit()` missed plumbd's exit and blocked a test thread forever. No time limit could end that
/// test, so `make test-apple-pkg` hung until its 15 min timeout (decisions/lead-17-reconnect-subscribe-hang.md;
/// the same cause as decisions/m6b-04-shell-demo-daemon-exit.md).
final class ProcessExit: @unchecked Sendable {
    // @unchecked: `exited` is only read and written under `lock`.
    private let lock = NSLock()
    private var exited = false

    /// Sets `process.terminationHandler`; call before `process.run()`.
    init(observing process: Process) {
        process.terminationHandler = { [self] _ in markExited() }
    }

    var hasExited: Bool {
        lock.withLock { exited }
    }

    private func markExited() {
        lock.withLock { exited = true }
    }

    /// Waits until the process has exited, `limit` passes or the task is cancelled; true when it exited.
    func wait(upTo limit: Duration) async -> Bool {
        let clock = ContinuousClock()
        let deadline = clock.now + limit
        while !hasExited, clock.now < deadline {
            do {
                try await Task.sleep(for: .milliseconds(10))
            } catch {
                break
            }
        }
        return hasExited
    }

    /// The same, for `deinit`, which cannot await: blocks the calling thread for at most `limit`.
    func waitBlocking(upTo limit: Duration) -> Bool {
        let clock = ContinuousClock()
        let deadline = clock.now + limit
        while !hasExited, clock.now < deadline {
            usleep(10000)
        }
        return hasExited
    }
}

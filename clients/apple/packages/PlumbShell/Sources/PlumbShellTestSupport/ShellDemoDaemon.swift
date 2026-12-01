import Foundation
import PlumbClient
import PlumbShell

/// `plumbd -mode demo` for the shell's integration tests (M7a): starts `$PLUMB_DEMO_PLUMBD` on the committed demo
/// world (`$PLUMB_DEMO_DATA`, else the located `fixtures-demo`) in its own short data directory, waits for the
/// socket, and connects a `PlumbClientShellBackend` that says hello with the app's capabilities.
///
/// Suites skip when `isAvailable` is false (`make test-shell` sets `PLUMB_DEMO_PLUMBD`). Always `stop()` at the end
/// of a test; `deinit` kills a daemon that was left running.
///
/// `startStandalone(fixture:)` starts `$PLUMB_REAL_PLUMBD -mode standalone` on a temporary copy of a real repository
/// (`$PLUMB_REAL_FIXTURE`) instead, for the Real suites (`make test-shell-real`, mp-17); everything else is the same.
public actor ShellDemoDaemon {
    public static let binaryVariable = "PLUMB_DEMO_PLUMBD"
    public static let realBinaryVariable = "PLUMB_REAL_PLUMBD"
    public static let realFixtureVariable = "PLUMB_REAL_FIXTURE"

    private enum Mode {
        case demo(data: URL)
        /// plumbd on `repo`, a private copy of a repository.
        case standalone(repo: URL)
    }

    public enum StartError: Error, CustomStringConvertible {
        case noBinary(String)
        case exited(log: String)
        case noSocket(path: String, log: String)
        case sessionStopped(PlumbStopReason, log: String)
        case notConnected(seconds: Int, log: String)

        public var description: String {
            switch self {
            case let .noBinary(path): "no executable plumbd at \(path)"
            case let .exited(log): "plumbd -mode demo exited early: \(log)"
            case let .noSocket(path, log): "plumbd -mode demo did not open \(path) within 10 s: \(log)"
            case let .notConnected(seconds, log): "the demo session did not connect within \(seconds) s: \(log)"
            case let .sessionStopped(reason, log): "the demo session stopped (\(reason)); plumbd log: \(log)"
            }
        }
    }

    /// How fast the demo timer runs.
    public enum Events: Sendable, Equatable {
        case every(Duration)
        case off

        fileprivate var argument: String {
            switch self {
            case .off: "off"
            case let .every(duration):
                "\(Int(duration.components.seconds * 1000 + duration.components.attoseconds / 1_000_000_000_000_000))ms"
            }
        }
    }

    /// True when a demo plumbd was provided.
    public static var isAvailable: Bool { binary != nil }

    public static var unavailableReason: String { "\(binaryVariable) is not set; run make test-shell" }

    /// True when both a standalone plumbd and a fixture repository were provided (`make test-shell-real`).
    public static var isRealAvailable: Bool { realBinary != nil && realFixture != nil }

    public static var realUnavailableReason: String {
        "\(realBinaryVariable) and \(realFixtureVariable) are not set; run make test-shell-real"
    }

    /// The repository `make test-shell-real` serves, as a folder to copy.
    public static var realFixture: URL? {
        guard let path = ProcessInfo.processInfo.environment[realFixtureVariable], !path.isEmpty else { return nil }
        return URL(fileURLWithPath: path, isDirectory: true)
    }

    static var realBinary: URL? {
        guard let path = ProcessInfo.processInfo.environment[realBinaryVariable], !path.isEmpty else { return nil }
        return URL(fileURLWithPath: path)
    }

    static var binary: URL? {
        guard let path = ProcessInfo.processInfo.environment[binaryVariable], !path.isEmpty else { return nil }
        return URL(fileURLWithPath: path)
    }

    public nonisolated let dataDir: URL
    public nonisolated var socketPath: String { dataDir.appending(path: "run/plumb.sock").path }

    /// The backend every test talks to; it reconnects by itself after `restartDaemon()`.
    public nonisolated let backend: PlumbClientShellBackend

    private let events: Events
    private let failures: [String]
    private let mode: Mode
    private var running: Running?
    private nonisolated var log: URL { dataDir.appending(path: "plumbd.log") }

    /// Starts the daemon and waits until the backend's session is open.
    /// - Parameter failures: `-demo-fail` entries, each `method=plumb_code`.
    public static func start(
        events: Events = .every(.milliseconds(200)),
        failures: [String] = [],
        writeMeta: WriteMetaFactory = WriteMetaFactory()
    ) async throws -> ShellDemoDaemon {
        let daemon = try ShellDemoDaemon(events: events, failures: failures, writeMeta: writeMeta)
        do {
            try await daemon.launch()
            try await daemon.waitUntilConnected()
        } catch {
            await daemon.stop()
            throw error
        }
        return daemon
    }

    /// Copies `fixture` to a temporary folder, starts plumbd -mode standalone on the copy and waits until the
    /// backend's session is open. `repo` is the copy: tests read and may edit it; `stop()` removes it.
    public static func startStandalone(fixture: URL, writeMeta: WriteMetaFactory = WriteMetaFactory()) async throws -> ShellDemoDaemon {
        let copy = URL(fileURLWithPath: NSTemporaryDirectory()).appending(path: "sr-\(UUID().uuidString.prefix(8))")
        try FileManager.default.copyItem(at: fixture, to: copy)
        let daemon = try ShellDemoDaemon(mode: .standalone(repo: copy), events: .off, failures: [], writeMeta: writeMeta)
        do {
            try await daemon.launch()
            try await daemon.waitUntilConnected()
        } catch {
            await daemon.stop()
            throw error
        }
        return daemon
    }

    private nonisolated var isStandalone: Bool {
        if case .standalone = mode {
            true
        } else {
            false
        }
    }

    /// The private copy of the repository plumbd serves (standalone mode only).
    public nonisolated var repoRoot: URL? {
        if case let .standalone(repo) = mode {
            repo
        } else {
            nil
        }
    }

    private init(events: Events, failures: [String], writeMeta: WriteMetaFactory) throws {
        try self.init(mode: .demo(data: DemoFixtures.locate().root), events: events, failures: failures, writeMeta: writeMeta)
    }

    private init(mode: Mode, events: Events, failures: [String], writeMeta: WriteMetaFactory) throws {
        // macOS socket paths are limited to 104 bytes, so the directory name is short.
        dataDir = URL(fileURLWithPath: NSTemporaryDirectory()).appending(path: "sd-\(UUID().uuidString.prefix(8))")
        try FileManager.default.createDirectory(at: dataDir, withIntermediateDirectories: true)
        self.mode = mode
        self.events = events
        self.failures = failures
        let socket = dataDir.appending(path: "run/plumb.sock").path
        backend = PlumbClientShellBackend(
            configuration: PlumbClientShellBackend.configuration(
                for: ShellLaunchOptions(socketPath: socket),
                reconnect: ReconnectPolicy(initialDelay: .milliseconds(50), maximumDelay: .milliseconds(400))
            ),
            writeMeta: writeMeta
        )
    }

    deinit {
        // SIGKILL only: waiting here could block forever (see `ProcessExit`).
        if let running, !running.exit.hasExited {
            Darwin.kill(running.process.processIdentifier, SIGKILL)
        }
        try? FileManager.default.removeItem(at: dataDir)
        if case let .standalone(repo) = mode {
            try? FileManager.default.removeItem(at: repo)
        }
    }

    /// Stops the client, then the daemon (SIGTERM: it closes sessions with 4503 and removes the socket).
    /// Idempotent: a second `stop()` (a test's `defer` after its explicit stop) does nothing.
    public func stop() async {
        await backend.stop()
        await terminateDaemon()
    }

    /// SIGTERM to the daemon only; the backend keeps running and starts its back-off.
    ///
    /// Takes the process first, so concurrent or repeated calls are no-ops. SIGTERM normally ends plumbd at once;
    /// SIGKILL after 5 s so a stuck daemon cannot hang the run, then at most 5 s more for the exit.
    public func terminateDaemon() async {
        guard let running else { return }
        self.running = nil
        running.process.terminate()
        if await running.exit.wait(upTo: .seconds(5)) {
            return
        }
        kill(running.process.processIdentifier, SIGKILL)
        _ = await running.exit.wait(upTo: .seconds(5))
    }

    /// Starts a new daemon process on the same data directory and socket.
    public func restartDaemon() async throws {
        await terminateDaemon()
        try await launch()
    }

    /// The daemon's stderr, for failure messages.
    public nonisolated func daemonLog() -> String {
        (try? String(contentsOf: log, encoding: .utf8)) ?? ""
    }

    private func launch() async throws {
        let binary: URL
        var arguments: [String]
        switch mode {
        case let .demo(data):
            binary = try Self.binary.unwrap(or: StartError.noBinary(Self.unavailableReason))
            arguments = ["-mode", "demo", "-demo-data", data.path, "-data", dataDir.path, "-demo-events", events.argument]
            for failure in failures {
                arguments += ["-demo-fail", failure]
            }
        case let .standalone(repo):
            binary = try Self.realBinary.unwrap(or: StartError.noBinary(Self.realUnavailableReason))
            arguments = ["-mode", "standalone", "-data", dataDir.path, "-repo", repo.path]
        }
        guard FileManager.default.isExecutableFile(atPath: binary.path) else { throw StartError.noBinary(binary.path) }
        let process = Process()
        process.executableURL = binary
        process.arguments = arguments
        process.standardOutput = FileHandle.nullDevice
        FileManager.default.createFile(atPath: log.path, contents: nil)
        process.standardError = try FileHandle(forWritingTo: log)
        // The handler is set before run(): `isRunning` and `waitUntilExit()` depend on the launching thread's run
        // loop, and an actor executor has none, so they never saw plumbd exit and the run hung.
        let exit = ProcessExit()
        process.terminationHandler = { _ in exit.markExited() }
        try process.run()
        running = Running(process: process, exit: exit)
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(isStandalone ? 30 : 10)
        while clock.now < deadline {
            if FileManager.default.fileExists(atPath: socketPath) {
                return
            }
            guard !exit.hasExited else { throw StartError.exited(log: daemonLog()) }
            try await Task.sleep(for: .milliseconds(20))
        }
        throw StartError.noSocket(path: socketPath, log: daemonLog())
    }

    /// How long waitUntilConnected waits: a session that never connects (a reconnect loop under load) fails the
    /// test with the daemon log instead of hanging the whole run.
    static let connectSeconds = 30

    private func waitUntilConnected() async throws {
        await backend.start()
        let backend = backend
        let log = daemonLog
        let connected = try await withThrowingTaskGroup(of: Bool.self) { group in
            group.addTask {
                for await state in await backend.connectionStates() {
                    switch state {
                    case .connected: return true
                    case let .stopped(reason): throw StartError.sessionStopped(reason, log: log())
                    default: continue
                    }
                }
                return false
            }
            group.addTask {
                try await Task.sleep(for: .seconds(Self.connectSeconds))
                return false
            }
            defer { group.cancelAll() }
            return try await group.next() ?? false
        }
        if !connected {
            throw StartError.notConnected(seconds: Self.connectSeconds, log: daemonLog())
        }
    }
}

private extension Optional {
    func unwrap(or error: @autoclosure () -> some Error) throws -> Wrapped {
        guard let self else { throw error() }
        return self
    }
}

/// A launched plumbd and its exit signal.
private struct Running {
    let process: Process
    let exit: ProcessExit
}

/// Set from `Process.terminationHandler`, which Foundation calls on its own queue whatever thread launched the
/// process; waiting polls this flag, never `Process.isRunning`.
private final class ProcessExit: @unchecked Sendable {
    // @unchecked: `exited` is only read and written under `lock`.
    private let lock = NSLock()
    private var exited = false

    var hasExited: Bool {
        lock.withLock { exited }
    }

    func markExited() {
        lock.withLock { exited = true }
    }

    /// Waits until the process has exited, `limit` passes or the task is cancelled; true when it exited.
    func wait(upTo limit: Duration) async -> Bool {
        let clock = ContinuousClock()
        let deadline = clock.now + limit
        while !hasExited, clock.now < deadline {
            do {
                try await Task.sleep(for: .milliseconds(20))
            } catch {
                break
            }
        }
        return hasExited
    }
}

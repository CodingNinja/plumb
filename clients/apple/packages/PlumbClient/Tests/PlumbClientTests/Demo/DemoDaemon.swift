import Foundation
@testable import PlumbClient
import Testing

/// `plumbd -mode demo` for the demo tests (M6a): starts `$PLUMB_DEMO_PLUMBD` on the committed demo world
/// (`$PLUMB_DEMO_DATA`, default `<repo>/fixtures-demo`) with its own short data directory and the demo timer at
/// 200 ms, waits for the socket, connects with the PlumbClient transport and says hello with the app's
/// capabilities. `stop()` (or deinit) stops the client and the daemon. Suites use `DemoDaemon.enabled`, so they
/// skip with a reason when `PLUMB_DEMO_PLUMBD` is unset (`make test-apple-demo` sets it).
final class DemoDaemon {
    static let binaryVariable = "PLUMB_DEMO_PLUMBD"
    static let dataVariable = "PLUMB_DEMO_DATA"

    /// The capabilities the Mac app announces.
    static let capabilities: [ClientCapability] = [.openInEditor, .renderMermaid, .nativeNotifications]

    /// The test trait that skips a suite without a demo plumbd.
    static var enabled: ConditionTrait {
        .enabled(if: binary != nil, "\(binaryVariable) is not set; run make test-apple-demo")
    }

    static var binary: URL? {
        guard let path = ProcessInfo.processInfo.environment[binaryVariable], !path.isEmpty else { return nil }
        return URL(fileURLWithPath: path)
    }

    static var demoData: URL {
        if let path = ProcessInfo.processInfo.environment[dataVariable], !path.isEmpty {
            return URL(fileURLWithPath: path)
        }
        // Tests/PlumbClientTests/Demo/DemoDaemon.swift → repository root.
        var root = URL(fileURLWithPath: #filePath)
        for _ in 0 ..< 8 {
            root.deleteLastPathComponent()
        }
        return root.appendingPathComponent("fixtures-demo")
    }

    let dataDir: URL
    var socketPath: String { dataDir.appendingPathComponent("run/plumb.sock").path }
    private(set) var client: PlumbClient?
    private var process: Process?
    private var exit: ProcessExit?
    private var log: URL { dataDir.appendingPathComponent("plumbd.log") }

    /// A fresh data directory with a short path (macOS socket paths are limited to 104 bytes).
    init() throws {
        dataDir = URL(fileURLWithPath: NSTemporaryDirectory()).appendingPathComponent("pd-\(UUID().uuidString.prefix(8))")
        try FileManager.default.createDirectory(at: dataDir, withIntermediateDirectories: true)
    }

    deinit {
        if let process, let exit, !exit.hasExited {
            Darwin.kill(process.processIdentifier, SIGKILL)
            // Bounded: SIGKILL ends plumbd within milliseconds; a missed exit must never hang the run.
            _ = exit.waitBlocking(upTo: .seconds(5))
        }
        try? FileManager.default.removeItem(at: dataDir)
    }

    /// Launches the daemon, waits for its socket and opens a session; returns the client and the welcome.
    func start(events: String = "200ms") async throws -> (PlumbClient, SessionWelcome) {
        let binary = try #require(Self.binary, "\(Self.binaryVariable) is not set")
        try #require(FileManager.default.isExecutableFile(atPath: binary.path), "no plumbd at \(binary.path)")
        let process = Process()
        process.executableURL = binary
        process.arguments = ["-mode", "demo", "-demo-data", Self.demoData.path, "-data", dataDir.path, "-demo-events", events]
        process.standardOutput = FileHandle.nullDevice
        FileManager.default.createFile(atPath: log.path, contents: nil)
        process.standardError = try FileHandle(forWritingTo: log)
        let exit = ProcessExit(observing: process)
        try process.run()
        self.process = process
        self.exit = exit
        try await waitForSocket(exit)
        let client = PlumbClient(configuration: PlumbClientConfiguration(
            endpoint: .unix(path: socketPath),
            client: ClientInfo(name: "plumb-demo-tests", version: "1.0", platform: "macos", build: "test"),
            capabilities: Self.capabilities,
            features: ["demo"],
            reconnect: ReconnectPolicy(initialDelay: .milliseconds(50), maximumDelay: .milliseconds(400))
        ))
        self.client = client
        await client.start()
        // A deadline, so a session that never opens (a reconnect loop under load) fails with the daemon log
        // instead of hanging the whole test run.
        let welcome = try await withThrowingTaskGroup(of: SessionWelcome?.self) { group in
            group.addTask {
                for await state in await client.states() {
                    switch state {
                    case let .connected(welcome):
                        return welcome
                    case let .stopped(reason):
                        throw PlumbClientError.stopped(reason)
                    default:
                        continue
                    }
                }
                throw PlumbClientError.protocolViolation("the state stream ended before the demo session opened")
            }
            group.addTask {
                try await Task.sleep(for: Self.sessionDeadline)
                return nil
            }
            defer { group.cancelAll() }
            return try await group.next() ?? nil
        }
        guard let welcome else {
            Issue.record("the demo session did not open within \(Self.sessionDeadline); plumbd log: \(daemonLog())")
            throw PlumbClientError.protocolViolation("no demo session within \(Self.sessionDeadline)")
        }
        return (client, welcome)
    }

    /// How long start() waits for the demo session to open.
    static let sessionDeadline: Duration = .seconds(30)

    /// Stops the client, then the daemon (SIGTERM: it closes the session with 4503 and removes the socket).
    func stop() async {
        if let client {
            await client.stop()
            self.client = nil
        }
        guard let process, let exit else { return }
        process.terminate()
        // SIGTERM normally ends plumbd at once; escalate to SIGKILL after 30 s so a stuck daemon cannot hang the run.
        if await !exit.wait(upTo: .seconds(30)) {
            Issue.record("plumbd did not exit within 30 s of SIGTERM; killing it. plumbd log: \(daemonLog())")
            Darwin.kill(process.processIdentifier, SIGKILL)
            _ = await exit.wait(upTo: .seconds(30))
        }
        self.process = nil
        self.exit = nil
    }

    func daemonLog() -> String {
        (try? String(contentsOf: log, encoding: .utf8)) ?? ""
    }

    private func waitForSocket(_ exit: ProcessExit) async throws {
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while clock.now < deadline {
            if FileManager.default.fileExists(atPath: socketPath) {
                return
            }
            try #require(!exit.hasExited, "plumbd -mode demo exited: \(daemonLog())")
            try await Task.sleep(for: .milliseconds(20))
        }
        Issue.record("plumbd -mode demo did not open \(socketPath) within 30 s: \(daemonLog())")
    }
}

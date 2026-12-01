import Foundation
import Testing

/// A real `plumbd` for the integration tests. `make test-apple-pkg` builds it and sets PLUMBD_BIN; without the
/// variable the tests look for `<repo>/.build/bin/plumbd`, and fail (they never skip) if it is missing.
final class Daemon {
    let dataDir: URL
    var socketPath: String { dataDir.appendingPathComponent("run/plumb.sock").path }
    private var process: Process?
    private var exit: ProcessExit?

    static var binary: URL {
        if let path = ProcessInfo.processInfo.environment["PLUMBD_BIN"], !path.isEmpty {
            return URL(fileURLWithPath: path)
        }
        // Tests/PlumbClientTests/Daemon.swift → repository root.
        let root = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
        return root.appendingPathComponent(".build/bin/plumbd")
    }

    /// A fresh data directory with a short path (macOS socket paths are limited to 104 bytes).
    init() throws {
        let base = URL(fileURLWithPath: NSTemporaryDirectory())
        dataDir = base.appendingPathComponent("pc-\(UUID().uuidString.prefix(8))")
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

    /// Launches plumbd and waits until it accepts connections.
    func start() async throws {
        let binary = Self.binary
        try #require(FileManager.default.isExecutableFile(atPath: binary.path), "plumbd not found at \(binary.path); run make test-apple-pkg")
        let process = Process()
        process.executableURL = binary
        process.arguments = ["-data", dataDir.path]
        process.standardOutput = FileHandle.nullDevice
        let log = dataDir.appendingPathComponent("plumbd-\(UUID().uuidString.prefix(4)).log")
        FileManager.default.createFile(atPath: log.path, contents: nil)
        process.standardError = try FileHandle(forWritingTo: log)
        let exit = ProcessExit(observing: process)
        try process.run()
        self.process = process
        self.exit = exit
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while clock.now < deadline {
            if Self.accepts(socketPath) {
                return
            }
            try #require(!exit.hasExited, "plumbd exited: \((try? String(contentsOf: log, encoding: .utf8)) ?? "")")
            try await Task.sleep(for: .milliseconds(20))
        }
        Issue.record("plumbd did not open \(socketPath) within 30 s")
    }

    /// SIGTERM: plumbd closes every session with 4503 and removes the socket. A plumbd still running 30 s later is
    /// killed and fails the test.
    func terminate() async {
        guard let process, let exit else { return }
        process.terminate()
        if await !exit.wait(upTo: .seconds(30)) {
            Issue.record("plumbd did not exit within 30 s of SIGTERM; killing it")
            Darwin.kill(process.processIdentifier, SIGKILL)
            _ = await exit.wait(upTo: .seconds(30))
        }
        self.process = nil
        self.exit = nil
    }

    /// SIGKILL: connections drop without a close frame and the socket file stays behind.
    func kill() async {
        guard let process, let exit else { return }
        Darwin.kill(process.processIdentifier, SIGKILL)
        if await !exit.wait(upTo: .seconds(30)) {
            Issue.record("plumbd did not exit within 30 s of SIGKILL")
        }
        self.process = nil
        self.exit = nil
    }

    private static func accepts(_ path: String) -> Bool {
        let fd = socket(AF_UNIX, SOCK_STREAM, 0)
        guard fd >= 0 else { return false }
        defer { close(fd) }
        var address = sockaddr_un()
        address.sun_family = sa_family_t(AF_UNIX)
        let bytes = Array(path.utf8)
        guard bytes.count < MemoryLayout.size(ofValue: address.sun_path) else { return false }
        withUnsafeMutableBytes(of: &address.sun_path) { raw in
            raw.copyBytes(from: bytes)
            raw[bytes.count] = 0
        }
        let result = withUnsafePointer(to: &address) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { connect(fd, $0, socklen_t(MemoryLayout<sockaddr_un>.size)) }
        }
        return result == 0
    }
}

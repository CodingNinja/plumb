import Foundation
import PlumbClient
import Testing
@testable import PlumbIntelligence

/// The worker against a real plumbd (built by `make test-apple-pkg` or `go build -o .build/bin/plumbd ./cmd/plumbd`):
/// register, subscribe, claim, complete over plumb.v1, then the stored hypothesis read back. The model is scripted,
/// so this checks the wire, not the model.
@Suite("Worker against plumbd", .enabled(if: PlumbdProcess.binary != nil))
struct PlumbdWorkerTests {
    @Test func aRequestedAnswerComesBackAsAHypothesis() async throws {
        let repo = URL(fileURLWithPath: NSTemporaryDirectory()).appendingPathComponent("pir-\(UUID().uuidString.prefix(8))")
        try FileManager.default.createDirectory(at: repo.appendingPathComponent("docs"), withIntermediateDirectories: true)
        try "# Sync\n\nThe sync engine sends events to every client. It retries three times.\n"
            .write(to: repo.appendingPathComponent("docs/sync.md"), atomically: true, encoding: .utf8)
        defer { try? FileManager.default.removeItem(at: repo) }
        let daemon = try PlumbdProcess(repo: repo)
        defer { daemon.kill() }
        try await daemon.waitUntilServing()

        let client = PlumbClient(configuration: PlumbClientConfiguration(
            endpoint: .unix(path: daemon.socketPath), client: ClientInfo(name: "pi-test", version: "0", platform: "macos", build: "0")
        ))
        let answer = AIJobOutcome(status: .ok, output: AIOutput(answer: AICitedAnswer(
            sentences: [AICitedSentence(text: "The sync engine sends events to every client.", sources: [0])], insufficient: false
        )))
        let worker = OnDeviceAIWorker(transport: PlumbClientWorkerTransport(client: client), runner: ScriptedRunner(outcome: answer),
                                      probe: FixedProbe(), signals: FixedSignals(), generation: "fm-26.4", tick: .seconds(3600))
        await worker.start()

        let deadline = ContinuousClock.now + .seconds(30)
        var repoID: String?
        var result: AISubjectResult?
        let subject = AISubject(kind: "area", id: "docs")
        while ContinuousClock.now < deadline, result == nil {
            if repoID == nil { repoID = try? await client.api.reposList(ReposListParams()).repos.first?.repoID }
            if let repoID {
                _ = try? await client.api.aiRequest(AiRequestParams(repoID: repoID, task: .answerCite, subject: subject))
                let got = try? await client.api.aiResultsGet(AiResultsGetParams(repoID: repoID, subject: subject))
                result = got?.results.first { $0.task == .answerCite && $0.status == .ok }
            }
            if result == nil { try await Task.sleep(for: .milliseconds(200)) }
        }
        await worker.stop()
        await client.stop()
        let r = try #require(result, "no answer within 30 s")
        #expect(r.basis == "hypothesis" && r.bytesSent == 0 && r.modelGeneration == "fm-26.4")
        #expect(r.output?.answer?.sentences.first?.text == "The sync engine sends events to every client.")
    }
}

/// A plumbd of the test's own on a fresh data directory, serving one folder repository.
final class PlumbdProcess: @unchecked Sendable {
    static var binary: URL? {
        let env = ProcessInfo.processInfo.environment
        let root = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent() // Tests/PlumbIntelligenceTests/<file> → the repository root
        let candidates: [String?] = [env["PLUMBD_BIN"], env["PLUMB_DEMO_PLUMBD"].map { root.appendingPathComponent($0).path },
                          root.appendingPathComponent(".build/bin/plumbd").path]
        return candidates.compactMap { $0 }.filter { !$0.isEmpty && FileManager.default.isExecutableFile(atPath: $0) }
            .first.map(URL.init(fileURLWithPath:))
    }

    let dataDir: URL
    var socketPath: String { dataDir.appendingPathComponent("run/plumb.sock").path }
    private let process = Process()

    init(repo: URL) throws {
        dataDir = URL(fileURLWithPath: NSTemporaryDirectory()).appendingPathComponent("pid-\(UUID().uuidString.prefix(8))")
        try FileManager.default.createDirectory(at: dataDir, withIntermediateDirectories: true)
        process.executableURL = try #require(Self.binary)
        process.arguments = ["-data", dataDir.path, "-repo", repo.path]
        process.standardOutput = FileHandle.nullDevice
        process.standardError = FileHandle.nullDevice
        process.terminationHandler = { _ in } // never waitUntilExit (lessons rule 10)
        try process.run()
    }

    func waitUntilServing() async throws {
        let deadline = ContinuousClock.now + .seconds(30)
        while ContinuousClock.now < deadline {
            if FileManager.default.fileExists(atPath: socketPath) { return }
            try #require(process.isRunning, "plumbd exited")
            try await Task.sleep(for: .milliseconds(20))
        }
        Issue.record("plumbd did not open its socket within 30 s")
    }

    func kill() {
        if process.isRunning { Darwin.kill(process.processIdentifier, SIGKILL) }
        try? FileManager.default.removeItem(at: dataDir)
    }
}

import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private extension Trait where Self == ConditionTrait {
    static var demoDaemon: Self {
        .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason))
    }
}

/// The Annotations pane's model through the real PlumbClient against `plumbd -mode demo`.
@MainActor
@Suite("AnnotationsSettings demo daemon", .serialized, .timeLimit(.minutes(5)), .demoDaemon)
struct AnnotationsSettingsDemoTests {
    @Test("status, preview, export, list and revoke round trip")
    func exportAndRevoke() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let model = AnnotationsSettingsModel(backend: daemon.backend)
        await model.reload()
        #expect(model.phase == .ready)
        let status = try #require(model.status)
        #expect(status.repoFile.path == ".plumb/annotations.json")
        guard case let .ready(list) = model.annotations else { Issue.record("rules not loaded"); return }
        #expect(!list.rules.isEmpty)

        await model.loadPreview()
        guard case let .preview(preview) = model.exportSheet else { Issue.record("no preview: \(String(describing: model.exportSheet))"); return }
        #expect(!preview.unchanged, "the demo's shared file lacks the verifications")
        #expect(preview.lines.contains { $0.op == .add })
        await model.runExport(preview)
        guard case .done = model.exportSheet else { Issue.record("export: \(String(describing: model.exportSheet))"); return }
        await model.loadPreview()
        guard case let .preview(after) = model.exportSheet else { Issue.record("no second preview"); return }
        #expect(after.unchanged, "after exporting, nothing is left to export")

        let first = try #require(list.rules.first)
        await model.runRevoke(.rule(first))
        #expect(model.revocation == nil)
        guard case let .ready(next) = model.annotations else { Issue.record("rules not reloaded"); return }
        #expect(next.rules.count == list.rules.count - 1)
    }

    @Test("the ledger exports, then an import of the same file adds nothing")
    func ledgerRoundTrip() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let model = AnnotationsSettingsModel(backend: daemon.backend)
        let path = FileManager.default.temporaryDirectory.appendingPathComponent("plumb-an07-\(UUID().uuidString).jsonl").path
        await model.runExportLedger(to: path)
        guard case let .exported(saved) = model.ledger else { Issue.record("export: \(model.ledger)"); return }
        #expect(saved.rows > 0)
        await model.runCheckImport(of: path)
        guard case let .readyToImport(_, result) = model.ledger else { Issue.record("check: \(model.ledger)"); return }
        #expect(result.imported == 0 && result.conflicts.isEmpty)
        try? FileManager.default.removeItem(atPath: path)
    }
}

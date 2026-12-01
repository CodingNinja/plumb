import AppKit
import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import SwiftUI
import Testing

/// Draws the Documents screen in each view, light and dark, to PNG for review (design/Renders/documents/). Only when
/// `PLUMB_RENDER_DOCUMENTS` is set (`1` means the repository's design/Renders/documents): the renders are for people
/// to look at, not references. The window toolbar is not part of what is drawn.
@MainActor
@Suite("Documents renders")
struct DocumentsRenderTests {
    private static var outputFolder: URL? {
        guard let value = ProcessInfo.processInfo.environment["PLUMB_RENDER_DOCUMENTS"], !value.isEmpty else { return nil }
        if value != "1" { return URL(fileURLWithPath: value, isDirectory: true) }
        var url = URL(fileURLWithPath: #filePath)
        for _ in 0 ..< 8 { url.deleteLastPathComponent() }
        return url.appending(path: "design/Renders/documents", directoryHint: .isDirectory)
    }

    private static let now = Date(timeIntervalSince1970: 1_800_000_000)

    private static func doc(
        _ path: String, _ title: String, _ summary: String, intent: String?, authority: String? = nil, freshness: String? = nil,
        validity: String? = nil, days: Double? = nil, words: Int64 = 800, author: String? = "Claude Code"
    ) -> DocumentRow {
        var row = DocumentRow(docUID: "d_\(path)", path: path, title: title, kind: "markdown", sizeBytes: words * 6)
        row.summary = summary
        row.words = words
        row.intent = intent.map { Intent(rawValue: $0) }
        row.authority = authority.map { AuthorityLabel(rawValue: $0) }
        row.freshness = freshness.map { FreshnessBand(rawValue: $0) }
        row.validity = validity.map { ValidityState(rawValue: $0) }
        row.lastChangedAt = days.map { now.addingTimeInterval(-$0 * 86400) }
        row.lastAuthor = author.map { ActorInfo(kind: $0 == "You" ? .human : .agent, name: $0, isYou: $0 == "You" ? true : nil) }
        return row
    }

    static let rows: [DocumentRow] = [
        doc("docs/engine/ENGINE_ARCHITECTURE.md", "Engine Architecture", "Engine control flow and the separation between the gateway and the controller, with the CAN bus as the only shared state.", intent: "architecture", authority: "source_of_truth", freshness: "drifting", validity: "verified_current", days: 21, words: 3120, author: "You"),
        doc("docs/engine/ARCHITECTURE_NEW.md", "Architecture New", "An earlier draft of the engine layout, kept for reference.", intent: "architecture", authority: "superseded", freshness: "stale", days: 210, words: 1400),
        doc("docs/architecture/FINAL_V2.md", "Architecture Final v2", "Proposal: an event-driven telemetry redesign that replaces polling with subscriptions.", intent: "architecture", authority: "proposal", freshness: "fresh", days: 2, words: 2210),
        doc("docs/specs/TRIM_CONTROL.md", "Trim Control", "The engine broadcasts trim position at 10 Hz using CAN identifier 0x1F201. Each frame carries a 16-bit position and a status byte.", intent: "specification", authority: "source_of_truth", freshness: "fresh", validity: "verified_current", days: 1, words: 3120),
        doc("docs/specs/CALIBRATION.md", "Calibration", "How the controller persists calibration across restarts, and what happens when the stored value is out of range.", intent: "specification", freshness: "drifting", validity: "drifted", days: 40, words: 900),
        doc("docs/decisions/ADR-12-event-subscriptions.md", "ADR 12: Event subscriptions", "Replace polling with CAN event subscriptions. Deferred until hardware support is established.", intent: "decision", authority: "current", freshness: "fresh", days: 9, words: 640, author: "You"),
        doc("docs/investigations/BLE_RELAY.md", "BLE mesh relay", "Notes on whether a BLE mesh can relay telemetry when the main bus is down. Hypotheses only.", intent: "investigation", authority: "working_notes", freshness: "stale", days: 130, words: 1750, author: "Codex"),
        doc("docs/investigations/STORAGE.md", "Storage options", "Comparing PostgreSQL and an embedded store for the telemetry archive.", intent: "investigation", authority: "working_notes", freshness: "drifting", days: 33, words: 1200, author: "Codex"),
        doc("docs/plans/Q4_PLAN.md", "Q4 plan", "The work planned for the fourth quarter: gateway rewrite, trim presets, and the telemetry service.", intent: "plan", freshness: "fresh", days: 5, words: 700),
        doc("docs/guides/SETUP.md", "Set up a bench", "Install the toolchain, flash the controller and run the first capture.", intent: "guide_setup", authority: "current", freshness: "fresh", days: 14, words: 1100, author: "You"),
        doc("AGENTS.md", "Agent instructions", "Rules for coding agents working in this repository: build, test, and what not to touch.", intent: "agent_instructions", authority: "source_of_truth", freshness: "fresh", validity: "verified_current", days: 3, words: 420),
        doc("README.md", "Telltale", "Telltale watches an engine's CAN bus and keeps the documentation in step with the code.", intent: "readme", authority: "current", freshness: "fresh", days: 11, words: 560, author: "You"),
        doc("notes/scratch.md", "Scratch", "", intent: nil, days: nil, words: 40, author: nil),
        doc("notes/ideas.md", "Ideas", "Loose thoughts that have not been sorted yet.", intent: nil, days: 400, words: 300, author: "You"),
    ]

    private func model() async throws -> DocumentsModel {
        let backend = LibraryTestBackend(documents: LibraryFixtures.documents(Self.rows))
        let model = DocumentsModel(scope: LibraryFixtures.scope, backend: backend)
        model.start()
        #expect(await eventually { model.phase == .ready && !model.layout.groups.isEmpty || model.phase == .ready && model.rows.count == Self.rows.count })
        return model
    }

    private func destination(_ model: DocumentsModel, _ edit: (inout DocumentsViewOptions) -> Void = { _ in }) async -> DocumentsDestination {
        var options = DocumentsViewOptions()
        edit(&options)
        model.setOptions(options, now: Self.now)
        await model.settled()
        _ = await eventually { model.layout.options == options }
        return DocumentsDestination(model: model, repoName: "telltale", documentOpening: nil, localRoot: "/tmp/telltale", now: Self.now, forcedOptions: options)
    }

    @Test("render the views")
    func render() async throws {
        guard let folder = Self.outputFolder else { return }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let model = try await model()
        let views: [(String, (inout DocumentsViewOptions) -> Void)] = [
            ("cards-grouped", { $0.mode = .cards; $0.groupBy = .kind }),
            ("cards-summary-none", { $0.mode = .cards; $0.groupBy = .trust; $0.summaryLines = 0 }),
            ("cards-by-changed", { $0.mode = .cards; $0.groupBy = .lastChanged; $0.summaryLines = 1 }),
            ("list-grouped", { $0.mode = .list; $0.groupBy = .kind; $0.summaryLines = 1 }),
            ("list-flat", { $0.mode = .list; $0.groupBy = .none; $0.summaryLines = 0; $0.sortKey = .lastChanged; $0.ascending = false }),
            ("folders", { $0.mode = .folders; $0.summaryLines = 0 }),
        ]
        for (name, edit) in views {
            // One view at a time: the model holds the layout of the options last set.
            let view = await destination(model, edit)
            for (mode, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
                let png = try Self.png(of: view, size: CGSize(width: 1100, height: 760), appearance: appearance)
                try png.write(to: folder.appending(path: "\(name)-\(mode).png"))
            }
        }

        let empty = DocumentsModel(scope: LibraryFixtures.scope, backend: LibraryTestBackend())
        empty.start()
        _ = await eventually { empty.phase == .ready }
        let emptyView = DocumentsDestination(model: empty, repoName: "telltale", documentOpening: nil)
        let indexing = DocumentsModel(scope: LibraryFixtures.scope, backend: LibraryTestBackend())
        indexing.phase = .loading
        indexing.isWaitingForFirstIndex = true
        indexing.indexing = IndexProgress(repoID: "r_1", phase: IndexPhase(rawValue: "scan"), done: 412, total: 2300)
        let failed = DocumentsModel(scope: LibraryFixtures.scope, backend: LibraryTestBackend())
        failed.phase = .failed(.connectionLost)
        let states: [(String, DocumentsDestination)] = [
            ("empty", emptyView),
            ("indexing", DocumentsDestination(model: indexing, repoName: "telltale", documentOpening: nil)),
            ("offline", DocumentsDestination(model: failed, repoName: "telltale", documentOpening: nil)),
        ]
        for (name, view) in states {
            for (mode, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
                let png = try Self.png(of: view, size: CGSize(width: 760, height: 460), appearance: appearance)
                try png.write(to: folder.appending(path: "\(name)-\(mode).png"))
            }
        }
        model.stop()
        empty.stop()
    }

    static func png(of view: some View, size: CGSize, appearance name: NSAppearance.Name) throws -> Data {
        let appearance = try #require(NSAppearance(named: name))
        let host = NSHostingView(rootView: view.frame(width: size.width, height: size.height).background(Color(nsColor: .windowBackgroundColor)))
        host.appearance = appearance
        host.frame = CGRect(origin: .zero, size: size)
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.titled], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        window.contentView = host
        host.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.8))
        host.layoutSubtreeIfNeeded()
        let bitmap = try #require(host.bitmapImageRepForCachingDisplay(in: host.bounds))
        host.cacheDisplay(in: host.bounds, to: bitmap)
        window.close()
        return try #require(bitmap.representation(using: .png, properties: [:]))
    }
}

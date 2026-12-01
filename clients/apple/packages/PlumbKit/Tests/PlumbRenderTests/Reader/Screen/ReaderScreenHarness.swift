import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// A session over fixtures-demo that renders with the real RenderService, a fixed clock, and in-memory positions.
@MainActor
struct ScreenHarness {
    let backend: FixtureReaderBackend
    let session: ReaderSession
    let clock: FakeReaderClock

    init(aiAvailable: Bool = true, context: RenderContext = .standard) throws {
        let backend = try FixtureReaderBackend()
        let clock = FakeReaderClock(DSSnapshotEnvironment.now)
        self.backend = backend
        self.clock = clock
        session = ReaderSession(
            backend: backend,
            renderer: RenderService(),
            extensions: .core,
            positions: MemoryReadingPositionStore(),
            clock: clock,
            context: context,
            aiAvailable: aiAvailable
        )
    }

    /// Opens a document with no live snapshot: a staged update could otherwise change the state under a snapshot (the
    /// subscription's first snapshot would replace an edited documents.get at the first scroll stop).
    func open(_ docUID: String) async {
        await backend.setAutoSnapshot(false)
        await session.open(scope: DemoDocs.scope, docUID: docUID)
        await session.settled()
    }

    /// findings.list answers with the `quality.empty_document` finding (fixtures-demo has no recording for it).
    func answerEmptyDocumentFinding() async throws {
        let row = try CoreFixtures.decode(FindingDetail.self, "responses/shell/findings.get/\(DemoDocs.ratesFinding).json")
        var edited = row.finding
        edited.ruleID = "quality.empty_document"
        edited.title = "Empty document"
        edited.severity = .low
        let finding = edited
        let counts = FindingCounts(
            confirmed: 1, suspected: 0, historical: 0, intentionalException: 0, dismissed: 0, verifiedCorrect: 0, resolved: 0, suppressed: 0
        )
        await backend.on("findings.list", FindingsListParams.self) { _ in
            FindingsListResult(findings: [finding], counts: counts, nextCursor: nil, meta: row.meta)
        }
    }

    func screen(actions: ReaderScreenActions = .none) -> ReaderScreen {
        ReaderScreen(session: session, extensions: .core, actions: actions, clock: clock)
    }

    /// documents.get for a fixture, edited by `change`.
    static func detail(_ docUID: String, change: (inout DocumentDetail) -> Void = { _ in }) async throws -> DocumentDetail {
        var detail = try await FixtureReaderBackend().documentsGet(DocumentsGetParams(scope: DemoDocs.scope, docUID: docUID))
        change(&detail)
        return detail
    }
}

/// The snapshot environment SwiftUI components read: mode overrides, locale, time zone and calendar.
extension View {
    @MainActor
    func snapshotEnvironment(_ mode: DSSnapshotMode) -> some View {
        environment(\.dsOverrides, mode.overrides)
            .environment(\.locale, DSSnapshotEnvironment.locale)
            .environment(\.timeZone, DSSnapshotEnvironment.timeZone)
            .environment(\.calendar, DSSnapshotEnvironment.calendar)
    }
}

/// Snapshots a screen, waiting until the text view has installed what the session holds (the install runs off the main
/// actor, so the picture would otherwise be taken before the text arrives). The wait returns the moment it is installed.
@MainActor
func assertScreenSnapshot(
    _ screen: some View,
    named name: String,
    size: CGSize,
    expectsText: Bool,
    fileID: StaticString = #fileID,
    filePath: StaticString = #filePath,
    testName: String = #function,
    line: UInt = #line,
    column: UInt = #column
) async {
    var hosted: [DSSnapshotMode: NSHostingView<AnyView>] = [:]
    for mode in DSSnapshotMode.allCases {
        let view = NSHostingView(rootView: AnyView(screen.snapshotEnvironment(mode)))
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = mode.appearance
        window.colorSpace = .sRGB
        view.frame = CGRect(origin: .zero, size: size)
        window.contentView = view
        view.layoutSubtreeIfNeeded()
        if expectsText {
            let installed = await waitUntil("text installed", timeout: .seconds(30)) {
                view.layoutSubtreeIfNeeded()
                let readers = TextKitHarness.descendants(of: view, as: ReaderTextView.self)
                return readers.first.map { $0.installedBlocks > 0 } ?? false
            }
            if !installed {
                Issue.record("the reader text never installed for \(name) in \(mode.rawValue)")
            }
        }
        window.contentView = nil
        window.close()
        hosted[mode] = view
    }
    assertDSSnapshot(
        of: { mode in hosted[mode] ?? NSView() },
        named: name, size: size, fileID: fileID, filePath: filePath, testName: testName, line: line, column: column
    )
}

import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// The Thread pane (with diffs, selected, empty, loading, failed) and each hover peek, in the four appearance modes.
@MainActor
@Suite("Thread snapshots")
struct ThreadSnapshotTests {
    private static let paneSize = CGSize(width: 340, height: 640)

    private func snapshot(_ view: some View, named name: String, size: CGSize, testName: String = #function, line: UInt = #line) async {
        for mode in DSSnapshotMode.allCases {
            assertDSSnapshot(of: view, named: name, size: size, modes: [mode], testName: testName, line: line)
            await Task.yield()
        }
    }

    private func model(
        items: ((RenderDocument) -> [ImplementationItem])? = nil,
        failing: Bool = false,
        indexing: IndexProgress? = nil,
        reading offset: Int? = nil,
        scope: ThreadScope = .allSections
    ) async throws -> ThreadModel {
        // The real render service, so the headings read as the document's own words (the pass-through builder shows ids).
        let backend = try FixtureReaderBackend()
        let session = ReaderSession(
            backend: backend, renderer: RenderService(), positions: MemoryReadingPositionStore(), clock: FakeReaderClock(),
            context: .standard, aiAvailable: true
        )
        await session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme)
        await session.settled()
        let document = try #require(session.document)
        if failing {
            // Every read fails: the pane reads again each time it appears (once per snapshot mode), and once the
            // failures ran out a later mode drew the demo list instead (a flaky picture, fp-06d).
            await backend.failNext("documents.implementation", rpcError(.unavailable, key: "error.unavailable", retryable: true), times: 100)
        } else {
            let rows = items?(document) ?? ThreadFixtures.spread(over: document)
            await backend.on("documents.implementation", DocumentsImplementationParams.self) { params in
                guard let indexing else { return ThreadFixtures.result(rows, anchor: params.anchor) }
                return ImplementationResult(
                    anchor: nil, items: [], nextCursor: nil,
                    meta: ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: true, indexing: indexing)
                )
            }
        }
        let suite = "thread-snapshots-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite) ?? .standard
        defaults.removePersistentDomain(forName: suite)
        let model = ThreadModel(
            session: session, textTarget: ThreadTextTarget(setHits: { _ in }, scrollTo: { _ in true }), defaults: defaults
        )
        model.scope = scope
        if let offset { model.follow(sourceOffset: offset) }
        await model.load()
        Self.alive.append(session)
        return model
    }

    /// The session must outlive the model's panels while the snapshot draws.
    private static var alive: [ReaderSession] = []

    private func pane(_ model: ThreadModel, height: CGFloat = ThreadSnapshotTests.paneSize.height) -> some View {
        ThreadPaneView(model: model)
            .frame(width: Self.paneSize.width, height: height, alignment: .topLeading)
            .background(Color.ds.bgContent)
    }

    /// The whole document, grouped, the reader in the third section: that group is highlighted.
    @Test func threadOfTheWholeDocumentWithTheReadersSectionHighlighted() async throws {
        let model = try await model(reading: 700)
        let size = CGSize(width: Self.paneSize.width, height: 1100)
        await snapshot(pane(model, height: size.height), named: "thread-full", size: size)
    }

    @Test func threadWithASelectedSymbolAndItsParagraphs() async throws {
        let model = try await model()
        model.select(model.allGroups[0].rows[0])
        await snapshot(pane(model), named: "thread-selected", size: Self.paneSize)
    }

    @Test func threadFilteredToThisSection() async throws {
        let model = try await model(reading: 300, scope: .thisSection)
        await snapshot(pane(model, height: 420), named: "thread-this-section", size: CGSize(width: Self.paneSize.width, height: 420))
    }

    @Test func threadOfASectionWithNoCode() async throws {
        // One row, discussed only under the third heading, and the reader is in the first section.
        let model = try await model(items: { document in
            var item = ThreadFixtures.items(blocks: [])[1]
            item.blockIds = [ThreadOutline(document: document).entries[2].id]
            return [item]
        }, scope: .thisSection)
        await snapshot(pane(model, height: 360), named: "thread-empty-section", size: CGSize(width: Self.paneSize.width, height: 360))
    }

    @Test func threadOfADocumentWithNoCode() async throws {
        let model = try await model(items: { _ in [] })
        await snapshot(pane(model, height: 360), named: "thread-empty", size: CGSize(width: Self.paneSize.width, height: 360))
    }

    @Test func threadWhileIndexing() async throws {
        let model = try await model(indexing: IndexProgress(repoID: "r", phase: .parse, done: 412, total: 2300))
        await snapshot(pane(model, height: 260), named: "thread-indexing", size: CGSize(width: Self.paneSize.width, height: 260))
    }

    @Test func threadAfterAFailure() async throws {
        let failed = try await model(failing: true)
        let shows = { () -> String in
            switch failed.content {
            case .failed: "failed"
            case .loading: "loading"
            default: "other"
            }
        }()
        #expect(shows == "failed", "after a failed read the pane says so, with Try Again")
        // Known gap (fp-06d): the picture still shows "Reading the implementation...". The pane reads again when it
        // appears (`.task(id: loadKey)`), which clears the failure, and the picture is drawn while that read runs.
        await snapshot(pane(failed, height: 200), named: "thread-failed", size: CGSize(width: Self.paneSize.width, height: 200))
    }

    // MARK: Hover peeks

    private func peek(_ content: HoverPeekContent) -> some View {
        HoverPeekView(content: content)
            .background(Color.ds.bgContent)
    }

    @Test func codePeekWithAMiniDiff() async {
        await snapshot(
            peek(.code(HoverPeekContent.code(ThreadFixtures.codePeek(symbol: "TrimGovernor")))),
            named: "peek-code-diff",
            size: CGSize(width: HoverPeekView.width, height: 250)
        )
    }

    @Test func codePeekWithoutChanges() async {
        await snapshot(
            peek(.code(HoverPeekContent.code(ThreadFixtures.codePeek(changed: false)))),
            named: "peek-code",
            size: CGSize(width: HoverPeekView.width, height: 220)
        )
    }

    @Test func documentCardPeek() async {
        let card = HoverPeekContent.card(InspectorFixtures.richDetail)
        await snapshot(peek(.document(card)), named: "peek-doc", size: CGSize(width: HoverPeekView.width, height: 230))
    }

    @Test func footnotePeek() async {
        await snapshot(
            peek(.footnote("Measured on the bench rig at 50 Hz with the governor limit doubled; the field value is lower.")),
            named: "peek-footnote", size: CGSize(width: HoverPeekView.width, height: 120)
        )
    }

    @Test func peekThatSaysTheTextIsNotThere() async {
        await snapshot(peek(.notice(ReaderCatalog.required("peek.notAvailable"))), named: "peek-notice", size: CGSize(width: HoverPeekView.width, height: 100))
    }
}

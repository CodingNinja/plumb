import Foundation
import os
import PlumbClient
@testable import PlumbRender
import Testing

@Suite("ReaderSession paging, size and position")
@MainActor
struct ReaderSessionPagingTests {
    @Test func laterPagesAreFetchedWithTheCursorAndAppendedWithoutReflow() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await session.open(scope: DemoDocs.scope, docUID: DemoDocs.longDoc)
        #expect(session.state == .loaded)
        let generation = session.layoutGeneration
        let firstBlocks = try #require(session.document).blocks.prefix(400).map(\.id)
        await session.settled()
        let document = try #require(session.document)
        #expect(document.blocks.count == 2188)
        #expect(document.isComplete)
        // Appending never replaces the document, so the view keeps its place.
        #expect(session.layoutGeneration == generation)
        #expect(Array(document.blocks.prefix(400).map(\.id)) == firstBlocks)
        let renders = await harness.backend.calls.filter { $0.method == "documents.render" }
        #expect(renders.map(\.cursor) == [nil, "400", "800", "1200", "1600", "2000"])
        // Every later page names the content version the first page answered with.
        #expect(Set(renders.dropFirst().map(\.contentOid)) == [document.id.contentOid])
        #expect(harness.renderer.record.builds == 1)
        #expect(harness.renderer.record.appends == 5)
    }

    @Test func aFailedPageStopsPagingAndResumeFinishesIt() async throws {
        let harness = try ReaderHarness()
        let failing = OSAllocatedUnfairLock(initialState: true)
        let backend = harness.backend
        await backend.onRender { params in
            if params.cursor == "800", failing.withLock({ $0 }) {
                throw PlumbClientError.connectionLost(WebSocketCloseInfo(code: 1006, reason: "gone", byPeer: true))
            }
            return try await FixtureReaderBackend().documentsRender(params)
        }
        await harness.open(DemoDocs.longDoc)
        let session = harness.session
        #expect(session.document?.blocks.count == 800)
        #expect(session.pagingError?.kind == .connectionLost)
        #expect(session.state == .loaded)
        failing.withLock { $0 = false }
        session.resumePaging()
        await session.settled()
        #expect(session.document?.blocks.count == 2188)
        #expect(session.pagingError == nil)
    }

    @Test func textSizeStepsThroughThirteenToTwentyOneAndRebuilds() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let session = harness.session
        #expect(session.baseSize == 15)
        #expect(session.isDefaultTextSize)
        let generation = session.layoutGeneration
        session.increaseTextSize()
        await session.settled()
        // The rebuild finishes in the background; wait for its result (up to 30 s) rather than assume it is in.
        _ = await waitUntil("rebuild at 16") {
            session.layoutGeneration == generation + 1 && harness.renderer.record.contexts.last?.baseSize == 16
                && session.document?.blocks.count == 8
        }
        #expect(session.baseSize == 16)
        #expect(session.textSizeDescription == "16 points")
        #expect(session.layoutGeneration == generation + 1)
        #expect(harness.renderer.record.contexts.last?.baseSize == 16)
        #expect(session.document?.blocks.count == 8)
        for _ in 0 ..< 10 {
            session.increaseTextSize()
        }
        #expect(session.baseSize == 21)
        #expect(!session.canIncreaseTextSize)
        session.resetTextSize()
        #expect(session.baseSize == 15)
        for _ in 0 ..< 10 {
            session.decreaseTextSize()
        }
        #expect(session.baseSize == 13)
        #expect(!session.canDecreaseTextSize)
        await session.settled()
        _ = await waitUntil("rebuild at 13") { harness.renderer.record.contexts.last?.baseSize == 13 }
        #expect(harness.renderer.record.contexts.last?.baseSize == 13)
    }

    @Test func theStyleRebuildsAndAnUnchangedChoiceDoesNot() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let builds = harness.renderer.record.builds
        harness.session.setStyle(.technical)
        await harness.session.settled()
        #expect(harness.renderer.record.builds == builds)
        harness.session.setStyle(.editorial)
        await harness.session.settled()
        #expect(harness.renderer.record.builds == builds + 1)
        #expect(harness.renderer.record.contexts.last?.style == .editorial)
        #expect(harness.session.context.style.localizedName == "Editorial")
    }

    @Test func textSizeChangeKeepsTheReadingPositionBySourceOffset() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let session = harness.session
        let block = try #require(session.document?.blocks[4])
        session.updateReadingPosition(sourceOffset: Int(block.sourceRange.startOffset))
        session.increaseTextSize()
        await session.settled()
        #expect(session.readingSourceOffset == Int(block.sourceRange.startOffset))
        let rebuilt = try #require(session.document?.blocks[4])
        #expect(session.readingRenderedOffset == rebuilt.renderedRange.lowerBound)
    }

    @Test func theReadingPositionIsSavedPerDocumentAndRestored() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        harness.clock.advance(by: 60)
        harness.session.updateReadingPosition(sourceOffset: 812)
        let saved = try #require(harness.positions.position(repoID: DemoDocs.scope.repoID, docUID: DemoDocs.trimReadme))
        #expect(saved.sourceOffset == 812)
        #expect(saved.savedAt == harness.clock.now)
        #expect(saved.contentOid == harness.session.document?.id.contentOid)
        await harness.open(DemoDocs.empty)
        #expect(harness.session.readingSourceOffset == 0)
        await harness.open(DemoDocs.trimReadme)
        #expect(harness.session.readingSourceOffset == 812)
        harness.session.updateReadingPosition(sourceOffset: -5)
        #expect(harness.session.readingSourceOffset == 0)
    }

    @Test func userDefaultsStoreRoundTrips() throws {
        let suite = "plumb-reader-session-tests-\(UUID().uuidString)"
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let store = UserDefaultsReadingPositionStore(defaults: defaults)
        #expect(store.position(repoID: "r", docUID: "d") == nil)
        let position = ReadingPosition(sourceOffset: 42, contentOid: "abc", savedAt: Date(timeIntervalSince1970: 1_700_000_000))
        store.save(position, repoID: "r", docUID: "d")
        #expect(store.position(repoID: "r", docUID: "d") == position)
        #expect(store.position(repoID: "r", docUID: "other") == nil)
    }

    @Test func modesNameThemselvesFromTheCatalog() {
        #expect(ReaderMode.allCases.map(\.localizedName) == ["Rendered", "Source", "Changes since verified"])
    }
}

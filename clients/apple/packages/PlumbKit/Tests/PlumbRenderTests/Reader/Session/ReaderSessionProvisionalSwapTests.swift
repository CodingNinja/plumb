import Foundation
import os
import PlumbClient
@testable import PlumbRender
import Testing

/// A first scan names every document with a provisional uid (p_) and swaps in the real one minutes later. The session
/// follows: it switches to the real uid where it stands, with nothing reloaded.
@Suite("ReaderSession provisional swap")
@MainActor
struct ReaderSessionProvisionalSwapTests {
    nonisolated static let provisional = "p_0123456789abcdef"
    nonisolated static let real = "d_fedcba9876543210"

    /// The telemetry-pipeline document whose detail names `uid`, whichever uid is asked for (the daemon answers a
    /// provisional uid with the real document).
    private func harness(answering uid: OSAllocatedUnfairLock<String>) async throws -> (ReaderHarness, DocumentDetail) {
        let harness = try ReaderHarness()
        let base = try CoreFixtures.decode(DocumentDetail.self, "responses/reader/documents.get/docs-telemetry-pipeline-md.json")
        let page = try CoreFixtures.page("responses/reader/documents.render/docs-telemetry-pipeline-md-p00.json")
        let overlays = try CoreFixtures.decode(DocumentOverlays.self, "responses/reader/documents.overlays/docs-telemetry-pipeline-md.json")
        await harness.backend.onGet { _ in
            var next = base
            next.docUID = uid.withLock { $0 }
            return next
        }
        await harness.backend.onRender { _ in page }
        await harness.backend.onOverlays { _ in overlays }
        return (harness, base)
    }

    @Test func openingAProvisionalUidThatWasSwappedAdoptsTheRealOne() async throws {
        let answering = OSAllocatedUnfairLock(initialState: Self.real)
        let (harness, _) = try await harness(answering: answering)
        let session = harness.session
        let moves = OSAllocatedUnfairLock<[[String]]>(initialState: [])
        session.onDocumentMoved = { old, new in moves.withLock { $0.append([old, new]) } }
        // A position saved while the document had its provisional uid is not lost.
        harness.positions.save(ReadingPosition(sourceOffset: 420, contentOid: nil, savedAt: harness.clock.now), repoID: DemoDocs.scope.repoID, docUID: Self.provisional)

        await harness.open(Self.provisional)

        #expect(session.state == .loaded)
        #expect(session.target?.docUID == Self.real)
        #expect(session.detail?.docUID == Self.real)
        #expect(session.panels?.target.docUID == Self.real)
        #expect(moves.withLock { $0 } == [[Self.provisional, Self.real]])
        #expect(harness.positions.position(repoID: DemoDocs.scope.repoID, docUID: Self.real)?.sourceOffset == 420)
        // The subscription asks about the real document.
        #expect(await waitUntil("subscription") { await harness.backend.subscriberCount == 1 })
        #expect(await harness.backend.subscriptions.last?.docUID == Self.real)
    }

    @Test func theSwapWhileReadingKeepsPositionPanelsAndTheDocument() async throws {
        let answering = OSAllocatedUnfairLock(initialState: Self.provisional)
        let (harness, base) = try await harness(answering: answering)
        let session = harness.session
        let moves = OSAllocatedUnfairLock<[[String]]>(initialState: [])
        session.onDocumentMoved = { old, new in moves.withLock { $0.append([old, new]) } }
        await harness.open(Self.provisional)
        #expect(await waitUntil("subscription") { await harness.backend.subscriberCount == 1 })
        #expect(session.target?.docUID == Self.provisional)

        let block = try #require(session.document?.blocks[2])
        session.updateReadingPosition(sourceOffset: Int(block.sourceRange.startOffset))
        let document = session.document
        let generation = session.layoutGeneration
        let panels = try #require(session.panels)
        let mode = session.mode

        // The daemon's detail watch answers with the real document once the swap is done.
        var updated = base
        updated.docUID = Self.real
        answering.withLock { $0 = Self.real }
        await harness.backend.emit(.event(SubEventParams(sub: "sub-1", seq: 1, cursor: "1", data: .documentUpdatedV1(updated))))
        #expect(await waitUntil("target follows") { session.target?.docUID == Self.real })
        await session.settled()

        #expect(session.detail?.docUID == Self.real)
        #expect(session.panels === panels)
        #expect(panels.target.docUID == Self.real)
        #expect(session.document == document)
        #expect(session.layoutGeneration == generation)
        #expect(session.readingSourceOffset == Int(block.sourceRange.startOffset))
        #expect(session.mode == mode)
        #expect(session.state == .loaded)
        #expect(!session.hasPendingUpdates)
        #expect(moves.withLock { $0 } == [[Self.provisional, Self.real]])
    }

    @Test func aDifferentDocumentAtAnotherPathIsNotAdopted() async throws {
        let answering = OSAllocatedUnfairLock(initialState: Self.provisional)
        let (harness, base) = try await harness(answering: answering)
        await harness.open(Self.provisional)
        #expect(await waitUntil("subscription") { await harness.backend.subscriberCount == 1 })
        var other = base
        other.docUID = Self.real
        other.path = "docs/elsewhere.md"
        await harness.backend.emit(.event(SubEventParams(sub: "sub-1", seq: 1, cursor: "1", data: .documentUpdatedV1(other))))
        #expect(await harness.waitForUpdates(1))
        #expect(harness.session.target?.docUID == Self.provisional)
    }
}

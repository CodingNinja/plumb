import Foundation
import os
import PlumbClient
@testable import PlumbRender
import Testing

/// The telemetry-pipeline doc with scripted content changes: render, get and overlays answer for whichever content
/// version the test says is current.
@MainActor
private struct ChangingDoc {
    let harness: ReaderHarness
    let baseDetail: DocumentDetail
    let basePage: RenderPage
    let baseOverlays: DocumentOverlays
    let current = OSAllocatedUnfairLock<String>(initialState: "")
    let overlayCalls = OSAllocatedUnfairLock(initialState: 0)

    nonisolated static let first = "06a0671beab6955a734fbc331f44e27794130583"
    nonisolated static let second = "b37f1cc66cddd7a1a6cabca41b1d17de265fe2b8"

    init() async throws {
        let harness = try ReaderHarness()
        self.harness = harness
        let baseDetail = try CoreFixtures.decode(DocumentDetail.self, "responses/reader/documents.get/docs-telemetry-pipeline-md.json")
        self.baseDetail = baseDetail
        let basePage = try CoreFixtures.page("responses/reader/documents.render/docs-telemetry-pipeline-md-p00.json")
        let baseOverlays = try CoreFixtures.decode(DocumentOverlays.self, "responses/reader/documents.overlays/docs-telemetry-pipeline-md.json")
        self.basePage = basePage
        self.baseOverlays = baseOverlays
        current.withLock { $0 = baseDetail.contentOid ?? "" }
        let (detail, page, overlays, current, calls) = (baseDetail, basePage, baseOverlays, current, overlayCalls)
        await harness.backend.onGet { _ in
            var next = detail
            next.contentOid = current.withLock { $0 }
            return next
        }
        await harness.backend.onRender { params in
            var next = page
            let oid = params.contentOid ?? current.withLock { $0 }
            if oid != page.contentOid {
                next.contentOid = oid
                next.blocks.removeLast()
                next.totalBlocks -= 1
            }
            return next
        }
        await harness.backend.onOverlays { _ in
            calls.withLock { $0 += 1 }
            var next = overlays
            let oid = current.withLock { $0 }
            if oid != overlays.contentOid {
                next.contentOid = oid
                next.overlays.removeLast()
            }
            return next
        }
    }

    var session: ReaderSession { harness.session }

    func open() async throws {
        await harness.open(DemoDocs.telemetryPipeline)
        #expect(session.state == .loaded)
        #expect(await harness.waitForSubscription())
    }

    func event(_ seq: Int64, _ data: EventData) -> PlumbSubscriptionUpdate {
        .event(SubEventParams(sub: "sub-1", seq: seq, cursor: "\(seq)", data: data))
    }

    func changeContent(to oid: String, seq: Int64) async {
        current.withLock { $0 = oid }
        await harness.backend.emit(event(seq, .documentContentChangedV1(DocumentContentChanged(docUID: DemoDocs.telemetryPipeline, contentOid: oid))))
    }
}

@Suite("ReaderSession live updates")
@MainActor
struct ReaderSessionStagingTests {
    @Test func aContentChangeIsStagedAndNothingMovesUntilCommit() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        let session = doc.session
        let before = try #require(session.document)
        let overlaysBefore = session.overlays
        let generation = session.layoutGeneration

        await doc.changeContent(to: ChangingDoc.first, seq: 1)
        #expect(await waitUntil("staged") { session.hasPendingUpdates })
        await session.settled()

        #expect(session.pendingUpdates.contains(.content))
        #expect(session.document == before)
        #expect(session.overlays == overlaysBefore)
        #expect(session.layoutGeneration == generation)
        #expect(session.state == .loaded)

        let commit = session.commitPendingUpdates()
        #expect(commit.applied.contains(.content))
        let after = try #require(session.document)
        #expect(after.id.contentOid == ChangingDoc.first)
        #expect(after.blocks.count == before.blocks.count - 1)
        #expect(session.overlays.count == overlaysBefore.count - 1)
        #expect(session.detail?.contentOid == ChangingDoc.first)
        #expect(session.layoutGeneration == generation + 1)
        #expect(!session.hasPendingUpdates)
        #expect(session.commitPendingUpdates() == .nothing)
    }

    @Test func eventsApplyInOrderSoTheLatestContentWins() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        await doc.changeContent(to: ChangingDoc.first, seq: 1)
        await doc.changeContent(to: ChangingDoc.second, seq: 2)
        #expect(await waitUntil("both events consumed") { doc.session.receivedUpdateCount >= 3 })
        await doc.session.settled()
        #expect(await waitUntil("latest staged") { doc.session.hasPendingUpdates })
        await doc.session.settled()
        doc.session.commitPendingUpdates()
        #expect(doc.session.document?.id.contentOid == ChangingDoc.second)
    }

    @Test func theReadingPositionSurvivesACommitBySourceOffset() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        let session = doc.session
        let block = try #require(session.document?.blocks[2])
        session.updateReadingPosition(sourceOffset: Int(block.sourceRange.startOffset))
        await doc.changeContent(to: ChangingDoc.first, seq: 1)
        #expect(await waitUntil("staged") { session.hasPendingUpdates })
        await session.settled()
        let commit = session.commitPendingUpdates()
        let moved = try #require(session.document?.blocks[2])
        #expect(commit.renderedOffset == moved.renderedRange.lowerBound)
        #expect(session.readingSourceOffset == Int(block.sourceRange.startOffset))
    }

    @Test func headerAndClocksRefreshAtOnceBecauseTheyAreOutsideTheReadingSurface() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        var updated = doc.baseDetail
        updated.clocks.validity.state = .drifted
        updated.header.words += 10
        await doc.harness.backend.emit(doc.event(1, .documentUpdatedV1(updated)))
        #expect(await waitUntil("updated") { doc.session.detail?.header.words == updated.header.words })
        #expect(doc.session.detail?.clocks.validity.state == .drifted)
        #expect(!doc.session.hasPendingUpdates)
    }

    @Test func aBannerChangeIsStagedBecauseItWouldMoveTheText() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        var updated = doc.baseDetail
        updated.banners = [Banner(kind: .proposal)]
        await doc.harness.backend.emit(doc.event(1, .documentUpdatedV1(updated)))
        #expect(await waitUntil("staged") { doc.session.pendingUpdates.contains(.detail) })
        #expect(doc.session.detail?.banners.isEmpty == true)
        doc.session.commitPendingUpdates()
        #expect(doc.session.detail?.banners.map(\.kind) == [.proposal])
        #expect(doc.session.state == .loaded)
    }

    @Test func aDeletionIsStagedThenShownWithTheBanner() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        await doc.harness.backend.emit(doc.event(1, .documentDeletedV1(DocumentDeleted(docUID: DemoDocs.telemetryPipeline, commit: "abcdef0123456789"))))
        #expect(await waitUntil("staged") { doc.session.pendingUpdates.contains(.deleted) })
        #expect(doc.session.state == .loaded)
        let commit = doc.session.commitPendingUpdates()
        #expect(commit.applied.contains(.deleted))
        #expect(doc.session.state == .deletedSinceIndex(LastIndexedVersion(commit: "abcdef0123456789")))
        #expect(doc.session.state.showsDeletedBanner)
    }

    @Test func overlayChangesAreStagedToo() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        let session = doc.session
        let before = session.overlays
        // The same content version, one pin fewer.
        await doc.harness.backend.onOverlays { _ in
            var next = doc.baseOverlays
            next.overlays.removeFirst()
            return next
        }
        await doc.harness.backend.emit(doc.event(
            1,
            .documentOverlaysChangedV1(DocumentOverlaysChanged(docUID: DemoDocs.telemetryPipeline, contentOid: doc.baseOverlays.contentOid))
        ))
        #expect(await waitUntil("staged") { session.pendingUpdates.contains(.overlays) })
        #expect(session.overlays == before)
        let commit = session.commitPendingUpdates()
        #expect(commit.applied == [.overlays])
        #expect(session.overlays.count == before.count - 1)
        // The document itself did not change.
        #expect(session.document?.id.contentOid == doc.baseOverlays.contentOid)
    }

    @Test func overlaysChangedDuringStagingAreNotLost() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        let session = doc.session
        let release = Flag()
        let asked = Flag()
        let newest = OSAllocatedUnfairLock(initialState: false)
        let (base, current) = (doc.baseOverlays, doc.current)
        await doc.harness.backend.onOverlays { _ in
            var next = base
            next.contentOid = current.withLock { $0 }
            next.overlays.removeLast()
            if newest.withLock({ $0 }) {
                next.overlays.removeLast()
            } else {
                asked.set()
                while !release.isSet { try await Task.sleep(for: .milliseconds(5)) }
            }
            return next
        }
        await doc.changeContent(to: ChangingDoc.first, seq: 1)
        #expect(await waitUntil("overlays asked") { asked.isSet })
        // Staging is in flight with the old overlays answer on its way: the event must not be dropped.
        newest.withLock { $0 = true }
        await doc.harness.backend.emit(doc.event(
            2, .documentOverlaysChangedV1(DocumentOverlaysChanged(docUID: DemoDocs.telemetryPipeline, contentOid: ChangingDoc.first))
        ))
        #expect(await waitUntil("event consumed") { session.receivedUpdateCount >= 3 })
        release.set()
        await session.settled()
        session.commitPendingUpdates()
        #expect(session.overlays.count == base.overlays.count - 2)
    }

    @Test func overlaysChangedForAlreadyStagedContentRefreshThem() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        let session = doc.session
        await doc.changeContent(to: ChangingDoc.first, seq: 1)
        #expect(await waitUntil("staged") { session.pendingUpdates.contains(.content) })
        await session.settled()
        let (base, current) = (doc.baseOverlays, doc.current)
        await doc.harness.backend.onOverlays { _ in
            var next = base
            next.contentOid = current.withLock { $0 }
            next.overlays.removeLast(2)
            return next
        }
        await doc.harness.backend.emit(doc.event(
            2, .documentOverlaysChangedV1(DocumentOverlaysChanged(docUID: DemoDocs.telemetryPipeline, contentOid: ChangingDoc.first))
        ))
        #expect(await waitUntil("event consumed") { session.receivedUpdateCount >= 3 })
        await session.settled()
        session.commitPendingUpdates()
        #expect(session.overlays.count == base.overlays.count - 2)
    }

    @Test func aResetFollowedByASnapshotRefetchesTheOverlays() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        let session = doc.session
        await doc.harness.backend.onOverlays { _ in
            var next = doc.baseOverlays
            next.overlays.removeLast()
            return next
        }
        await doc.harness.backend.emit(.reset(.cursorExpired))
        await doc.harness.backend.emit(.snapshot(SubscribeResult(sub: "sub-1", cursor: "9", snapshot: .documentsDetail(doc.baseDetail))))
        #expect(await waitUntil("staged") { session.pendingUpdates.contains(.overlays) })
        // Nothing but the overlays changed: the snapshot's detail equals what is shown.
        #expect(session.pendingUpdates == [.overlays])
        #expect(session.overlays.count == doc.baseOverlays.overlays.count)
    }

    @Test func aSnapshotAfterAGapWithNewContentStagesIt() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        let session = doc.session
        var fresh = doc.baseDetail
        fresh.contentOid = ChangingDoc.first
        doc.current.withLock { $0 = ChangingDoc.first }
        await doc.harness.backend.emit(.snapshot(SubscribeResult(sub: "sub-1", cursor: "12", snapshot: .documentsDetail(fresh))))
        #expect(await waitUntil("staged") { session.pendingUpdates.contains(.content) })
        #expect(session.document?.id.contentOid == doc.baseDetail.contentOid)
        session.commitPendingUpdates()
        #expect(session.document?.id.contentOid == ChangingDoc.first)
    }

    @Test func eventsForAnotherDocumentAreIgnored() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        var other = doc.baseDetail
        other.docUID = "d_other"
        other.banners = [Banner(kind: .proposal)]
        await doc.harness.backend.emit(doc.event(1, .documentUpdatedV1(other)))
        #expect(await doc.harness.waitForUpdates(2))
        #expect(!doc.session.hasPendingUpdates)
    }

    @Test func aRecordedContentChangeScriptStagesTheSecondVersion() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        let script = try FixtureReaderBackend.script("content-changed")
        #expect(script.count == 3)
        for update in script.dropFirst() {
            if case let .event(event) = update, case let .documentContentChangedV1(change) = event.data {
                doc.current.withLock { $0 = change.contentOid }
            }
            await doc.harness.backend.emit(update)
        }
        #expect(await waitUntil("consumed") { doc.session.receivedUpdateCount >= 3 })
        await doc.session.settled()
        #expect(await waitUntil("staged") { doc.session.hasPendingUpdates })
        await doc.session.settled()
        doc.session.commitPendingUpdates()
        #expect(doc.session.document?.id.contentOid == ChangingDoc.second)
    }

    @Test func aSubscriptionThatEndsWithAnErrorIsReported() async throws {
        let doc = try await ChangingDoc()
        try await doc.open()
        await doc.harness.backend.endSubscriptions(throwing: PlumbClientError.stopped(.requested))
        #expect(await waitUntil("reported") { doc.session.liveUpdateError != nil })
        #expect(doc.session.liveUpdateError?.kind == .stopped)
        #expect(doc.session.state == .loaded)
    }
}

@Suite("ReaderSession cancellation")
@MainActor
struct ReaderSessionCancellationTests {
    /// A render that never answers and says when it was cancelled.
    private func hangingRender(_ harness: ReaderHarness) async -> Flag {
        let cancelled = Flag()
        await harness.backend.onRender { _ in
            try await withTaskCancellationHandler {
                try await Task.sleep(for: .seconds(60))
                throw FixtureReaderBackend.FixtureError.noRecording(method: "documents.render", params: "never answered")
            } onCancel: {
                cancelled.set()
            }
        }
        return cancelled
    }

    @Test func closingCancelsTheRequestsInFlight() async throws {
        let harness = try ReaderHarness()
        let cancelled = await hangingRender(harness)
        let session = harness.session
        let opening = Task { await session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme) }
        #expect(await waitUntil("render asked") { await harness.backend.callCount("documents.render") == 1 })
        session.close()
        #expect(await waitUntil("cancelled") { cancelled.isSet })
        await opening.value
        #expect(session.state == .idle)
        #expect(session.document == nil)
    }

    @Test func cancellingTheCallerCancelsTheRequests() async throws {
        let harness = try ReaderHarness()
        let cancelled = await hangingRender(harness)
        let session = harness.session
        let opening = Task { await session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme) }
        #expect(await waitUntil("render asked") { await harness.backend.callCount("documents.render") == 1 })
        opening.cancel()
        #expect(await waitUntil("cancelled") { cancelled.isSet })
        await opening.value
        #expect(session.state == .idle)
        #expect(session.target == nil)
    }

    @Test func openingAnotherDocumentCancelsTheFirstLoad() async throws {
        let harness = try ReaderHarness()
        let cancelled = await hangingRender(harness)
        let session = harness.session
        let first = Task { await session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme) }
        #expect(await waitUntil("render asked") { await harness.backend.callCount("documents.render") == 1 })
        await harness.backend.onRender(nil)
        await session.open(scope: DemoDocs.scope, docUID: DemoDocs.empty)
        #expect(await waitUntil("cancelled") { cancelled.isSet })
        await first.value
        #expect(session.state == .emptyFile)
        #expect(session.target?.docUID == DemoDocs.empty)
    }
}

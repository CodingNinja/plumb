import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

@Suite("ReaderSession states")
@MainActor
struct ReaderSessionStateTests {
    @Test func loadsADocumentWithItsDetailRenderAndOverlays() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let session = harness.session
        #expect(session.state == .loaded)
        #expect(session.detail?.docUID == DemoDocs.trimReadme)
        #expect(session.document?.blocks.count == 8)
        #expect(session.document?.isComplete == true)
        // 23 claims, 22 references, 2 findings.
        #expect(session.overlays.count == 47)
        #expect(session.overlays.filter { $0.kind == .claim }.count == 23)
        #expect(session.effectiveMode == .rendered)
        #expect(session.availableModes == ReaderMode.allCases)
        #expect(session.pendingUpdates.isEmpty)
    }

    @Test func getAndFirstRenderPageGoOutTogether() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.readerElements)
        let calls = await harness.backend.calls
        #expect(calls.first(where: { $0.method == "documents.get" }) != nil)
        #expect(calls.first(where: { $0.method == "documents.render" })?.cursor == nil)
    }

    @Test func theRenderShowsAsSoonAsItsFirstPageArrives() async throws {
        let harness = try ReaderHarness()
        // documents.get stays unanswered until the test lets it go.
        let release = AsyncStream<Void>.makeStream()
        await harness.backend.onGet { params in
            for await _ in release.stream {
                break
            }
            return try await FixtureReaderBackend().documentsGet(params)
        }
        let session = harness.session
        let opening = Task { await session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme) }
        #expect(await waitUntil("first page shown", timeout: hangDeadline) { session.document != nil })
        #expect(session.state == .loading)
        #expect(session.detail == nil)
        #expect(session.document?.blocks.count == 8)
        release.continuation.yield()
        await opening.value
        #expect(session.state == .loaded)
        #expect(session.detail != nil)
    }

    @Test func anEmptyFileIsItsOwnState() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.empty)
        #expect(harness.session.state == .emptyFile)
        #expect(harness.session.document?.blocks.isEmpty == true)
        #expect(harness.session.detail?.empty == true)
    }

    @Test func aFileOverTwoMegabytesIsSourceOnly() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.overTwoMB)
        let session = harness.session
        #expect(session.state == .tooLarge)
        #expect(session.availableModes == [.source])
        session.mode = .rendered
        #expect(session.effectiveMode == .source)
        #expect(session.document == nil)
        #expect(session.tooLargeNote?.contains("2 MB") == true)
        // The render answered invalid_params; that is not an error to show.
        #expect(session.pagingError == nil)
    }

    @Test func deletedSinceIndexKeepsTheLastVersionAndShowsTheBanner() async throws {
        let harness = try ReaderHarness()
        await harness.backend.onGet { params in
            var detail = try await FixtureReaderBackend().documentsGet(params)
            detail.banners = [Banner(kind: .deleted, commit: "7f3a9c1d2e4b5a60718293a4b5c6d7e8f9012345")]
            detail.readProblem = ReadProblem(kind: .deleted, shownFromCommit: "7f3a9c1d2e4b5a60718293a4b5c6d7e8f9012345", messageKey: "reader.problem.deleted")
            return detail
        }
        await harness.open(DemoDocs.trimReadme)
        let session = harness.session
        guard case let .deletedSinceIndex(last) = session.state else {
            Issue.record("expected deletedSinceIndex, got \(session.state)")
            return
        }
        #expect(last.shortCommit == "7f3a9c1")
        #expect(session.state.showsDeletedBanner)
        // The last version is still readable.
        #expect(session.document?.blocks.count == 8)
    }

    @Test func anUnreadableFileShowsTheLastIndexedVersionWithOneSentence() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.vendorEvaluation)
        let session = harness.session
        guard case let .error(error, lastIndexed) = session.state else {
            Issue.record("expected error, got \(session.state)")
            return
        }
        #expect(error.kind == .unreadable)
        #expect(lastIndexed?.shortCommit == "2d5dd6d")
        #expect(error.message == "Plumb couldn't read docs/vendor-evaluation.md. Showing the last version it saved (2d5dd6d).")
        // The render still serves that text.
        #expect(session.document?.blocks.count == 2)
    }

    @Test func aMissingDocumentIsAnErrorFromTheCatalog() async throws {
        let harness = try ReaderHarness()
        await harness.open("d_000000000000")
        guard case let .error(error, lastIndexed) = harness.session.state else {
            Issue.record("expected error, got \(harness.session.state)")
            return
        }
        #expect(error.kind == .notFound)
        #expect(error.messageKey == "error.not_found.doc")
        #expect(error.message == "This document isn't in the index.")
        #expect(lastIndexed == nil)
        #expect(await harness.backend.subscriberCount == 0)
    }

    @Test func aRenderPlumbdCannotServeIsAnError() async throws {
        let harness = try ReaderHarness()
        // The demo records no documents.get for this doc; borrow another doc's detail for it.
        await harness.backend.onGet { params in
            var detail = try await FixtureReaderBackend().documentsGet(DocumentsGetParams(scope: params.scope, docUID: DemoDocs.trimReadme))
            detail.docUID = params.docUID ?? detail.docUID
            return detail
        }
        await harness.open(DemoDocs.blobUnavailable)
        guard case let .error(error, _) = harness.session.state else {
            Issue.record("expected error, got \(harness.session.state)")
            return
        }
        #expect(error.kind == .blobUnavailable)
        #expect(error.retryable)
        #expect(error.message.hasPrefix("The text of this document isn't available yet"))
    }

    @Test func aLostRepositoryIsAnError() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.lostRepoDoc, scope: DemoDocs.lostRepoScope)
        guard case let .error(error, _) = harness.session.state else {
            Issue.record("expected error, got \(harness.session.state)")
            return
        }
        #expect(error.kind == .repoMissing)
    }

    @Test func aRenderServiceFailureIsAnErrorNotACrash() async throws {
        let harness = try ReaderHarness()
        harness.renderer.failNextBuild(with: RenderDocumentError.complete)
        await harness.open(DemoDocs.trimReadme)
        guard case let .error(error, _) = harness.session.state else {
            Issue.record("expected error, got \(harness.session.state)")
            return
        }
        #expect(error.kind == .render)
        #expect(harness.session.document == nil)
    }

    @Test func aiOffHidesHypothesisPinsButNotTheDeterministicOnes() async throws {
        let harness = try ReaderHarness(aiAvailable: false)
        await harness.open(DemoDocs.telemetryPipeline)
        let session = harness.session
        #expect(session.overlays.count == 5)
        #expect(session.overlays.contains { $0.basis == .hypothesis })
        #expect(session.visibleOverlays.count == 4)
        #expect(!session.visibleOverlays.contains { $0.basis == .hypothesis })
        #expect(session.visibleOverlays.contains { $0.kind == .finding })
        #expect(session.aiOffFootnote == "AI is off. Only checks that don't need AI are shown.")
        session.aiAvailable = true
        #expect(session.visibleOverlays.count == 5)
        #expect(session.aiOffFootnote == nil)
        session.showHypotheses = false
        #expect(session.visibleOverlays.count == 4)
    }

    @Test func theClaimsLensShowsOnlyClaims() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let session = harness.session
        #expect(session.visibleOverlays.count == 47)
        session.claimsLens = true
        #expect(session.visibleOverlays.count == 23)
        #expect(session.visibleOverlays.allSatisfy { $0.kind == .claim })
    }

    @Test func reopeningResetsTheStateAndReadsAnotherDocument() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        await harness.open(DemoDocs.empty)
        #expect(harness.session.state == .emptyFile)
        #expect(harness.session.overlays.isEmpty)
        #expect(harness.session.target?.docUID == DemoDocs.empty)
        harness.session.close()
        #expect(harness.session.state == .idle)
        #expect(harness.session.document == nil)
    }
}

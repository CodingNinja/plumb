import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// ReaderSession and PlumbClientReaderBackend against `plumbd -mode demo` with the timer at 200 ms. Skipped with a
/// reason when PLUMB_DEMO_PLUMBD is unset (`make test-reader-demo` sets it); PLUMB_REQUIRE_FIXTURES=1 makes that a
/// failure.
@Suite("ReaderDemoIntegration", ReaderDemoDaemon.enabled)
@MainActor
struct ReaderDemoIntegrationTests {
    @MainActor
    private struct Rig {
        let daemon: ReaderDemoDaemon
        let session: ReaderSession
        let backend: PlumbClientReaderBackend

        func stop() async {
            session.close()
            await daemon.stop()
        }
    }

    private func start() async throws -> Rig {
        let daemon = try ReaderDemoDaemon()
        let (client, _) = try await daemon.start()
        let backend = PlumbClientReaderBackend(client: client)
        let session = ReaderSession(backend: backend, renderer: PassThroughRenderBuilder(), positions: MemoryReadingPositionStore(), clock: FakeReaderClock())
        return Rig(daemon: daemon, session: session, backend: backend)
    }

    @Test func readerElementsOpenWithEveryBlockAndItsOverlays() async throws {
        let rig = try await start()
        await rig.session.open(scope: DemoDocs.scope, docUID: DemoDocs.readerElements)
        await rig.session.settled()
        let session = rig.session
        #expect(session.state == .loaded)
        #expect(session.detail?.path == "demo/READER_ELEMENTS.md")
        #expect(session.document?.blocks.count == 55)
        #expect(session.document?.isComplete == true)
        #expect(session.overlays.count == 13)
        #expect(session.overlaysError == nil)
        await rig.stop()
    }

    @Test func theLongDocumentPagesToTheEnd() async throws {
        let rig = try await start()
        await rig.session.open(scope: DemoDocs.scope, docUID: DemoDocs.longDoc)
        #expect(rig.session.state == .loaded)
        let generation = rig.session.layoutGeneration
        await rig.session.settled()
        let document = try #require(rig.session.document)
        #expect(document.blocks.count == 2188)
        #expect(document.isComplete)
        #expect(rig.session.layoutGeneration == generation)
        #expect(rig.session.pagingError == nil)
        await rig.stop()
    }

    @Test func demoStatesComeThroughTheRealProtocol() async throws {
        let rig = try await start()
        await rig.session.open(scope: DemoDocs.scope, docUID: DemoDocs.empty)
        #expect(rig.session.state == .emptyFile)
        await rig.session.open(scope: DemoDocs.scope, docUID: DemoDocs.overTwoMB)
        #expect(rig.session.state == .tooLarge)
        await rig.session.open(scope: DemoDocs.scope, docUID: DemoDocs.vendorEvaluation)
        guard case let .error(error, last) = rig.session.state else {
            Issue.record("expected the unreadable state, got \(rig.session.state)")
            return await rig.stop()
        }
        #expect(error.kind == .unreadable)
        #expect(last?.commit != nil)
        await rig.session.open(scope: DemoDocs.scope, docUID: "d_000000000000")
        guard case let .error(missing, _) = rig.session.state else {
            Issue.record("expected an error for a missing doc, got \(rig.session.state)")
            return await rig.stop()
        }
        #expect(missing.kind == .notFound)
        #expect(missing.message == "This document isn't in the index.")
        await rig.stop()
    }

    @Test func aChangeTheDaemonMakesArrivesAsAStagedUpdate() async throws {
        let rig = try await start()
        let session = rig.session
        await session.open(scope: DemoDocs.scope, docUID: DemoDocs.telemetryPipeline)
        await session.settled()
        let before = try #require(session.document)
        #expect(await waitUntil("subscription", timeout: .seconds(30)) { session.receivedUpdateCount >= 1 })
        // The agent edit on the timer: document.content_changed.v1, a new content oid.
        let staged = await waitUntil("a staged content change", timeout: .seconds(30)) {
            await session.settled()
            return session.pendingUpdates.contains(.content)
        }
        #expect(staged)
        // Staged only: the reading surface still shows what it showed.
        #expect(session.document == before)
        let generation = session.layoutGeneration
        let commit = session.commitPendingUpdates()
        #expect(commit.applied.contains(.content))
        #expect(session.document?.id.contentOid != before.id.contentOid)
        #expect(session.layoutGeneration == generation + 1)
        #expect(session.liveUpdateError == nil)
        await rig.stop()
    }

    @Test func aVerifySealsTheDocumentAndTheNextDriftEventFlipsItToDrifted() async throws {
        let rig = try await start()
        let session = rig.session
        await session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme)
        await session.settled()
        #expect(session.state == .loaded)
        #expect(await waitUntil("subscription", timeout: .seconds(30)) { session.receivedUpdateCount >= 1 })
        #expect(session.overlays.contains { $0.state == .claim(.evidenceChanged) })

        // The demo timer moves the repository's head now and then: a Verify of a stale head is a conflict, so ask again.
        var result: VerifyResult?
        for _ in 0 ..< 5 where result == nil {
            let draft = try await session.verifyDraft()
            #expect(!draft.selectedIDs.isEmpty)
            do {
                result = try await session.verify(dependencyIDs: draft.selectedIDs, note: "Checked in the demo", against: draft.headCommit)
            } catch let error as ReaderError where error.kind == .conflict {
                continue
            }
        }
        let verified = try #require(result)
        #expect(verified.validity.state == .verifiedCurrent)
        #expect(verified.applied.contains { $0.targetKind == .verification && $0.targetID == DemoDocs.trimReadme })
        #expect(verified.applied.contains { $0.targetKind == .claim && $0.effect == "pin_reset" })
        #expect(session.seal?.byYou == true)
        #expect(session.seal?.commit == verified.lockfile.commit)
        #expect(session.panels?.verification?.lockfile?.entries.count == verified.lockfile.entries.count)
        // Pins reset: no claim is left on "evidence changed", and plumbd's overlays_changed event has nothing to stage.
        #expect(!session.overlays.contains { $0.state == .claim(.evidenceChanged) })
        let judgment = try #require(session.lastJudgment)
        #expect(judgment.id == verified.judgmentID)

        // The next drift event (a file the Verify locked changed) flips the seal; it shows without a commit.
        let drifted = await waitUntil("a drift event", timeout: .seconds(60)) { session.detail?.clocks.validity.state == .drifted }
        #expect(drifted)
        #expect(session.liveUpdateError == nil)
        await session.settled()
        #expect(!session.pendingUpdates.contains(.overlays))
        await rig.stop()
    }
}

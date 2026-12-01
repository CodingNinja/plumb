import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// qa-06 INS-01: a judgment made in the reader is one Edit > Undo step on the window's undo manager.
@Suite("qa-06 undo for judgments")
@MainActor
struct Qa06UndoTests {
    /// Lets the run loop turn once, which closes the undo manager's open group as the end of an event does in the app.
    private static func endEvent() {
        RunLoop.current.run(until: Date(timeIntervalSinceNow: 0.05))
    }

    @Test func aJudgmentRegistersAnUndoStepNamedForIt() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        let undoManager = UndoManager()
        session.undoManager = undoManager
        await harness.open(DemoDocs.ratesDoc)
        #expect(!undoManager.canUndo)
        try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding)
        #expect(undoManager.canUndo)
        #expect(undoManager.undoActionName == "Judgment")
    }

    @Test func undoFromTheMenuSendsTheJudgmentToThDaemonAndClearsTheStep() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        let undoManager = UndoManager()
        session.undoManager = undoManager
        await harness.open(DemoDocs.ratesDoc)
        let result = try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding)
        undoManager.undo()
        #expect(await waitUntil("undo sent", timeout: hangDeadline) { session.lastJudgment == nil })
        let sent = try #require(await harness.backend.requests("judgments.undo", as: JudgmentsUndoParams.self).first)
        #expect(sent.judgmentID == result.judgmentID)
        #expect(!undoManager.canUndo)
    }

    @Test func aLateUndoSaysItIsTooLate() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        let undoManager = UndoManager()
        session.undoManager = undoManager
        await harness.open(DemoDocs.ratesDoc)
        try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding)
        harness.clock.advance(by: 601)
        undoManager.undo()
        #expect(await waitUntil("expired", timeout: hangDeadline) {
            if case .failed = session.intentPhase { true } else { false }
        })
        guard case let .failed(error) = session.intentPhase else { return }
        #expect(error.message == "It's too late to undo that.")
        #expect(await harness.backend.requests("judgments.undo", as: JudgmentsUndoParams.self).isEmpty)
    }

    @Test func openingAnotherDocumentDropsTheStep() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        let undoManager = UndoManager()
        session.undoManager = undoManager
        await harness.open(DemoDocs.ratesDoc)
        try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding)
        // The app's run loop closes the open undo group at the end of the event; do the same here.
        Self.endEvent()
        await harness.open(DemoDocs.trimReadme)
        #expect(!undoManager.canUndo)
    }

    @Test func reopenOpensTheSameDocumentAgain() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let before = await harness.backend.callCount("documents.get")
        await harness.session.reopen()
        await harness.session.settled()
        #expect(await harness.backend.callCount("documents.get") == before + 1)
        #expect(harness.session.state == .loaded)
        #expect(harness.session.detail?.docUID == DemoDocs.trimReadme)
    }

    @Test func aFailedInstallIsReportedAndClearedByTheNextOne() {
        let session = ReaderSession(backend: (try? FixtureReaderBackend())!, renderer: PassThroughRenderBuilder(), positions: MemoryReadingPositionStore(), clock: FakeReaderClock())
        struct Boom: Error {}
        session.reportInstall(failure: Boom())
        #expect(session.installError?.kind == .render)
        #expect(session.installError?.message == "Plumb can't show this document. Try Source view.")
        session.reportInstall(failure: nil)
        #expect(session.installError == nil)
    }
}

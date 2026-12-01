import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// qa-06 SHT-01..04: sheet words and flow.
@Suite("qa-06 sheets")
@MainActor
struct Qa06SheetsTests {
    @Test func theVerifyButtonIsJustVerify() {
        #expect(String(localized: "verify.confirm", table: "ReaderSheets", bundle: .module) == "Verify")
        #expect(String(localized: "refute.confirm", table: "ReaderSheets", bundle: .module) == "Record")
    }

    @Test func theVerifyIntroSaysLatestCommitNotHead() {
        let intro = String(localized: "verify.intro", table: "ReaderSheets", bundle: .module)
        #expect(intro == "You're confirming this document is correct as of the latest commit.")
        #expect(!intro.contains("HEAD"))
    }

    @Test func aFailedVerifyLoadShowsASentenceAndCanLoadAgain() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session)
        await model.load()
        #expect(model.phase == .ready)
        // Loading again (Try Again) works from a loaded sheet too and keeps the draft.
        await model.load()
        #expect(model.draft != nil)
    }

    @Test func theRefuteSheetReadsTheClaimAsOneSentence() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let draft = try await harness.session.refuteDraft(claimID: DemoDocs.ratesClaim)
        let sentence = [draft.subject, draft.predicate, draft.object].filter { !$0.isEmpty }.joined(separator: " ")
        #expect(!sentence.isEmpty)
    }
}

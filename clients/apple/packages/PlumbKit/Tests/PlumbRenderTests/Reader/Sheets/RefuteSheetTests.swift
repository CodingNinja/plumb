import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// The Record as refuted sheet's logic: the prefill, the required reason, the request and how a failure reads.
@Suite("Refute sheet")
@MainActor
struct RefuteSheetTests {
    private func opened() async throws -> (ReaderHarness, RefuteSheetModel) {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let model = RefuteSheetModel(session: harness.session, claimID: DemoDocs.unverifiedClaim)
        await model.load()
        return (harness, model)
    }

    @Test func theFieldsAreFilledFromTheClaim() async throws {
        let (_, model) = try await opened()
        #expect(model.phase == .ready)
        let draft = try #require(model.draft)
        #expect(draft.subject == "kRateHz")
        #expect(!draft.predicate.isEmpty)
        #expect(!draft.object.isEmpty)
        #expect(draft.reason.isEmpty)
        #expect(draft.correctStatement.isEmpty)
    }

    @Test func confirmStaysOffUntilAReasonIsTyped() async throws {
        let (harness, model) = try await opened()
        #expect(!model.canConfirm)
        model.draft?.reason = "   \n "
        #expect(!model.canConfirm)
        #expect(await model.confirm() == false)
        #expect(await harness.backend.requests("refutations.record", as: RefutationsRecordParams.self).isEmpty)
        model.draft?.reason = "The loop runs at 20 Hz."
        #expect(model.canConfirm)
    }

    @Test func confirmSendsTheEditedFieldsTheReasonAndTheCorrectStatement() async throws {
        let (harness, model) = try await opened()
        model.draft?.object = "50 Hz"
        model.draft?.reason = "  The loop runs at 20 Hz.  "
        model.draft?.correctStatement = "kRateHz: 20 Hz"
        #expect(await model.confirm())
        let sent = try #require(await harness.backend.requests("refutations.record", as: RefutationsRecordParams.self).first)
        #expect(sent.repoID == DemoDocs.scope.repoID)
        #expect(sent.claimID == DemoDocs.unverifiedClaim)
        #expect(sent.subject == "kRateHz")
        #expect(sent.object == "50 Hz")
        #expect(sent.reason == "The loop runs at 20 Hz.")
        #expect(sent.correctStatement == "kRateHz: 20 Hz")
        #expect(!sent.meta.idempotencyKey.isEmpty)
        #expect(model.error == nil)
        #expect(harness.session.panels?.claims[DemoDocs.unverifiedClaim]?.status == .refuted)
    }

    @Test func aBlankCorrectStatementIsLeftOut() async throws {
        let (harness, model) = try await opened()
        model.draft?.reason = "Wrong rate."
        model.draft?.correctStatement = "  "
        #expect(await model.confirm())
        let sent = try #require(await harness.backend.requests("refutations.record", as: RefutationsRecordParams.self).first)
        #expect(sent.correctStatement == nil)
    }

    @Test func aFailureShowsInlineWithTheServersKey() async throws {
        let (harness, model) = try await opened()
        model.draft?.reason = "Wrong."
        await harness.backend.failNext("refutations.record", rpcError(.conflict, key: "error.refutation.exists"))
        #expect(await model.confirm() == false)
        let error = try #require(model.error)
        #expect(error.messageKey == "error.refutation.exists")
        #expect(error.message == "This claim is already recorded as refuted.")
        #expect(model.draft?.reason == "Wrong.")
        #expect(model.canConfirm)
    }

    @Test func aClaimThatCannotBeReadIsAFailedPhase() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        await harness.backend.failNext("claims.get", rpcError(.notFound, key: "error.not_found.claim"))
        let model = RefuteSheetModel(session: harness.session, claimID: DemoDocs.unverifiedClaim)
        await model.load()
        guard case .failed = model.phase else {
            Issue.record("expected a failed phase")
            return
        }
        #expect(!model.canConfirm)
    }
}

import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// The Verify sheet's logic: the draft it shows, what confirm sends, and how a failure reads.
@Suite("Verify sheet")
@MainActor
struct VerifySheetTests {
    @Test func loadingShowsTheDaemonsProposalWithTheDirectOnesChecked() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session)
        #expect(model.phase == .loading)
        #expect(!model.canConfirm)
        await model.load()
        #expect(model.phase == .ready)
        let draft = try #require(model.draft)
        #expect(draft.dependencies.count == 6)
        #expect(draft.selected.count == 5)
        #expect(model.headCommit == draft.headCommit)
        #expect(model.shortCommit == String(draft.headCommit.prefix(7)))
        #expect(model.canConfirm)
        #expect(!model.documentTitle.isEmpty)
    }

    @Test func aDraftThatCannotBeReadIsAnInlineSentenceAndConfirmStaysOff() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        await harness.backend.failNext("documents.verification", rpcError(.unavailable, key: "error.unavailable", retryable: true))
        let model = VerifySheetModel(session: harness.session)
        await model.load()
        guard case let .failed(error) = model.phase else {
            Issue.record("expected a failed phase")
            return
        }
        #expect(error.kind == .unavailable)
        #expect(!error.message.isEmpty)
        #expect(!model.canConfirm)
        #expect(await model.confirm() == false)
        #expect(await harness.backend.callCount("documents.verify") == 0)
        // The same sheet can read again.
        await model.load()
        #expect(model.phase == .ready)
    }

    @Test func rowWordsKindHashesAndTierBasis() {
        let deps = SheetFixtures.dependencies()
        #expect(ReaderSheetText.kind(deps[0].kind) == "file")
        #expect(ReaderSheetText.kind(deps[1].kind) == "symbol")
        #expect(ReaderSheetText.kind(deps[2].kind) == "literal")
        #expect(ReaderSheetText.hashes(deps[0]) == "7f82a1…")
        #expect(ReaderSheetText.hashes(deps[1]) == "Signature 2a90, body 91de")
        #expect(ReaderSheetText.hashes(deps[2]) == nil)
        #expect(ReaderSheetText.tier(.direct) == "written in the text")
        #expect(ReaderSheetText.tier(.structural) == "from the project's layout")
        #expect(ReaderSheetText.basis(.direct) == .observed)
        #expect(ReaderSheetText.basis(.structural) == .inferred)
        #expect(ReaderSheetText.basis(.semantic) == .hypothesis)
    }

    @Test func theUncommittedWarningSaysCommittedWithoutHeadJargon() {
        let draft = SheetFixtures.draft(withWarning: true)
        let sentence = ReaderSheetText.warning(draft.warnings[0])
        #expect(sentence.contains("last committed version"))
        #expect(!sentence.contains("HEAD"))
        let unknown = VerifyWarning(kind: VerifyWarningKind(rawValue: "later_kind"), messageKey: "k", text: "The daemon's own words.", paths: [])
        #expect(ReaderSheetText.warning(unknown) == "The daemon's own words.")
    }

    @Test func confirmSendsTheCheckedDependenciesTheNoteAndTheShownCommit() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: session)
        await model.load()
        let optional = try #require(model.draft?.dependencies.first { $0.optional })
        let direct = try #require(model.draft?.dependencies.first { !$0.optional })
        model.toggle(optional.dependencyID)
        model.toggle(direct.dependencyID)
        model.draft?.note = "  Read against the code.  "
        let expected = try #require(model.draft?.selectedIDs)
        #expect(expected.contains(optional.dependencyID))
        #expect(!expected.contains(direct.dependencyID))

        #expect(await model.confirm())
        let sent = try #require(await harness.backend.requests("documents.verify", as: DocumentsVerifyParams.self).first)
        #expect(sent.docUID == DemoDocs.trimControl)
        #expect(sent.commit == model.headCommit)
        #expect(sent.dependencyIds == expected)
        #expect(sent.note == "Read against the code.")
        #expect(sent.meta.repoID == DemoDocs.scope.repoID)
        #expect(!sent.meta.idempotencyKey.isEmpty)
        #expect(model.error == nil)
        #expect(!model.isConfirming)
        // The header seal now reads from the session.
        #expect(session.seal?.commit == model.headCommit)
        #expect(session.detail?.clocks.validity.state == .verifiedCurrent)
    }

    @Test func aBlankNoteIsNotSent() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session)
        await model.load()
        model.draft?.note = "   "
        #expect(await model.confirm())
        let sent = try #require(await harness.backend.requests("documents.verify", as: DocumentsVerifyParams.self).first)
        #expect(sent.note == nil)
    }

    @Test func aFailureShowsInlineWithTheServersKeyAndARetryKeepsTheKey() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session)
        await model.load()
        await harness.backend.failNext("documents.verify", rpcError(.unavailable, key: "error.unavailable", retryable: true))
        #expect(await model.confirm() == false)
        let error = try #require(model.error)
        #expect(error.messageKey == "error.unavailable")
        #expect(error.message == ReaderError(kind: .unavailable).message)
        #expect(model.phase == .ready)
        #expect(model.canConfirm)
        #expect(harness.session.seal == nil)

        #expect(await model.confirm())
        #expect(model.error == nil)
        let sent = await harness.backend.requests("documents.verify", as: DocumentsVerifyParams.self)
        #expect(sent.count == 2)
        #expect(sent[0].meta.idempotencyKey == sent[1].meta.idempotencyKey)
    }

    @Test func aMovedHeadReadsTheNewProposalAndKeepsTheSentence() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session)
        await model.load()
        await harness.backend.failNext("documents.verify", rpcError(.conflict, key: "error.verify.head_moved"))
        #expect(await model.confirm() == false)
        #expect(model.error?.messageKey == "error.verify.head_moved")
        #expect(model.phase == .ready)
        #expect(model.draft != nil)
        #expect(await harness.backend.callCount("documents.verification") == 2)
        #expect(model.canConfirm)
    }

    @Test func aMovedHeadKeepsTheCheckedDependenciesAndTheNoteAndShowsTheNewHead() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session)
        await model.load()
        let original = try #require(model.draft)
        let toggled = try #require(original.dependencies.first { $0.defaultChecked }).dependencyID
        model.toggle(toggled)
        model.draft?.note = "Checked the trim ranges by hand."
        let expected = try #require(model.draft).selected
        #expect(!expected.contains(toggled))
        let info = try #require(harness.session.panels?.verification)
        let movedHead = "feedface00112233445566778899aabbccddeeff"
        #expect(movedHead != original.headCommit)
        await harness.backend.on("documents.verification", DocumentsVerificationParams.self) { _ in
            var moved = info
            moved.proposal.headCommit = movedHead
            return moved
        }
        await harness.backend.failNext("documents.verify", rpcError(.conflict, key: "error.verify.head_moved"))
        #expect(await model.confirm() == false)
        #expect(model.phase == .ready)
        let reloaded = try #require(model.draft)
        #expect(reloaded.headCommit == movedHead)
        #expect(model.headCommit == movedHead)
        #expect(reloaded.selected == expected)
        #expect(reloaded.note == "Checked the trim ranges by hand.")
        #expect(model.error?.messageKey == "error.verify.head_moved")
    }
}

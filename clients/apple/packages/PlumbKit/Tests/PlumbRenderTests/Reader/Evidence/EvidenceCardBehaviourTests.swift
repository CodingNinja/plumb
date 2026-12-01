import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import SwiftUI
import Testing

@Suite("Evidence card keys and unfold")
struct EvidenceCardKeyTests {
    @Test func lettersMeanTheFourAnswers() {
        func key(_ text: String, modifiers: Bool = false, voiceOver: Bool = false) -> EvidenceKey? {
            EvidenceKey.resolve(characters: text, hasModifiers: modifiers, voiceOverRunning: voiceOver)
        }
        #expect(key("v") == .judge(.stillTrue))
        #expect(key("C") == .judge(.wrongNow))
        #expect(key("h") == .judge(.describesPast))
        #expect(key("p") == .copyFixPrompt)
        #expect(key("x") == nil)
        #expect(key("v", modifiers: true) == nil)
        #expect(key("") == nil)
    }

    @Test func theKeysAreInertWhileVoiceOverRuns() {
        for letter in ["v", "c", "h", "p"] {
            #expect(EvidenceKey.resolve(characters: letter, hasModifiers: false, voiceOverRunning: true) == nil)
        }
    }

    @Test func keyCapsMatchTheLetters() {
        #expect(ReaderFindingAction.allCases.map(\.keyLetter) == ["V", "C", "H"])
        #expect(EvidenceKey.copyFixPrompt.letter == "P")
    }

    @Test func theUnfoldUsesTheStandardMotionAndACrossfadeUnderReduceMotion() {
        #expect(EvidenceCardUnfold<EmptyView>.animation(reduceMotion: false) == DS.Motion.standard)
        #expect(EvidenceCardUnfold<EmptyView>.animation(reduceMotion: true) == DS.Motion.reduced)
    }

    @Test func thePopoverIs360Wide() {
        #expect(ClaimPopoverView.width == 360)
    }
}

@Suite("Evidence card controller")
@MainActor
struct EvidenceCardControllerTests {
    private final class Log: @unchecked Sendable {
        var opened: [EvidenceCardModel.Chip] = []
        var refuted: [String] = []
        var copied: [String] = []
    }

    private func controller(_ harness: ReaderHarness, claim: String, log: Log) -> EvidenceCardController {
        EvidenceCardController(
            claimID: claim, session: harness.session, formatting: EvidenceFixtures.formatting,
            hooks: EvidenceCardHooks(
                openCode: { log.opened.append($0) }, recordRefuted: { log.refuted.append($0) }, copy: { log.copied.append($0) }
            )
        )
    }

    @Test func loadingShowsTheRecordedClaim() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let card = controller(harness, claim: DemoDocs.ratesClaim, log: Log())
        #expect(card.phase == .loading)
        await card.load()
        let model = try #require(card.model)
        #expect(model.claimID == DemoDocs.ratesClaim)
        #expect(!model.text.isEmpty)
        #expect(await harness.backend.callCount("claims.get") == 1)
    }

    @Test func aFailedLoadSaysWhy() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let card = controller(harness, claim: "c_missing", log: Log())
        await card.load()
        guard case .failed = card.phase else { Issue.record("expected failed, got \(card.phase)"); return }
    }

    @Test func anAnswerGoesThroughTheSessionAndTheCardReloads() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let card = controller(harness, claim: DemoDocs.ratesClaim, log: Log())
        await card.load()
        let before = try #require(card.model)
        let action = try #require(before.actions.first)
        await card.perform(action)
        let sent = try #require(await harness.backend.requests("findings.setState", as: FindingsSetStateParams.self).first)
        #expect(sent.state == action.judgment)
        #expect(!card.isBusy)
        #expect(card.notice == nil)
        #expect(await harness.backend.callCount("claims.get") == 2)
    }

    @Test func aConflictShowsTheSentenceAndReloads() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let card = controller(harness, claim: DemoDocs.ratesClaim, log: Log())
        await card.load()
        let action = try #require(card.model?.actions.first)
        await harness.backend.failNext("findings.setState", rpcError(.conflict, key: "error.finding_changed"))
        await card.perform(action)
        #expect(card.notice == "This changed since you opened it. Review it again.")
        #expect(await harness.backend.callCount("claims.get") == 2)
    }

    @Test func copyFixPromptCopiesTheFindingsPrompt() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let log = Log()
        let card = controller(harness, claim: DemoDocs.ratesClaim, log: log)
        await card.load()
        let model = try #require(card.model)
        let finding = try await harness.session.loadFinding(try #require(model.findingID))
        await card.copyFixPrompt()
        #expect(log.copied == [finding.fixPrompt])
        #expect(card.notice == "Fix copied. Paste it into your AI assistant.")
    }

    @Test func openCodeAndRecordRefutedAreHandedToTheHost() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let log = Log()
        let card = controller(harness, claim: DemoDocs.ratesClaim, log: log)
        await card.load()
        card.recordRefuted()
        #expect(log.refuted == [DemoDocs.ratesClaim])
        card.openCode()
        #expect(log.opened.count == (card.model?.codeChip == nil ? 0 : 1))
        // The card itself recorded nothing.
        #expect(await harness.backend.callCount("refutations.record") == 0)
    }

    @Test func aKeyThatTheClaimDoesNotOfferDoesNothing() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        var claim = try await harness.session.loadClaim(DemoDocs.ratesClaim, force: true)
        claim.actions = claim.actions.filter { $0.action != .wrongNow }
        let served = claim
        await harness.backend.on("claims.get", ClaimsGetParams.self) { _ in served }
        let card = controller(harness, claim: DemoDocs.ratesClaim, log: Log())
        await card.load(force: true)
        #expect(card.model?.actions == [.stillTrue, .describesPast])
        await card.handle(.judge(.wrongNow))
        #expect(await harness.backend.callCount("findings.setState") == 0)
    }
}

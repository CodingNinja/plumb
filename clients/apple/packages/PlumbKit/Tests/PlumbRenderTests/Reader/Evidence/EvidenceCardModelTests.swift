import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

@Suite("Evidence card model")
struct EvidenceCardModelTests {
    private func model(_ claim: ClaimDetail) -> EvidenceCardModel {
        EvidenceCardModel(claim, formatting: EvidenceFixtures.formatting)
    }

    @Test func everyStatusMapsToItsMarkerState() {
        let pairs = EvidenceFixtures.states.map { model(EvidenceFixtures.claim($0)).state }
        #expect(pairs == DSClaimState.allCases)
    }

    @Test func assertedAndHedgedStrengthReadAsTheSpecSays() {
        #expect(model(EvidenceFixtures.claim(.supported)).strength == "Asserted")
        #expect(model(EvidenceFixtures.claim(.supported, hedge: "nearest relative")).strength == "Hedged: ‘nearest relative’")
        var noCue = EvidenceFixtures.claim(.supported)
        noCue.strength = .hedged
        #expect(model(noCue).strength == "Hedged")
    }

    @Test func theRepoLabelMappingIsShownOnlyWhenTheRepoHasOne() {
        #expect(model(EvidenceFixtures.claim(.supported)).repoLabel == nil)
        let label = EpistemicLabel(repoLabel: "INFERRED", mapsTo: .hedged)
        #expect(model(EvidenceFixtures.claim(.supported, hedge: "probably", label: label)).repoLabel == "Repo label: INFERRED → hedged")
        let read = EpistemicLabel(repoLabel: "OWNER-STATED", mapsTo: .asserted)
        #expect(model(EvidenceFixtures.claim(.supported, label: read)).repoLabel == "Repo label: OWNER-STATED → asserted")
    }

    @Test func chipsKeepTheirOrderKindsAndChangedDots() {
        let card = model(EvidenceFixtures.claim(.evidenceChanged))
        #expect(card.chips.map(\.text) == ["trim_broadcast.cpp:42", "capture_20261110.md"])
        #expect(card.chips.map(\.kind) == [.file, .document])
        #expect(card.chips.map(\.changedSinceVerified) == [true, false])
        #expect(card.codeChip?.path == "src/trim_broadcast.cpp")
        #expect(card.codeChip?.line == 42)
        #expect(card.seal == EvidenceCardModel.Seal(commit: "a83f21d", date: "Oct 14", actor: "you"))
    }

    @Test func theMiniDiffSplitsWasAndNowIntoLines() throws {
        let card = model(EvidenceFixtures.claim(.evidenceChanged))
        let change = try #require(card.changes.first)
        #expect(change.removed == ["kBroadcastHz = 10;"])
        #expect(change.added == ["kBroadcastHz = config.trimHz;"])
        #expect(model(EvidenceFixtures.claim(.supported)).changes.isEmpty)
    }

    @Test func hunksStandInWhenTheFactsCarryNoLines() {
        var claim = EvidenceFixtures.claim(.evidenceChanged)
        claim.whatChanged = [ChangeFact(text: "Changed in 9f0e2b1", basis: .observed)]
        let lines = (0 ..< 5).flatMap { [DiffLine(op: .removed, text: "old \($0)"), DiffLine(op: .added, text: "new \($0)"), DiffLine(op: .context, text: "same")] }
        claim.changedHunks = [DiffHunk(oldStart: 1, oldLines: 5, newStart: 1, newLines: 5, lines: lines)]
        let change = model(claim).changes
        #expect(change.count == 1)
        #expect(change[0].heading == "Changed in 9f0e2b1")
        #expect(change[0].removed.count + change[0].added.count == EvidenceCardModel.hunkLineLimit)
        #expect(!change[0].removed.contains("same"))
    }

    @Test func theAIReadAppearsOnlyWhenThereIsOneAndKeepsItsProvenance() {
        #expect(model(EvidenceFixtures.claim(.evidenceChanged)).aiRead == nil)
        let read = model(EvidenceFixtures.claim(.evidenceChanged, ai: true)).aiRead
        #expect(read?.model == "plumb-local-1")
        #expect(read?.promptVersion == 3)
        #expect(EvidenceCardModel.version("v12") == 12)
        #expect(EvidenceCardModel.version("beta") == 0)
    }

    @Test func theAnswersFollowTheClaimsOwnMappingInKeyOrder() {
        #expect(model(EvidenceFixtures.claim(.evidenceChanged)).actions == [.stillTrue, .wrongNow, .describesPast])
        var partial = EvidenceFixtures.claim(.evidenceChanged)
        partial.actions = [ClaimActionMapping(action: .describesPast, sets: .historical), ClaimActionMapping(action: .stillTrue, sets: .verifiedCorrect)]
        #expect(model(partial).actions == [.stillTrue, .describesPast])
        var noFinding = EvidenceFixtures.claim(.evidenceChanged)
        noFinding.findingID = nil
        let card = model(noFinding)
        #expect(card.actions.isEmpty)
        #expect(!card.canCopyFixPrompt)
    }

    @Test func aRefutedClaimShowsWhyWhoAndWhenAndOffersNoRecordEntry() {
        let card = model(EvidenceFixtures.claim(.refuted))
        #expect(card.refutation?.reason == "The loop runs at 20 Hz since the config change.")
        #expect(card.refutation?.actor == "you")
        #expect(card.refutation?.date == "Oct 21")
        #expect(card.refutation?.correctStatement == "Trim broadcasts at 20 Hz.")
        #expect(!card.canRecordRefuted)
        #expect(!card.canCopyFixPrompt)
        #expect(model(EvidenceFixtures.claim(.supported)).canRecordRefuted)
    }

    @Test func aClaimNeverVerifiedHasNoSeal() {
        #expect(model(EvidenceFixtures.claim(.unsupported)).seal == nil)
    }

    @Test func aClaimNotCheckedYetIsNeverCalledAIAndShowsNoSeal() {
        let claim = EvidenceFixtures.claim(.aiUnchecked)
        // Even a document-wide verification that reached the client must not sit beside "Not checked yet".
        var verified = claim
        verified.lastVerified = VerificationStamp(commit: "981148e0000000000000000000000000000000", verifiedAt: EvidenceFixtures.verifiedAt, by: EvidenceFixtures.you)
        for candidate in [claim, verified] {
            let model = model(candidate)
            #expect(model.state.word == "Not checked yet")
            #expect(model.seal == nil)
            #expect(!model.spokenSummary.contains("AI"))
        }
    }

    @Test func notCheckedYetAndNothingSupportsItAreDifferentWords() {
        #expect(EvidenceText.notChecked != EvidenceText.noEvidence)
        #expect(EvidenceText.notChecked.hasPrefix("Not checked yet"))
        #expect(EvidenceText.noEvidence == "No supporting evidence found")
        for wording in [ReaderWording.technical, .plain] {
            #expect(!wording.recordRefutedNote.contains("re-derive"))
        }
    }

    @Test func theSpokenSummaryNamesTheClaimStateStrengthAndEvidence() {
        let summary = model(EvidenceFixtures.claim(.evidenceChanged, ai: true)).spokenSummary
        #expect(summary.contains("Trim position broadcasts at 10 Hz"))
        #expect(summary.contains("Evidence changed"))
        #expect(summary.contains("Asserted"))
        #expect(summary.contains("2 evidence items"))
        #expect(summary.contains("AI read"))
    }

    @Test func everyWireEvidenceKindHasAPresentationKind() {
        let wire = [EvidenceRef(kind: .file, label: "a", basis: .observed), EvidenceRef(kind: .literal, label: "b", basis: .observed),
                    EvidenceRef(kind: .symbol, label: "c", basis: .observed), EvidenceRef(kind: .commit, label: "d", basis: .observed),
                    EvidenceRef(kind: .verification, label: "e", basis: .judged), EvidenceRef(kind: .document, label: "f", basis: .observed),
                    EvidenceRef(kind: .session, label: "g", basis: .attested), EvidenceRef(kind: .fact, label: "h", basis: .observed)]
        #expect(wire.map(EvidenceCardModel.kind(of:)) == [.file, .file, .symbol, .commit, .commit, .document, .document, .anchor])
    }
}

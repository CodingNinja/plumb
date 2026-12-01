import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// pp-10: the one sentence in the reader header. It must say what is true and never claim "Up to date" before it knows.
@Suite("Reader sentence")
struct ReaderSentenceModelTests {
    private let formatting = ReaderFormatting(
        locale: Locale(identifier: "en_US"), timeZone: TimeZone(identifier: "UTC")!, now: InspectorFixtures.now
    )

    private func detail(
        band: FreshnessBand = .fresh, validity: ValidityState = .verifiedCurrent, reason: String? = nil,
        stale: Bool = false, indexing: Bool = false, topReason: String? = nil
    ) -> DocumentDetail {
        var detail = InspectorFixtures.bareDetail
        detail.clocks.freshness.band = band
        detail.clocks.freshness.topReason = topReason
        detail.clocks.validity.state = validity
        detail.clocks.validity.reason = reason
        detail.meta = ResultMeta(
            snapshotID: "s1", generation: 1, indexedAt: InspectorFixtures.ago(days: 3), stale: stale,
            indexing: indexing ? IndexProgress(repoID: "r_1", phase: .parse, done: 1, total: 10) : nil
        )
        return detail
    }

    private func sentence(_ detail: DocumentDetail, overlays: [RenderOverlay] = [], ready: Bool = true, failed: Bool = false, ai: Bool = true) -> ReaderSentenceModel {
        ReaderSentenceModel(
            detail: detail, inputs: .init(overlays: overlays, isReady: ready, failed: failed, aiAvailable: ai), formatting: formatting
        )
    }

    private func claim(_ id: String, _ state: DSClaimState, at start: Int, basis: DSBasis = .observed) -> RenderOverlay {
        RenderOverlay(id: id, state: .claim(state), sourceRange: start ..< start + 5, basis: basis)
    }

    // MARK: Each sentence

    @Test("a checked page with nothing changed says Up to date and when it was checked")
    func upToDate() {
        let model = sentence(detail())
        #expect(model.kind == .upToDate)
        #expect(model.text == "Up to date: checked 3 days ago")
        #expect(model.tone == .ok && !model.hasDetail && model.symbol == "checkmark.circle")
        #expect(!model.help.isEmpty)
    }

    @Test("a statement whose evidence changed makes the sentence about statements: one, or many")
    func statementsAtRisk() {
        let one = sentence(detail(), overlays: [claim("a", .evidenceChanged, at: 10)])
        #expect(one.kind == .statementsAtRisk(1))
        #expect(one.text == "1 statement here may no longer be true")
        let two = sentence(detail(), overlays: [claim("a", .evidenceChanged, at: 10), claim("b", .contradicted, at: 30)])
        #expect(two.text == "2 statements here may no longer be true")
        #expect(two.tone == .act && two.hasDetail && two.opensStatements)
        #expect(two.help.contains("Open the list"))
    }

    @Test("statements are listed in reading order, once each, and only the ones that may be wrong count")
    func readingOrderAndWhatCounts() {
        let overlays = [
            claim("late", .evidenceChanged, at: 500), claim("early", .contradicted, at: 20), claim("early", .contradicted, at: 20),
            claim("fine", .supported, at: 100), claim("refuted", .refuted, at: 120), claim("unchecked", .aiUnchecked, at: 140),
            RenderOverlay(id: "finding", state: .finding(.high), sourceRange: 200 ..< 210, basis: .observed),
        ]
        let model = sentence(detail(), overlays: overlays)
        #expect(model.statements.map(\.id) == ["early", "late"])
        #expect(model.kind == .statementsAtRisk(2))
    }

    @Test("with AI off a hypothesis is not counted, so the sentence never rests on something the page hides")
    func hypothesesNeedAI() {
        let hypothesis = claim("h", .evidenceChanged, at: 10, basis: .hypothesis)
        #expect(sentence(detail(), overlays: [hypothesis], ai: true).kind == .statementsAtRisk(1))
        let off = sentence(detail(), overlays: [hypothesis], ai: false)
        #expect(off.kind == .upToDate)
        #expect(off.statements.isEmpty)
    }

    @Test("broken evidence, a suspected inaccuracy or a stale page says Needs a look, with the reason when there is one")
    func needsALook() {
        let broken = sentence(detail(validity: .evidenceBroken, reason: "1 referenced symbol is missing"))
        #expect(broken.kind == .needsALook)
        #expect(broken.text == "Needs a look: 1 referenced symbol is missing")
        #expect(broken.tone == .act && broken.hasDetail)
        #expect(sentence(detail(validity: .suspectedInaccurate)).text == "Needs a look: something it points to has changed or is missing")
        #expect(sentence(detail(band: .stale)).kind == .needsALook)
    }

    @Test("a drifting page, or one whose code changed after the last check, says May be out of date and why")
    func mayBeOutOfDate() {
        let drifted = sentence(detail(band: .drifting, topReason: "8 of 11 dependencies changed"))
        #expect(drifted.kind == .mayBeOutOfDate)
        #expect(drifted.text == "May be out of date: 8 of 11 dependencies changed")
        #expect(drifted.tone == .watch)
        #expect(sentence(detail(validity: .drifted)).text == "May be out of date: something it is based on has changed")
        #expect(sentence(detail(stale: true)).text == "May be out of date: the code changed after Plumb's last check")
    }

    @Test("a page with no checks yet says Not checked yet, not Up to date")
    func notCheckedYet() {
        let model = sentence(detail(band: .unknown, validity: .unknown))
        #expect(model.kind == .notCheckedYet)
        #expect(model.text == "Not checked yet")
        #expect(model.tone == .quiet && model.symbol == "circle.dashed")
    }

    @Test("a record of the past is kept as a record and makes no health claim, even with statements")
    func keptAsRecord() {
        let model = sentence(detail(band: .exempt), overlays: [claim("a", .evidenceChanged, at: 1)])
        #expect(model.kind == .keptAsRecord)
        #expect(model.text.hasPrefix("Kept as a record"))
        #expect(model.tone == .quiet)
    }

    // MARK: Never overclaim

    @Test("before the page's statements have arrived it says Checking, never Up to date")
    func checkingBeforeTheOverlaysArrive() {
        let model = sentence(detail(), ready: false)
        #expect(model.kind == .checking)
        #expect(model.text == "Checking…")
        #expect(sentence(detail()).kind == .upToDate)
    }

    @Test("while a check is running it says Checking, even with everything else known")
    func checkingWhileIndexing() {
        let model = sentence(detail(indexing: true))
        #expect(model.kind == .checking)
        // A running check also explains a stale snapshot, so it does not read as May be out of date.
        #expect(sentence(detail(stale: true, indexing: true)).kind == .checking)
    }

    @Test("statements that could not be read claim nothing either way")
    func unavailable() {
        let model = sentence(detail(), ready: false, failed: true)
        #expect(model.kind == .unavailable)
        #expect(model.text == "Couldn't read this page's checks just now")
        #expect(model.tone == .quiet && !model.hasDetail)
    }

    @Test("the default inputs know nothing yet, so they never say Up to date")
    func defaultInputsAreCautious() {
        let model = ReaderSentenceModel(detail: detail(), inputs: .init(), formatting: formatting)
        #expect(model.kind == .checking)
    }

    @Test("the tooltip is the help, then who verified the page")
    func tooltip() {
        let model = ReaderSentenceModel(
            detail: detail(), inputs: .init(isReady: true), verification: "Verified 13 Nov · a83f21d · by you", formatting: formatting
        )
        #expect(model.tooltip == model.help + " Verified 13 Nov · a83f21d · by you")
        #expect(sentence(detail()).tooltip == sentence(detail()).help)
    }

    // MARK: How long ago

    @Test("when Plumb last checked is said in words: just now, hours, yesterday, days")
    func checkedAge() {
        let now = InspectorFixtures.now
        #expect(formatting.checkedAge(now.addingTimeInterval(-30)) == "just now")
        #expect(formatting.checkedAge(now.addingTimeInterval(-2 * 3600)) == "2 hours ago")
        #expect(formatting.checkedAge(now.addingTimeInterval(-86_400)) == "yesterday")
        #expect(formatting.checkedAge(now.addingTimeInterval(-3 * 86_400)) == "3 days ago")
    }
}

import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

/// What a person meets on Today (qa-03): the briefing never opens with a big number, each card carries the plain
/// choices for its menu and VoiceOver, ⌘C copies the claim, the sentence-case section names, and the keyboard moves
/// between cards from the first one.
@MainActor
@Suite("Today briefing behaviour (qa-03)", .timeLimit(.minutes(5)))
struct TodayBriefingBehaviourTests {
    private func findings(_ count: Int) -> [TodayItem] {
        // The first five have a findings.get fixture (the daemon's own ids); the rest only need to be shown.
        (0 ..< count).map { TodayFixtures.finding("i_\($0)", findingID: $0 < 5 ? TriageFixtureIDs.findings[$0] : nil, doc: "d_\($0)") }
    }

    private func screenData(_ harness: TriageHarness) -> TodayScreenData {
        TodayScreenData(
            model: harness.model, triage: harness.controller, toast: nil, notice: nil, offerVisible: false,
            locale: Locale(identifier: "en_US"), timeZone: TimeZone(identifier: "UTC") ?? .current
        )
    }

    // MARK: Counts and headline (TOD-02, TOD-03)

    @Test("with 250 items the opening names the handful, never 250; the rest are counted as waiting")
    func manyItems() async throws {
        let harness = try await TriageHarness(items: findings(250))
        let briefing = screenData(harness).briefing
        let opening = try String(localized: #require(briefing.opening))
        #expect(!opening.contains("250"), "the opening is a calm sentence, not the size of the backlog: \(opening)")
        #expect(opening.contains("Seven"), "\(opening)")
        #expect(briefing.cards.count == BriefingRanker.handfulLimit)
        let waiting = try String(localized: #require(briefing.waitingLine))
        #expect(waiting.contains("243"), "what waits is counted honestly: \(waiting)")
        #expect(!opening.contains("\u{2192}"), "never 'start \u{2192} remaining'")
    }

    @Test("with nothing to judge the opening says so and the ending shows")
    func nothing() async throws {
        let harness = try await TriageHarness(items: [])
        let briefing = screenData(harness).briefing
        #expect(try String(localized: #require(briefing.opening)).contains("Nothing needs a look"))
        #expect(briefing.cards.isEmpty)
    }

    // MARK: Cards (TOD-04, TOD-06, TOD-11, TOD-24)

    @Test("a card carries the plain choices its item allows, in the same order as the one-item view")
    func cardChoices() async throws {
        let harness = try await TriageHarness(items: findings(3))
        let cards = screenData(harness).briefing.cards
        #expect(cards.count == 3)
        for card in cards {
            #expect(card.decisions.map(\.decision) == [.updateDoc, .stillTrue, .notImportant])
            #expect(card.decisions.first?.isMain == true)
            #expect(card.decisions.allSatisfy { $0.help != nil }, "every choice explains itself in a tooltip")
        }
    }

    @Test("an item with no judgments offers no choices (the menu then shows Open and Copy only)")
    func noChoices() async throws {
        let harness = try await TriageHarness(items: [TodayFixtures.item("i_0", actions: [])])
        let card = try #require(screenData(harness).briefing.cards.first)
        #expect(card.decisions.isEmpty)
    }

    @Test("Copy puts the claim, where it is and what it rests on on the clipboard")
    func copyText() async throws {
        let harness = try await TriageHarness(items: findings(1))
        let card = try #require(screenData(harness).briefing.cards.first)
        let lines = card.copyText.split(separator: "\n").map(String.init)
        #expect(lines.first == card.title)
        #expect(lines.contains(card.place))
        #expect(lines.contains("line"), "the strongest evidence is the last line: \(lines)")
    }

    @Test("VoiceOver reads a card once, in one sentence: how serious, the claim, where, why (no doubled words)")
    func spoken() async throws {
        let harness = try await TriageHarness(items: findings(1))
        let card = try #require(screenData(harness).briefing.cards.first)
        let parts = card.spokenLabel.components(separatedBy: ", ")
        #expect(parts.count >= 3)
        #expect(parts.contains(card.title))
        #expect(Set(parts).count == parts.count, "no word is spoken twice: \(card.spokenLabel)")
    }

    // MARK: Words (TOD-15, TOD-17)

    @Test("the section names are sentence case")
    func sectionNames() {
        #expect(String(localized: ShellText.today("today.section.later")) == "Later")
        #expect(String(localized: ShellText.today("today.section.resolved")) == "Resolved this week")
        #expect(String(localized: ShellText.today("today.section.needs_you")) == "Needs a look")
        #expect(String(localized: ShellText.today("today.card.open")) == "Open")
        #expect(String(localized: ShellText.today("today.card.copy")) == "Copy")
    }

    @Test("a batch's name reads as a sentence about the items, one and many")
    func batchNames() {
        #expect(String(localized: UndoVerb.confirm.batchName(count: 12)) == "Confirm 12 items as problems")
        #expect(String(localized: UndoVerb.verifiedCorrect.batchName(count: 1)) == "Mark 1 item verified")
        #expect(String(localized: UndoVerb.dismiss.batchName(count: 12)) == "Dismiss 12 items")
        #expect(String(localized: UndoVerb.workingNotes.name) == String(localized: ShellText.undo("undo.name.working_notes")))
        #expect(String(localized: UndoVerb.workingNotes.name) == "Mark Working Notes")
    }

    // MARK: Failed judgment (b2-47 owed bug, fixed by b2-51)

    @Test("a judgment the daemon cannot save gives the card back at once, with a notice and Try Again")
    func failedJudgmentComesBack() async throws {
        let harness = try await TriageHarness(items: findings(3))
        let backend = FailingWritesBackend(wrapping: harness.backend.fixture)
        let triage = TriageController(model: harness.model, backend: backend, clock: harness.clock)
        let model = harness.model
        let id = try #require(model.handful.first?.id)
        #expect(model.handful.map(\.id).contains(id))

        // What TodayDestination.decide does for "Not important".
        model.beginDecision(entryID: id, itemIDs: [id])
        #expect(!model.handful.map(\.id).contains(id), "the card leaves at once when the person answers")
        triage.focus(id)
        triage.perform(.dismiss, extent: .item)
        await triage.idle()

        #expect(model.handful.map(\.id).contains(id), "a failed answer must not hide the card until reload")
        #expect(triage.notice == .couldNotSave)
        #expect(triage.failedJudgment != nil)
        #expect(model.handful.first?.id == id, "it comes back where it was")

        // Try Again, with the daemon back.
        backend.failing = false
        triage.retryFailedJudgment()
        await triage.idle()
        #expect(triage.failedJudgment == nil)
        #expect(triage.notice == nil)
        #expect(!model.handful.map(\.id).contains(id), "the second try was saved: the card is gone")
        #expect(backend.writeCount == 2)
    }

    @Test("dismissing the notice drops Try Again")
    func dismissDropsRetry() async throws {
        let harness = try await TriageHarness(items: findings(2))
        let backend = FailingWritesBackend(wrapping: harness.backend.fixture)
        let triage = TriageController(model: harness.model, backend: backend, clock: harness.clock)
        let id = try #require(harness.model.handful.first?.id)
        harness.model.beginDecision(entryID: id, itemIDs: [id])
        triage.focus(id)
        triage.perform(.dismiss, extent: .item)
        await triage.idle()
        triage.dismissNotice()
        #expect(triage.failedJudgment == nil)
        #expect(triage.notice == nil)
    }

    @Test("an answer that conflicts with newer evidence also gives the card back, without Try Again")
    func conflictComesBack() async throws {
        let harness = try await TriageHarness(items: findings(3))
        harness.backend.failNextSetStateWithConflict()
        let model = harness.model
        let id = try #require(model.handful.first?.id)
        model.beginDecision(entryID: id, itemIDs: [id])
        harness.controller.focus(id)
        harness.controller.perform(.dismiss, extent: .item)
        await harness.controller.idle()
        #expect(model.handful.map(\.id).contains(id))
        #expect(harness.controller.failedJudgment == nil)
    }

    // MARK: Keyboard (TOD-01)

    @Test("on arrival the first card has the keyboard, and after Esc the card that was open has it again")
    func initialFocus() {
        let ids = ["a", "b", "c"]
        #expect(BriefingFocus.initial(in: ids, returningTo: nil) == "a")
        #expect(BriefingFocus.initial(in: ids, returningTo: "c") == "c")
        #expect(BriefingFocus.initial(in: ids, returningTo: "gone") == "a")
        #expect(BriefingFocus.initial(in: [], returningTo: nil) == nil)
    }

    @Test("\u{2193} and \u{2191} move one card and stop at the ends; with no focus \u{2193} lands on the first card")
    func arrows() {
        let ids = ["a", "b", "c"]
        #expect(BriefingFocus.moved(from: "a", by: 1, in: ids) == "b")
        #expect(BriefingFocus.moved(from: "c", by: 1, in: ids) == "c")
        #expect(BriefingFocus.moved(from: "a", by: -1, in: ids) == "a")
        #expect(BriefingFocus.moved(from: nil, by: 1, in: ids) == "a")
        #expect(BriefingFocus.moved(from: "a", by: 1, in: []) == nil)
    }

    @Test("when the focused card leaves, the keyboard goes to the card that took its place, or the one before at the end")
    func removal() {
        #expect(BriefingFocus.afterRemoval(of: "b", old: ["a", "b", "c"], new: ["a", "c"]) == "c")
        #expect(BriefingFocus.afterRemoval(of: "c", old: ["a", "b", "c"], new: ["a", "b"]) == "b")
        #expect(BriefingFocus.afterRemoval(of: "a", old: ["a"], new: []) == nil)
        #expect(BriefingFocus.afterRemoval(of: "b", old: ["a", "b", "c"], new: ["a", "b", "c"]) == "b", "still there: unchanged")
    }
}

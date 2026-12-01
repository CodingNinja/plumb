import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// b2-51: a decision the daemon never got gives its cards back where they were, says so in plain words, and Try
/// Again sends the same decision once more. A conflict has its own notice and no Try Again.
@MainActor
@Suite("A judgment that fails")
struct FailedJudgmentTests {
    private static let ids = TriageFixtureIDs.findings

    private func findings(_ count: Int = 3) -> [TodayItem] {
        (0 ..< count).map { TodayFixtures.finding("i_\($0)", findingID: Self.ids[$0]) }
    }

    /// The briefing's own step: the view hides the entry's items the moment the person decides.
    private func decide(_ harness: TriageHarness, _ ids: [String]) {
        let entry = harness.model.liveEntries.first { $0.items.contains { ids.contains($0.itemID) } }
        harness.model.beginDecision(entryID: entry?.id ?? ids[0], itemIDs: ids)
    }

    @Test("the cards are hidden at once, come back when the write fails, and the notice offers Try Again")
    func failureGivesCardsBack() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.backend.failNextSetState()
        let before = harness.model.liveEntries.flatMap { $0.items.map(\.itemID) }
        #expect(before.contains("i_0"))
        harness.controller.focus("i_0")
        decide(harness, ["i_0"])
        #expect(harness.model.decided == ["i_0"], "gone from the briefing the moment the person decides")
        harness.controller.perform(.confirm, extent: .item)
        await harness.controller.idle()
        #expect(harness.model.decided.isEmpty, "the card is back where it was, not left hidden until the next load")
        #expect(harness.model.liveEntries.flatMap { $0.items.map(\.itemID) } == before)
        #expect(harness.controller.notice == .couldNotSave)
        #expect(harness.controller.failedJudgment?.itemIDs == ["i_0"])
        #expect(harness.model.needsYou.map(\.itemID).contains("i_0"), "nothing was removed from the queue")
    }

    @Test("Try Again hides the items again, sends the same decision, and clears the notice")
    func tryAgain() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.backend.failNextSetState()
        harness.controller.focus("i_1")
        decide(harness, ["i_1"])
        harness.controller.perform(.confirm, extent: .item)
        await harness.controller.idle()
        #expect(harness.controller.notice == .couldNotSave)
        let firstTry = try #require(harness.backend.setStateAttempts.first)

        harness.controller.retryFailedJudgment()
        #expect(harness.model.decided == ["i_1"], "hidden again at once, as the first try did")
        #expect(harness.controller.notice == nil)
        await harness.controller.idle()
        let sent = harness.backend.setStateAttempts
        #expect(sent.count == 2, "the failed try and the second try both reached the backend")
        #expect(harness.setStates.count == 1, "only the second try was saved")
        #expect(sent.last?.findingIds == firstTry.findingIds)
        #expect(sent.last?.state == firstTry.state)
        #expect(sent.last?.extent == firstTry.extent)
        #expect(harness.controller.notice == nil, "the second try worked, so nothing is left to say")
        #expect(harness.controller.failedJudgment == nil)
        #expect(harness.model.decided == ["i_1"])
    }

    @Test("a second failure on Try Again shows the same notice again, with the cards back")
    func tryAgainFailsAgain() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.backend.failNextSetState(2)
        harness.controller.focus("i_0")
        decide(harness, ["i_0"])
        harness.controller.perform(.confirm, extent: .item)
        await harness.controller.idle()
        harness.controller.retryFailedJudgment()
        await harness.controller.idle()
        #expect(harness.controller.notice == .couldNotSave)
        #expect(harness.controller.failedJudgment != nil)
        #expect(harness.model.decided.isEmpty)
    }

    @Test("dismissing the notice drops the retry: Try Again then does nothing")
    func dismissDropsRetry() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.backend.failNextSetState()
        harness.controller.focus("i_0")
        decide(harness, ["i_0"])
        harness.controller.perform(.confirm, extent: .item)
        await harness.controller.idle()
        harness.controller.dismissNotice()
        #expect(harness.controller.notice == nil)
        #expect(harness.controller.failedJudgment == nil)
        harness.controller.retryFailedJudgment()
        await harness.controller.idle()
        #expect(harness.backend.setStateAttempts.count == 1, "no second write after the notice was dismissed")
    }

    @Test("a conflict keeps its own notice, sets no retry, and the cards come back too")
    func conflictHasNoRetry() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.backend.failNextSetStateWithConflict()
        harness.controller.focus("i_0")
        decide(harness, ["i_0"])
        harness.controller.perform(.confirm, extent: .item)
        await harness.controller.idle()
        guard case .evidenceChanged = harness.controller.notice else {
            Issue.record("expected the evidence-changed notice, got \(String(describing: harness.controller.notice))")
            return
        }
        #expect(harness.controller.failedJudgment == nil, "the same answer would conflict again")
        #expect(harness.model.decided.isEmpty)
    }

    @Test("the screen data carries Try Again only for a failed judgment")
    func screenCarriesRetry() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.backend.failNextSetState()
        harness.controller.focus("i_0")
        decide(harness, ["i_0"])
        harness.controller.perform(.confirm, extent: .item)
        await harness.controller.idle()
        let data = TodayScreenData(model: harness.model, triage: harness.controller, toast: nil, notice: harness.controller.notice?.text, offerVisible: false)
        #expect(data.noticeRetry != nil)
        harness.controller.dismissNotice()
        let after = TodayScreenData(model: harness.model, triage: harness.controller, toast: nil, notice: nil, offerVisible: false)
        #expect(after.noticeRetry == nil)
    }
}

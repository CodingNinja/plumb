import Foundation
import PlumbClient
import struct PlumbCore.FixedClock
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = TodayFixtures

/// b2-47: the briefing's model: a fixed order, the handful, stacks, "N new", the open entry, decisions that hide at
/// once, and the settled client (finding changes wait while checks run and arrive as one pass).
@MainActor
@Suite("Today briefing model")
struct TodayBriefingModelTests {
    private func item(_ id: String, kind: TodayItemKind = .finding, severity: Severity? = .medium, title: String? = nil) -> TodayItem {
        var made = F.item(id, kind: kind, severity: severity)
        made.title = title ?? "Claim \(id)"
        return made
    }

    private func start(
        _ items: [TodayItem], summary: TodaySummary? = nil, timeout: any Clock<Duration> = ManualClock()
    ) async -> (TodayModel, ScriptedTodayBackend) {
        let backend = ScriptedTodayBackend(summary: summary ?? F.summary(needs: Int64(items.count)), needsYou: items)
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        let model = TodayModel(repoID: "r_1", backend: backend, clock: FixedClock(F.day), defaults: defaults, timeoutClock: timeout)
        model.start()
        _ = await eventually { model.phase == .ready && backend.isSubscribed(.today) && backend.isSubscribed(.findingsSettled) }
        return (model, backend)
    }

    private func ids(_ model: TodayModel) -> [String] { model.liveEntries.map(\.id) }

    // MARK: Handful, stacks

    @Test("the handful is seven entries; the rest wait out of sight and are counted")
    func handful() async {
        let (model, _) = await start((0 ..< 10).map { item("i\($0)") })
        #expect(model.handful.count == 7)
        #expect(model.liveEntries.count == 10)
        #expect(model.waitingCount == 3)
        model.stop()
    }

    @Test("like items are one stack entry; a stack with one item left is that item")
    func stacks() async {
        let items = [item("a", title: "Same claim"), item("b", title: "Same claim"), item("c", title: "Same claim"), item("d", severity: .low, title: "Other")]
        let (model, _) = await start(items)
        #expect(model.liveEntries.count == 2)
        let stack = model.liveEntries[0]
        #expect(stack.isStack)
        #expect(stack.items.map(\.itemID) == ["a", "b", "c"])
        model.beginDecision(entryID: stack.id, itemIDs: ["a", "b"])
        let left = model.liveEntries.first { $0.id == stack.id }
        #expect(left?.items.map(\.itemID) == ["c"])
        #expect(left?.isStack == false, "one item left reads as a single item")
        model.stop()
    }

    // MARK: Decisions

    @Test("a decision hides its items at once; the next card takes the stage; a failed one gives them back")
    func decisions() async throws {
        let (model, _) = await start([item("a", severity: .critical), item("b", severity: .high), item("c", severity: .low)])
        #expect(ids(model) == ["a", "b", "c"])
        model.openEntry("a")
        model.beginDecision(entryID: "a", itemIDs: ["a"])
        #expect(ids(model) == ["b", "c"])
        #expect(model.needsYou.map(\.itemID).contains("a"), "the daemon has not taken it off the queue yet")
        #expect(model.openEntryID == "b", "the next card takes the stage")
        model.cancelDecision(["a"])
        #expect(ids(model) == ["a", "b", "c"], "back where it was in the fixed order")
        model.stop()
    }

    @Test("deciding the last card leaves nothing open")
    func lastDecision() async {
        let (model, _) = await start([item("a")])
        model.openEntry("a")
        model.beginDecision(entryID: "a", itemIDs: ["a"])
        #expect(model.openEntryID == nil)
        #expect(model.liveEntries.isEmpty)
        model.stop()
    }

    @Test("J and K step through the handful and stop at the ends; Esc closes the entry")
    func stepping() async {
        let (model, _) = await start([item("a", severity: .critical), item("b", severity: .high), item("c", severity: .low)])
        model.stepEntry(1)
        #expect(model.openEntryID == nil, "nothing open, nothing to step from")
        model.openEntry("a")
        model.stepEntry(1)
        #expect(model.openEntryID == "b")
        model.stepEntry(5)
        #expect(model.openEntryID == "c")
        model.stepEntry(-9)
        #expect(model.openEntryID == "a")
        model.closeEntry()
        #expect(model.openEntryID == nil)
        model.stop()
    }

    // MARK: "N new"

    @Test("an arrival never moves the cards; it is counted as new until the person asks for it")
    func newCount() async {
        let (model, backend) = await start([item("a", severity: .high), item("b", severity: .low)])
        model.openEntry("a")
        backend.event(.todayItemAddedV1(item("late", severity: .critical)))
        #expect(await eventually { model.newCount == 1 })
        #expect(ids(model) == ["a", "b"], "even a critical arrival waits")
        model.showNew()
        #expect(ids(model) == ["late", "a", "b"])
        #expect(model.newCount == 0)
        model.stop()
    }

    @Test("with nothing left of the order, the new queue is ranked at once")
    func rerankWhenEmpty() async {
        let (model, backend) = await start([item("a")])
        model.beginDecision(entryID: "a", itemIDs: ["a"])
        #expect(model.liveEntries.isEmpty)
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .judged)))
        backend.event(.todayItemAddedV1(item("z")))
        #expect(await eventually { ids(model) == ["z"] })
        model.stop()
    }

    // MARK: Settled client

    private func settling() -> TodaySummary {
        var summary = F.summary(needs: 1)
        summary.settling = true
        return summary
    }

    @Test("while checks run, finding changes wait; the person's own judgments and other kinds do not")
    func holdsFindings() async {
        let (model, backend) = await start([item("a"), item("s", kind: .sessionReceipt)], summary: settling())
        #expect(model.isSettling)
        backend.event(.todayItemAddedV1(item("held")))
        backend.event(.todayItemAddedV1(item("doc", kind: .newDocument)))
        #expect(await eventually { model.needsYou.map(\.itemID).contains("doc") })
        #expect(!model.needsYou.map(\.itemID).contains("held"), "a finding the indexer added waits for the checks")
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .judged)))
        #expect(await eventually { !model.needsYou.map(\.itemID).contains("a") }, "what the person did is not held")
        model.stop()
    }

    @Test("when the snapshot settles, the held changes apply together, one per item, in their final state")
    func flushOnSettled() async {
        let snapshot = FindingsSettling(repoID: "r_1", snapshot: "snap_1")
        let (model, backend) = await start([item("a"), item("b")], summary: settling())
        backend.push(.snapshot(.findingsSettled(FindingsSettledSnapshot(settling: [snapshot]))), to: .findingsSettled)
        #expect(await eventually { model.settledKnown })
        backend.event(.todayItemAddedV1(item("n1", title: "First")))
        backend.event(.todayItemUpdatedV1(item("a", title: "Reworded")))
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "b", reason: .held)))
        #expect(await eventually { model.heldEvents.count == 3 })
        #expect(model.needsYou.map(\.itemID) == ["a", "b"], "nothing applied yet")
        // The summary drops its flag and the topic says the snapshot settled.
        backend.event(.todaySummaryUpdatedV1(F.summary(needs: 2)))
        let done = FindingsSettled(repoID: "r_1", snapshot: "snap_1", added: 1, removed: 1, changed: 0)
        backend.push(ShellTopicUpdate.event(EventData.findingsSettledV1(done)), to: Topic.findingsSettled)
        #expect(await eventually { !model.isSettling })
        #expect(await eventually { model.needsYou.map(\.itemID).sorted() == ["a", "n1"] })
        #expect(model.needsYou.first { $0.itemID == "a" }?.title == "Reworded")
        #expect(model.needsYou.first { $0.itemID == "n1" }?.title == "First")
        model.stop()
    }

    @Test("a finding that arrived and was changed while checks ran still arrives, in its final state")
    func addedThenUpdated() async {
        let (model, backend) = await start([item("a")], summary: settling())
        backend.event(.todayItemAddedV1(item("n1", title: "First")))
        backend.event(.todayItemUpdatedV1(item("n1", title: "Reworded")))
        #expect(await eventually { model.heldEvents.count == 2 })
        backend.event(.todaySummaryUpdatedV1(F.summary(needs: 2)))
        let arrived = await eventually(3) { model.needsYou.contains { $0.itemID == "n1" } || model.staged.contains { $0.itemID == "n1" } }
        #expect(arrived)
        let final = (model.needsYou + model.staged).first { $0.itemID == "n1" }
        #expect(final?.title == "Reworded")
        model.stop()
    }

    @Test("a snapshot that says the checks are done releases the held changes at once, not after the limit")
    func settledByASnapshot() async {
        let (model, backend) = await start([item("a")], summary: settling())
        backend.event(.todayItemAddedV1(item("held")))
        #expect(await eventually { model.heldEvents.count == 1 })
        backend.push(.snapshot(.today(F.summary(needs: 2))))
        #expect(await eventually { !model.isSettling })
        let arrived = await eventually(3) { (model.needsYou + model.staged).contains { $0.itemID == "held" } }
        #expect(arrived, "released by the snapshot, with the 15 second timer never advanced")
        #expect(model.heldEvents.isEmpty)
        model.stop()
    }

    @Test("held changes are released after the safety limit when the settle never comes")
    func safetyRelease() async {
        let timeout = ManualClock()
        let (model, backend) = await start([item("a")], summary: settling(), timeout: timeout)
        backend.event(.todayItemAddedV1(item("held")))
        #expect(await eventually { model.heldEvents.count == 1 && timeout.sleepers == 1 }, "held, with one safety timer waiting")
        #expect(!model.needsYou.map(\.itemID).contains("held"))
        timeout.advance(by: TodayModel.holdLimit + .seconds(1))
        #expect(await eventually { model.needsYou.map(\.itemID).contains("held") || model.staged.map(\.itemID).contains("held") })
        model.stop()
    }

    @Test("the limit is fifteen seconds")
    func limit() {
        #expect(TodayModel.holdLimit == .seconds(15))
    }

    // MARK: What the screen draws

    private func data(_ model: TodayModel, checking: String? = nil) -> BriefingData {
        let harness = TriageController(model: model, backend: ScriptedTodayBackend(summary: F.summary()), clock: FixedClock(F.day))
        return BriefingData(
            model: model, triage: harness, isDeveloper: false, checkingRepoName: checking,
            locale: Locale(identifier: "en_US"), timeZone: TimeZone(identifier: "UTC") ?? .current
        )
    }

    private func text(_ resource: LocalizedStringResource?) -> String {
        guard var resource else { return "<nil>" }
        resource.locale = Locale(identifier: "en_US")
        return String(localized: resource)
    }

    @Test("the one-item view says where the card sits in the handful, and whether J and K can step")
    func focusPosition() async {
        let (model, _) = await start([item("a", severity: .critical), item("b", severity: .high), item("c", severity: .low)])
        model.openEntry("b")
        let focus = data(model).focus
        #expect(focus?.entryID == "b")
        #expect(text(focus?.position) == "2 of 3")
        #expect(focus?.canStepBack == true)
        #expect(focus?.canStepForward == true)
        model.openEntry("a")
        #expect(data(model).focus?.canStepBack == false)
        model.openEntry("c")
        #expect(data(model).focus?.canStepForward == false)
        model.stop()
    }

    @Test("a stack's one-item view says how many documents the answer applies to")
    func focusStack() async {
        let (model, _) = await start([item("a", title: "Same"), item("b", title: "Same"), item("c", title: "Same")])
        let stackID = model.liveEntries[0].id
        model.openEntry(stackID)
        let focus = data(model).focus
        #expect(focus?.item.appliesLine != nil)
        #expect(focus?.item.stackLine != nil)
        model.stop()
    }

    @Test("the ending shows when nothing is left, with what Plumb resolved itself, and never while checks run or did not finish")
    func ending() async {
        var summary = F.summary(needs: 0, resolved: ResolvedCount(total: 21, automatic: 17))
        let (model, _) = await start([], summary: summary)
        let done = data(model)
        #expect(text(done.ending?.title) == "That's everything for today.")
        #expect(text(done.ending?.resolvedLine) == "Plumb resolved 17 things on its own this week.")
        #expect(done.cards.isEmpty)
        #expect(data(model, checking: "your repositories").ending == nil, "no ending while checks run")
        model.stop()

        summary.checksIncomplete = [ChecksIncomplete(repoID: "r_1", repoName: "telltale", snapshot: "snap_9", engines: ["links"], reason: "timeout")]
        let (incomplete, _) = await start([], summary: summary)
        #expect(data(incomplete).ending == nil, "checks that did not finish never read as done")
        incomplete.stop()

        let quiet = F.summary(needs: 0, resolved: ResolvedCount(total: 0, automatic: 0))
        let (none, _) = await start([], summary: quiet)
        #expect(data(none).ending?.resolvedLine == nil, "nothing resolved, nothing claimed")
        none.stop()
    }

    @Test("while checks run the sentence says so and shows no count or new line")
    func checkingSentence() async {
        let (model, _) = await start([item("a")], summary: settling())
        let shown = data(model)
        #expect(shown.isChecking)
        #expect(text(shown.opening).hasPrefix("Checking"))
        #expect(shown.checkingNote != nil)
        #expect(shown.newLine == nil)
        #expect(shown.waitingLine == nil)
        model.stop()
    }

    @Test("the greeting follows the hour: morning, afternoon, evening")
    func greeting() {
        let utc = TimeZone(identifier: "UTC") ?? .gmt
        func opening(hour: Int) -> String {
            let at = Date(timeIntervalSince1970: TimeInterval(1_761_177_600 + hour * 3600))  // 2025-10-23 00:00 UTC
            return text(BriefingData.opening(count: 0, place: "your repositories", now: at, locale: Locale(identifier: "en_US"), timeZone: utc))
        }
        #expect(opening(hour: 9).hasPrefix("Good morning."))
        #expect(opening(hour: 4).hasPrefix("Good evening."), "before five it is still the night's greeting")
        #expect(opening(hour: 5).hasPrefix("Good morning."))
        #expect(opening(hour: 12).hasPrefix("Good afternoon."))
        #expect(opening(hour: 17).hasPrefix("Good afternoon."))
        #expect(opening(hour: 18).hasPrefix("Good evening."))
        #expect(opening(hour: 23).hasPrefix("Good evening."))
    }
}

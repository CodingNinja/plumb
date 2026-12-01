import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

private typealias F = TodayFixtures

/// The order of Today's handful (design/ideas.today-redesign.md, decisions/pp-11-reach.md): severity, then how serious
/// the kind is, then reach (how much depends on the item's document), then how many items one decision settles (a
/// stack counts its largest reach), then recency. Pure functions, no model.
@Suite("BriefingRanker")
struct BriefingRankerTests {
    private func item(
        _ id: String, kind: TodayItemKind = .finding, severity: Severity? = .medium, reach: Int64? = nil,
        title: String? = nil, repo: String = "r_1", age: TimeInterval = 0
    ) -> TodayItem {
        var made = F.item(id, kind: kind, repo: repo, severity: severity)
        made.reach = reach
        made.createdAt = F.day.addingTimeInterval(-age)
        if let title { made.title = title }
        return made
    }

    private func order(_ queue: [TodayItem]) -> [String] {
        BriefingRanker.rank(queue).map(\.id)
    }

    // MARK: The five keys, one at a time

    @Test("severity comes first: a high finding beats a low conflict, whatever its kind, reach or age")
    func severityFirst() {
        let queue = [
            item("low-conflict", kind: .conflict, severity: .low, reach: 100),
            item("high-finding", kind: .finding, severity: .high, reach: 1, age: 9999),
        ]
        #expect(order(queue) == ["high-finding", "low-conflict"])
    }

    @Test("every severity ranks critical, high, medium, low, info, then none")
    func severityLadder() {
        let queue = [
            item("none", severity: nil), item("info", severity: .info), item("low", severity: .low),
            item("medium", severity: .medium), item("high", severity: .high), item("critical", severity: .critical),
        ]
        #expect(order(queue.reversed()) == ["critical", "high", "medium", "low", "info", "none"])
    }

    @Test("at equal severity the kind decides: conflicts, then findings, proposals, new documents, session receipts")
    func kindSecond() {
        let queue = [
            item("receipt", kind: .sessionReceipt), item("newdoc", kind: .newDocument), item("proposal", kind: .proposal),
            item("finding", kind: .finding), item("conflict", kind: .conflict), item("instr", kind: .instructionConflict),
        ]
        let ranked = order(queue)
        #expect(Set(ranked.prefix(2)) == ["conflict", "instr"])
        #expect(Array(ranked.suffix(4)) == ["finding", "proposal", "newdoc", "receipt"])
    }

    @Test("kind beats reach: a conflict of reach 1 stays above a finding of reach 100")
    func kindBeatsReach() {
        let queue = [item("finding", kind: .finding, reach: 100), item("conflict", kind: .conflict, reach: 1)]
        #expect(order(queue) == ["conflict", "finding"])
    }

    @Test("at equal severity and kind the document more things depend on comes first")
    func reachThird() {
        let queue = [item("a", reach: 5), item("b", reach: 80), item("c", reach: 40)]
        #expect(order(queue) == ["b", "c", "a"])
    }

    @Test("an item with no reach counts 0: it sits below every item whose reach is known")
    func missingReach() {
        let queue = [item("none", reach: nil), item("known", reach: 1)]
        #expect(order(queue) == ["known", "none"])
    }

    @Test("reach beats stack size: one item of reach 80 stays above a stack of three of reach 10")
    func reachBeatsStack() {
        let stack = (1 ... 3).map { item("s\($0)", reach: 10, title: "Same claim") }
        let queue = stack + [item("single", reach: 80)]
        #expect(order(queue).first == "single")
    }

    @Test("stack size beats recency: a stack of two older items outranks one newer item of equal reach")
    func stackBeatsRecency() {
        let queue = [
            item("new", title: "Fresh claim", age: 0),
            item("o1", title: "Shared claim", age: 5000), item("o2", title: "Shared claim", age: 6000),
        ]
        let ranked = BriefingRanker.rank(queue)
        #expect(ranked.count == 2)
        #expect(ranked[0].itemIDs == ["o1", "o2"])
        #expect(ranked[1].id == "new")
    }

    @Test("recency breaks the last tie: the newer item first, then queue order")
    func recencyLast() {
        let queue = [item("old", age: 3000), item("new", age: 10), item("mid", age: 500)]
        #expect(order(queue) == ["new", "mid", "old"])
        let same = [item("x"), item("y"), item("z")]
        #expect(order(same) == ["x", "y", "z"], "queue order when nothing else differs")
    }

    // MARK: Stacks

    @Test("a stack is as severe as its most severe member and uses its largest reach")
    func stackMax() {
        let stack = [
            item("s1", severity: .low, reach: 10, title: "Claim"), item("s2", severity: .high, reach: 90, title: "Claim"),
            item("s3", severity: .medium, reach: 20, title: "Claim"),
        ]
        // The stack is high severity (its worst member), so it beats a medium item of any reach.
        #expect(order(stack + [item("m", severity: .medium, reach: 100)]).first == "stack:finding|r_1|claim")
        // Among high-severity findings its reach is 90, the largest of its members, not the first (10) or the last (20).
        #expect(order(stack + [item("h95", severity: .high, reach: 95)]) == ["h95", "stack:finding|r_1|claim"])
        #expect(order(stack + [item("h60", severity: .high, reach: 60)]) == ["stack:finding|r_1|claim", "h60"])
    }

    @Test("two like items stack, one does not; the stack names every member in queue order")
    func stacking() {
        let two = BriefingRanker.rank([item("a", title: "Same"), item("b", title: "Same")])
        #expect(two.count == 1)
        #expect(two[0].stackKey != nil)
        #expect(two[0].itemIDs == ["a", "b"])
        let one = BriefingRanker.rank([item("a", title: "Same"), item("b", title: "Other")])
        #expect(one.count == 2)
        #expect(one.allSatisfy { $0.stackKey == nil && $0.itemIDs.count == 1 })
    }

    @Test("a claim stacks case-insensitively and only within one repository and kind")
    func stackKeys() {
        let queue = [
            item("a", title: "Refs deleted code"), item("b", title: " refs DELETED code "),
            item("c", title: "Refs deleted code", repo: "r_2"), item("d", kind: .proposal, title: "Refs deleted code"),
        ]
        let ranked = BriefingRanker.rank(queue)
        #expect(ranked.count == 3)
        #expect(ranked.first { $0.stackKey != nil }?.itemIDs == ["a", "b"])
    }

    @Test("new documents stack by repository whatever their titles; session receipts never stack")
    func newDocsAndReceipts() {
        let queue = [
            item("n1", kind: .newDocument, title: "A.md"), item("n2", kind: .newDocument, title: "B.md"),
            item("n3", kind: .newDocument, title: "C.md", repo: "r_2"),
            item("r1", kind: .sessionReceipt, title: "Session"), item("r2", kind: .sessionReceipt, title: "Session"),
        ]
        let ranked = BriefingRanker.rank(queue)
        #expect(ranked.count == 4)
        #expect(ranked.first { $0.stackKey != nil }?.itemIDs == ["n1", "n2"])
        #expect(ranked.filter { $0.kind == .sessionReceipt }.count == 2)
    }

    // MARK: Without reach

    @Test("when the daemon sends no reach at all, the order is severity, kind, stack size, recency")
    func noReachAnywhere() {
        let queue = [
            item("old", age: 900), item("new", age: 1),
            item("c", kind: .conflict, severity: .medium),
            item("s1", title: "Pair", age: 5000), item("s2", title: "Pair", age: 5000),
            item("hi", severity: .high, age: 99999),
        ]
        #expect(order(queue) == ["hi", "c", "stack:finding|r_1|pair", "new", "old"])
    }

    @Test("an empty queue ranks to nothing, and the handful holds seven")
    func emptyAndLimit() {
        #expect(BriefingRanker.rank([]).isEmpty)
        #expect(BriefingRanker.handfulLimit == 7)
        #expect(BriefingRanker.minimumStack == 2)
    }

    // MARK: Settled diff

    @Test("SettledDiff keeps one event per item, the last, in the order the items first appeared")
    func coalesce() {
        let a = item("a"), b = item("b")
        var a2 = a
        a2.title = "A changed"
        let events: [EventData] = [
            .todayItemAddedV1(a), .todayItemAddedV1(b), .todayItemUpdatedV1(a2),
            .todayItemRemovedV1(TodayItemRemoved(itemID: "b", reason: .resolvedAuto)),
        ]
        let merged = SettledDiff.coalesce(events)
        #expect(merged.compactMap(SettledDiff.itemID(of:)) == ["a", "b"])
        guard case let .todayItemAddedV1(last) = merged[0] else { Issue.record("a was added then changed: it arrives as an add, in its final state"); return }
        #expect(last.title == "A changed")
        guard case let .todayItemRemovedV1(removal) = merged[1] else { Issue.record("b should arrive as removed"); return }
        #expect(removal.reason == .resolvedAuto)
    }

    @Test("an item the screen already knew stays an update when it changes again")
    func coalesceKeepsUpdates() {
        let a = item("a")
        var a2 = a, a3 = a
        a2.title = "Second"
        a3.title = "Third"
        let merged = SettledDiff.coalesce([.todayItemUpdatedV1(a2), .todayItemUpdatedV1(a3)])
        #expect(merged.count == 1)
        guard case let .todayItemUpdatedV1(last) = merged[0] else { Issue.record("expected an update"); return }
        #expect(last.title == "Third")
    }

    @Test("an item that resolved and came back is one update; events that are not about an item pass through")
    func coalesceKeepsOthers() {
        let a = item("a")
        let events: [EventData] = [
            .todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .resolvedAuto)), .todaySummaryUpdatedV1(F.summary(needs: 1)),
            .todayItemAddedV1(a),
        ]
        let merged = SettledDiff.coalesce(events)
        #expect(merged.count == 2)
        #expect(SettledDiff.itemID(of: merged[1]) == "a")
        #expect(SettledDiff.itemID(of: merged[0]) == nil)
    }
}

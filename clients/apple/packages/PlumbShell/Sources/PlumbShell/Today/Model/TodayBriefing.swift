import Foundation
import PlumbClient

/// One entry of the briefing: a single item, or a stack of like items (same kind, same cause) that one decision settles.
struct BriefingEntry: Identifiable, Hashable, Sendable {
    /// The item id of a single item, `stack:<key>` for a stack.
    var id: String
    var kind: TodayItemKind
    /// Queue order. A stack names every item it was built from; the live list drops the ones that left.
    var itemIDs: [String]
    /// Non-nil for a stack: the key its members share.
    var stackKey: String?
}

/// Ranking by consequence and stacking of like items (design/ideas.today-redesign.md).
///
/// Consequence is: severity, then how serious the kind is, then the item's `reach` from the daemon (how much depends on its
/// document: links to it, root and agent-instruction links; decisions/pp-11-reach.md), then how many items one
/// decision settles (a stack's reach is its largest), then recency. Without `reach` anywhere the order is the same as
/// before it existed.
enum BriefingRanker {
    /// Items past this many entries wait out of sight (counted honestly) and move up as the handful is cleared.
    static let handfulLimit = 7
    /// A stack needs at least this many items.
    static let minimumStack = 2

    static func severityWeight(_ severity: Severity?) -> Int {
        switch severity {
        case .some(.critical): 5
        case .some(.high): 4
        case .some(.medium): 3
        case .some(.low): 2
        case .some(.info): 1
        default: 0
        }
    }

    /// How much depends on the item's document, from the daemon (1 to 100). An item without one (older index, or a kind
    /// with no document) counts 0, so when the daemon sends none at all every item ties and the order is exactly
    /// severity, kind, stack size, recency, as before reach existed.
    static func reachWeight(_ item: TodayItem) -> Int {
        Int(clamping: item.reach ?? 0)
    }

    static func kindWeight(_ kind: TodayItemKind) -> Int {
        switch kind {
        case .conflict, .instructionConflict: 4
        case .finding, .refutationRederived: 3
        case .proposal, .significantChange: 2
        case .flaggedFromPhone, .confirmFromPhone: 2
        case .newDocument: 1
        case .sessionReceipt: -1
        default: 0
        }
    }

    /// The key like items share: the kind and, where the claim is what makes them alike, the claim itself. New
    /// documents stack by kind alone ("196 new documents"); receipts and phone requests never stack.
    static func stackKey(of item: TodayItem) -> String? {
        switch item.kind {
        case .newDocument:
            return "new_document|\(item.repoID)"
        case .finding, .conflict, .instructionConflict, .proposal, .significantChange:
            let claim = item.title.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            return claim.isEmpty ? nil : "\(item.kind.rawValue)|\(item.repoID)|\(claim)"
        default:
            return nil
        }
    }

    fileprivate struct Scored {
        var entry: BriefingEntry
        var score: [Int]
        var newest: Date
        var index: Int
    }

    /// Every entry of the queue, most consequential first. Pure and `Sendable`, so it can run off the main thread.
    static func rank(_ queue: [TodayItem]) -> [BriefingEntry] {
        struct Group {
            var items: [TodayItem]
            var firstIndex: Int
        }
        var groups: [String: Group] = [:]
        var singles: [(item: TodayItem, index: Int)] = []
        for (index, item) in queue.enumerated() {
            if let key = stackKey(of: item) {
                groups[key, default: Group(items: [], firstIndex: index)].items.append(item)
            } else {
                singles.append((item, index))
            }
        }
        var scored: [Scored] = []
        for (key, group) in groups {
            let first = group.items[0]
            if group.items.count < minimumStack {
                scored.append(score(item: first, index: group.firstIndex))
                continue
            }
            let severity = group.items.map { severityWeight($0.severity) }.max() ?? 0
            scored.append(Scored(
                entry: BriefingEntry(id: "stack:\(key)", kind: first.kind, itemIDs: group.items.map(\.itemID), stackKey: key),
                score: [severity, kindWeight(first.kind), group.items.map(reachWeight).max() ?? 0, group.items.count],
                newest: group.items.map(\.createdAt).max() ?? first.createdAt,
                index: group.firstIndex
            ))
        }
        for single in singles {
            scored.append(score(item: single.item, index: single.index))
        }
        scored.sort { lhs, rhs in
            if lhs.score != rhs.score { return lhs.score.lexicographicallyPrecedes(rhs.score) == false }
            if lhs.newest != rhs.newest { return lhs.newest > rhs.newest }
            return lhs.index < rhs.index
        }
        return scored.map(\.entry)
    }

    private static func score(item: TodayItem, index: Int) -> Scored {
        Scored(
            entry: BriefingEntry(id: item.itemID, kind: item.kind, itemIDs: [item.itemID], stackKey: nil),
            score: [severityWeight(item.severity), kindWeight(item.kind), reachWeight(item), 1],
            newest: item.createdAt,
            index: index
        )
    }
}

/// The three plain decisions of the focused view: now the shared item view's choices (Components/ItemViewData).
typealias BriefingDecision = ItemChoice

/// The held-back finding events of one settle, merged into one diff (off the main thread).
enum SettledDiff {
    static func itemID(of data: EventData) -> String? {
        switch data {
        case let .todayItemAddedV1(item): item.itemID
        case let .todayItemUpdatedV1(item): item.itemID
        case let .todayItemRemovedV1(removal): removal.itemID
        default: nil
        }
    }

    /// One event per item, the last one: an item that was added, changed and changed again arrives once, in its
    /// final state, and one that resolved and came back is an update. An item whose first event was an add and whose
    /// last is an update arrives as an add of the final item, since the screen never saw it (tq-04-2).
    static func coalesce(_ events: [EventData]) -> [EventData] {
        var lastIndex: [String: Int] = [:]
        var firstWasAdd: Set<String> = []
        for (index, event) in events.enumerated() {
            guard let id = itemID(of: event) else { continue }
            if lastIndex[id] == nil, case .todayItemAddedV1 = event { firstWasAdd.insert(id) }
            lastIndex[id] = index
        }
        return events.enumerated().compactMap { index, event in
            guard let id = itemID(of: event) else { return event }
            guard lastIndex[id] == index else { return nil }
            if firstWasAdd.contains(id), case let .todayItemUpdatedV1(item) = event { return .todayItemAddedV1(item) }
            return event
        }
    }
}

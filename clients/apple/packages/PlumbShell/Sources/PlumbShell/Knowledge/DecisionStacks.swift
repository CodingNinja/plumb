import Foundation
import PlumbClient

/// One card of the Decisions overview and the replaced decisions stacked behind it. A decision that was replaced sits under
/// the decision that replaced it (following the chain to the newest one shown), so the overview shows what applies now
/// with its history behind it, as Mail keeps a conversation's earlier messages under its latest.
struct DecisionStack: Identifiable, Hashable, Sendable {
    let top: ListEntry<DecisionRow>
    /// The replaced decisions behind `top`: the one it replaced directly first, then the one that one replaced, and so on.
    let under: [ListEntry<DecisionRow>]

    var id: Int { top.id }
}

/// A heading of the overview and its stacks.
struct DecisionStackGroup: Identifiable, Hashable, Sendable {
    let id: String
    let title: String
    let stacks: [DecisionStack]
    /// The cards the group shows (each stack is one card).
    var count: Int { stacks.count }
    /// The replaced decisions stacked behind those cards, which the heading says beside its count so no decision goes
    /// uncounted ("Accepted 2 · 3 replaced decisions stacked").
    var stackedCount: Int { stacks.reduce(0) { $0 + $1.under.count } }
}

/// Puts replaced decisions behind the decisions that replaced them. Pure, so the overview does no work to draw (and tests
/// can check it).
enum DecisionStacks {
    /// The groups as stacks. Unstacked, every decision is its own card. Stacked, a replaced decision goes behind the newest
    /// decision shown in its chain of replacements, in that decision's group; a replaced decision whose replacement is not
    /// shown (a lens or the search hides it, or it is not in this repository) stays a card of its own, so nothing vanishes.
    /// A group left with no cards is dropped.
    static func make(_ groups: [KnowledgeGroup<DecisionRow>], stacked: Bool) -> [DecisionStackGroup] {
        guard stacked else {
            return groups.map { group in
                DecisionStackGroup(id: group.id, title: group.title, stacks: group.entries.map { DecisionStack(top: $0, under: []) })
            }
        }
        let placement = tops(groups)
        // What sits under each top, nearest replacement first, then in the order the list shows them.
        var under: [String: [(depth: Int, order: Int, entry: ListEntry<DecisionRow>)]] = [:]
        var order = 0
        for entry in groups.lazy.flatMap(\.entries) {
            if let place = placement[entry.id] { under[place.top, default: []].append((place.depth, order, entry)) }
            order += 1
        }
        var claimed = Set<String>()
        return groups.compactMap { group in
            let stacks = group.entries.compactMap { entry -> DecisionStack? in
                guard placement[entry.id] == nil else { return nil }
                // A decision two documents state has two cards: its stack sits behind the first.
                let behind = claimed.insert(entry.row.key).inserted ? (under[entry.row.key] ?? []) : []
                return DecisionStack(top: entry, under: behind.sorted { ($0.depth, $0.order) < ($1.depth, $1.order) }.map(\.entry))
            }
            return stacks.isEmpty ? nil : DecisionStackGroup(id: group.id, title: group.title, stacks: stacks)
        }
    }

    /// Whether stacking would put any card behind another (the Stack button has nothing to do otherwise).
    static func canStack(_ groups: [KnowledgeGroup<DecisionRow>]) -> Bool {
        !tops(groups).isEmpty
    }

    /// For each replaced entry whose replacement is shown: the key of the newest decision shown in its chain, and how many
    /// steps away it is. Entries not in the result are cards of their own.
    private static func tops(_ groups: [KnowledgeGroup<DecisionRow>]) -> [Int: (top: String, depth: Int)] {
        var byKey: [String: DecisionRow] = [:]
        for entry in groups.lazy.flatMap(\.entries) where byKey[entry.row.key] == nil { byKey[entry.row.key] = entry.row }
        var result: [Int: (top: String, depth: Int)] = [:]
        for entry in groups.lazy.flatMap(\.entries) {
            var key = entry.row.key
            var seen: Set<String> = [key]
            var depth = 0
            var looped = false
            // Walk to the newest replacement that is shown. A loop in the records (A replaced B replaced A) has no newest
            // one, so a decision in a loop stays a card of its own rather than vanishing behind another hidden card.
            while let next = byKey[key]?.supersededBy, !next.isEmpty, byKey[next] != nil {
                guard seen.insert(next).inserted else { looped = true; break }
                key = next
                depth += 1
            }
            if depth > 0, !looped { result[entry.id] = (key, depth) }
        }
        return result
    }
}

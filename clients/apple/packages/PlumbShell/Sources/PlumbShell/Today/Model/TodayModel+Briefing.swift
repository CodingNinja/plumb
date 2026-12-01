import Foundation
import PlumbClient

/// An entry of the briefing with the items that are still on the queue.
struct LiveBriefingEntry: Identifiable, Equatable {
    var entry: BriefingEntry
    var items: [TodayItem]

    var id: String { entry.id }
    /// A stack with one item left is that item.
    var isStack: Bool { entry.stackKey != nil && items.count >= BriefingRanker.minimumStack }
}

/// The briefing: the ranked handful, stacks, the open entry and the "N new" count. The order is fixed when it is ranked
/// and changes again only when the person says so (load, "N new") or when nothing of it is left: background work never
/// moves a card under the cursor (design/plans/settled-updates.md principle 4).
extension TodayModel {
    /// Every entry that still has items, in the fixed order. Judged items vanish at once; auto-resolved ones stay
    /// (struck through) until they fade.
    var liveEntries: [LiveBriefingEntry] {
        briefingOrder.compactMap { entry in
            let items = entry.itemIDs.compactMap { id in decided.contains(id) ? nil : needsYouItem(id) }
            return items.isEmpty ? nil : LiveBriefingEntry(entry: entry, items: items)
        }
    }

    /// The handful (3 to 7 when that many exist).
    var handful: [LiveBriefingEntry] {
        Array(liveEntries.prefix(BriefingRanker.handfulLimit))
    }

    /// Items on the queue beyond the handful: counted, out of sight.
    var waitingCount: Int {
        liveEntries.dropFirst(BriefingRanker.handfulLimit).reduce(0) { $0 + $1.items.count }
    }

    /// Items that arrived since the order was set: the quiet "N new" row.
    var newCount: Int {
        needsYou.reduce(0) { $0 + (briefingKnown.contains($1.itemID) || decided.contains($1.itemID) ? 0 : 1) }
    }

    func rankBriefing() {
        briefingOrder = BriefingRanker.rank(needsYou)
        briefingKnown = Set(needsYou.map(\.itemID))
        briefingTouched = false
    }

    /// Called when the queue changed: with nothing left of the order to show, the new queue is ranked at once.
    func queueChanged() {
        guard !needsYou.isEmpty, liveEntries.isEmpty else { return }
        rankBriefing()
    }

    /// "N new": the person asked for the new items to join, so the order is ranked again.
    public func showNew() {
        rankBriefing()
    }

    // MARK: Open entry

    public func openEntry(_ id: String) {
        briefingTouched = true
        openEntryID = id
    }

    public func closeEntry() {
        openEntryID = nil
    }

    /// J and K in the focused view: the next or previous entry of the handful.
    public func stepEntry(_ delta: Int) {
        let ids = handful.map(\.id)
        guard let current = openEntryID.flatMap({ ids.firstIndex(of: $0) }) else { return }
        let next = min(max(current + delta, 0), ids.count - 1)
        openEntryID = ids[next]
    }

    /// The person decided on these items: they leave the briefing now and the next card takes the stage.
    func beginDecision(entryID: String, itemIDs: [String]) {
        briefingTouched = true
        let before = handful.map(\.id)
        decided.formUnion(itemIDs)
        guard openEntryID == entryID, !liveEntries.contains(where: { $0.id == entryID }) else { return }
        let index = before.firstIndex(of: entryID) ?? 0
        let remaining = handful.map(\.id)
        openEntryID = remaining.isEmpty ? nil : remaining[min(index, remaining.count - 1)]
    }

    /// A decision that could not be carried out gives its items back.
    func cancelDecision(_ itemIDs: [String]) {
        decided.subtract(itemIDs)
    }
}

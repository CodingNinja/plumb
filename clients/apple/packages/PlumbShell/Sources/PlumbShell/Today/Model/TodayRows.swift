import Foundation
import PlumbClient

/// One line of NEEDS YOU in display order.
public struct TodayRow: Identifiable, Hashable, Sendable {
    public enum Role: Hashable, Sendable {
        /// A session receipt: the Morning Review group header, with the number of items under it.
        case groupHeader(childCount: Int)
        /// An item that belongs to the receipt `headerID`.
        case groupChild(headerID: String)
        /// An item in no group; keeps its queue position.
        case ungrouped
    }

    public var item: TodayItem
    public var role: Role

    public var id: String { item.itemID }
}

extension TodayRow {
    /// Morning Review grouping (APP_DESIGN 4.5.3 wireframe): a `session_receipt` item is a group header and the
    /// items its `receipt.entries[].item_id` name follow it in queue order; every other item keeps its queue
    /// position. An item named by two receipts belongs to the first; ids that are not in the queue are skipped.
    static func build(from queue: [TodayItem]) -> [TodayRow] {
        let byID = Dictionary(queue.map { ($0.itemID, $0) }, uniquingKeysWith: { first, _ in first })
        var owner: [String: String] = [:]
        var children: [String: [TodayItem]] = [:]
        for receipt in queue where receipt.kind == .sessionReceipt {
            for case let childID? in receipt.receipt?.entries.map(\.itemID) ?? [] {
                guard let child = byID[childID], child.kind != .sessionReceipt, owner[childID] == nil else { continue }
                owner[childID] = receipt.itemID
            }
        }
        for item in queue {
            if let header = owner[item.itemID] {
                children[header, default: []].append(item)
            }
        }
        var rows: [TodayRow] = []
        for item in queue where owner[item.itemID] == nil {
            let group = children[item.itemID] ?? []
            if group.isEmpty {
                rows.append(TodayRow(item: item, role: .ungrouped))
                continue
            }
            rows.append(TodayRow(item: item, role: .groupHeader(childCount: group.count)))
            rows += group.map { TodayRow(item: $0, role: .groupChild(headerID: item.itemID)) }
        }
        return rows
    }
}

extension TodayChip {
    /// Whether an item of `kind` is counted by this chip (the daemon's counting, so a filtered queue and its chip
    /// count agree).
    func includes(_ kind: TodayItemKind) -> Bool {
        switch self {
        case .sessions: kind == .sessionReceipt
        case .findings: kind == .finding
        case .newDocs: kind == .newDocument
        case .proposals: kind == .proposal
        case .conflicts: kind == .conflict || kind == .instructionConflict
        default: false
        }
    }
}

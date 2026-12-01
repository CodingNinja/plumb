import Foundation
import PlumbClient

/// One heading of a grouped list and the rows under it.
struct KnowledgeGroup<Row: Hashable & Sendable>: Identifiable, Sendable {
    let id: String
    let title: String
    var entries: [ListEntry<Row>]
}

/// Helpers the designed lists share to group their loaded rows (the Decisions and Ideas view states use them). Pure.
enum KnowledgeGrouping {
    /// The order decision statuses are listed in (APP_DESIGN 4.5.6); a status this build does not know goes last.
    static let decisionStatusOrder = ["proposed", "accepted", "rejected", "deferred", "superseded", "reverted", "unknown"]
    /// The order idea statuses are listed in: what is worth a second look first (APP_DESIGN 4.5.7, "revisit first").
    static let ideaStatusOrder = ["deferred", "proposed", "exploring", "open_question", "abandoned", "rejected", "implemented"]

    /// The heading of decisions that belong to no system.
    static var noSystemTitle: String { KnowledgeText.wp("word.group.noSystem", "Not in a system", plain: "word.plain.group.noSystem", "Not in a project area") }

    /// The statuses present among `entries`, in `order` (unknown ones last, in the order first seen).
    static func presentStatuses<Row>(_ entries: [ListEntry<Row>], order: [String], status: KeyPath<ListEntry<Row>, String>) -> [String] {
        let present = Set(entries.map { $0[keyPath: status] })
        let known = order.filter(present.contains)
        let unknown = entries.map { $0[keyPath: status] }.filter { !order.contains($0) }
        return known + NSOrderedSet(array: unknown).array.compactMap { $0 as? String }
    }

    /// The systems the ideas belong to, as (key, title) by title.
    static func ideaSystems(_ entries: [ListEntry<IdeaRow>]) -> [(key: String, title: String)] {
        var titles: [String: String] = [:]
        for entry in entries {
            if let key = entry.row.subsystem, !key.isEmpty { titles[key] = entry.row.subsystemTitle ?? key }
        }
        return titles.map { (key: $0.key, title: $0.value) }.sorted { $0.title.localizedStandardCompare($1.title) == .orderedAscending }
    }

    static func byStatus<Row>(
        _ entries: [ListEntry<Row>], order: [String], status: KeyPath<ListEntry<Row>, String>, title: (String) -> String
    ) -> [KnowledgeGroup<Row>] {
        let present = presentStatuses(entries, order: order, status: status)
        return present.map { raw in
            KnowledgeGroup(id: raw, title: title(raw), entries: entries.filter { $0[keyPath: status] == raw })
        }
    }
}

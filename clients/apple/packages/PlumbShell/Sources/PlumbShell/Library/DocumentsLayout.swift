import Foundation
import PlumbClient

/// What the Cards, List and Folders views show for one set of documents and one set of options. Built off the main
/// thread by `DocumentsLayoutBuilder` (sorting, grouping and the folder tree never run in a view body).
public struct DocumentsLayout: Sendable {
    /// The options this was built for.
    public let options: DocumentsViewOptions
    /// Cards and List: the sections in order. One section without a header when not grouped.
    public let groups: [DocumentGroup]
    /// Folders: the outline.
    public let tree: [DocumentNode]
    /// Documents in the repository.
    public let documentCount: Int
    /// Documents in each category (what the bar's tooltips and VoiceOver say).
    public let lensCounts: [DocumentLens: Int]
    /// Documents in the selected category, before "needs a look only".
    public let lensCount: Int
    /// Of those, how many need attention.
    public let attentionCount: Int
    /// The search this was built for (empty for none).
    public internal(set) var search = ""
    /// What the views show now.
    public let visibleCount: Int

    public var showsHeaders: Bool { options.groupBy != .none && options.mode != .folders }

    public static let empty = DocumentsLayout(options: DocumentsViewOptions(), groups: [], tree: [], documentCount: 0, lensCounts: [:], lensCount: 0, attentionCount: 0, visibleCount: 0)
}

enum DocumentsLayoutBuilder {
    /// What a document is searched by: its title, path, first paragraph and last author.
    static func fields(_ row: DocumentRow) -> [String?] {
        [row.title, row.path, row.summary, row.lastAuthor?.name]
    }

    static func build(rows all: [DocumentRow], options: DocumentsViewOptions, now: Date, calendar: Calendar = .current, search: SearchQuery = .none) -> DocumentsLayout {
        let rows = search.filter(all, fields: fields)
        var counts: [DocumentLens: Int] = [:]
        for lens in DocumentLens.allCases { counts[lens] = lens == .all ? rows.count : rows.reduce(0) { $0 + (lens.contains($1.intent) ? 1 : 0) } }
        let inLens = options.lens == .all ? rows : rows.filter { options.lens.contains($0.intent) }
        let attention = inLens.reduce(0) { $0 + ($1.needsAttention ? 1 : 0) }
        let shown = options.attentionOnly ? inLens.filter { $0.needsAttention } : inLens
        let sorted = sorted(shown, by: options.sortKey, ascending: options.ascending)
        let tree = options.mode == .folders ? tree(of: sorted) : []
        let groups = options.mode == .folders ? [] : groups(of: sorted, by: options.groupBy, now: now, calendar: calendar)
        var layout = DocumentsLayout(
            options: options, groups: groups, tree: tree, documentCount: all.count,
            lensCounts: counts, lensCount: inLens.count, attentionCount: attention, visibleCount: shown.count
        )
        layout.search = search.text
        return layout
    }

    // MARK: Sorting

    static func sorted(_ rows: [DocumentRow], by key: DocumentSortKey, ascending: Bool) -> [DocumentRow] {
        rows.sorted { a, b in
            let primary = compare(a, b, key)
            if primary != .orderedSame { return ascending ? primary == .orderedAscending : primary == .orderedDescending }
            let title = a.title.localizedStandardCompare(b.title)
            if title != .orderedSame { return title == .orderedAscending }
            return a.path.localizedStandardCompare(b.path) == .orderedAscending
        }
    }

    private static func compare(_ a: DocumentRow, _ b: DocumentRow, _ key: DocumentSortKey) -> ComparisonResult {
        switch key {
        case .title: a.title.localizedStandardCompare(b.title)
        case .lastChanged: order(a.changedSortKey, b.changedSortKey)
        case .kind: order(a.intentRank, b.intentRank)
        case .trust: order(a.trustRank, b.trustRank)
        case .freshness: order(a.freshnessRank, b.freshnessRank)
        case .size: order(a.sizeBytes, b.sizeBytes)
        }
    }

    private static func order<T: Comparable>(_ a: T, _ b: T) -> ComparisonResult {
        a < b ? .orderedAscending : (a > b ? .orderedDescending : .orderedSame)
    }

    // MARK: Groups

    /// Splits rows (already sorted) into sections; each section keeps the order.
    static func groups(of rows: [DocumentRow], by grouping: DocumentGrouping, now: Date, calendar: Calendar) -> [DocumentGroup] {
        func word(_ resource: LocalizedStringResource) -> String { String(localized: resource) }
        switch grouping {
        case .none:
            return [DocumentGroup(id: "all", title: "", rows: rows)]
        case .kind:
            func intent(_ key: String) -> Intent? { key == DocumentIntents.unclassifiedKey ? nil : Intent(rawValue: key) }
            return buckets(rows, key: { DocumentIntents.key($0.intent) }, ranked: DocumentIntents.order.map(\.rawValue) + [DocumentIntents.unclassifiedKey],
                           subtitle: { DocumentIntents.about(intent($0)) }) { DocumentIntents.title(intent($0)) }
        case .folder:
            var result = buckets(rows, key: { directory(of: $0.path) }, ranked: nil) { $0.isEmpty ? word(ShellText.library("library.documents.folder.top")) : $0 }
            // The top level first, then folders in path order.
            result.sort { a, b in
                if a.id.isEmpty != b.id.isEmpty { return a.id.isEmpty }
                return a.id.localizedStandardCompare(b.id) == .orderedAscending
            }
            return result
        case .system:
            // No document carries its system yet (documents.list has no such column), so every document is unassigned.
            return rows.isEmpty ? [] : [DocumentGroup(id: "none", title: word(ShellText.library("library.documents.system.none", plain: "library.plain.documents.system.none")), rows: rows)]
        case .trust:
            let keys = DocumentRow.trustOrder + ["unlabelled"]
            return buckets(rows, key: { $0.authority.flatMap { DocumentRow.trustOrder.contains($0.rawValue) ? $0.rawValue : nil } ?? "unlabelled" }, ranked: keys) {
                word(trustTitle($0))
            }
        case .freshness:
            let keys = DocumentRow.freshnessOrder + ["unchecked"]
            return buckets(rows, key: { $0.freshness.flatMap { DocumentRow.freshnessOrder.contains($0.rawValue) ? $0.rawValue : nil } ?? "unchecked" }, ranked: keys) {
                word(freshnessTitle($0))
            }
        case .lastChanged:
            let keys = ["uncommitted", "today", "week", "month", "older"]
            return buckets(rows, key: { age(of: $0, now: now, calendar: calendar) }, ranked: keys) {
                word(ageTitle($0))
            }
        case .author:
            var result = buckets(rows, key: { $0.lastAuthor.map { $0.isYou == true ? "~you" : $0.name } ?? "~unknown" }, ranked: nil) {
                switch $0 {
                case "~you": word(ShellText.library("library.documents.you"))
                case "~unknown": word(ShellText.library("library.documents.author.unknown"))
                default: $0
                }
            }
            // You first, then people and agents by name, then documents with no known author.
            func rank(_ id: String) -> Int { id == "~you" ? 0 : (id == "~unknown" ? 2 : 1) }
            result.sort { a, b in
                rank(a.id) != rank(b.id) ? rank(a.id) < rank(b.id) : a.title.localizedStandardCompare(b.title) == .orderedAscending
            }
            return result
        }
    }

    /// One pass into buckets; `ranked` fixes the order of known keys (others follow, by key).
    private static func buckets(_ rows: [DocumentRow], key: (DocumentRow) -> String, ranked: [String]?, subtitle: (String) -> String = { _ in "" }, title: (String) -> String) -> [DocumentGroup] {
        var byKey: [String: [DocumentRow]] = [:]
        for row in rows { byKey[key(row), default: []].append(row) }
        var result: [DocumentGroup] = []
        for known in ranked ?? [] {
            if let bucket = byKey.removeValue(forKey: known) { result.append(DocumentGroup(id: known, title: title(known), subtitle: subtitle(known), rows: bucket)) }
        }
        // A value a newer daemon adds sorts after the known ones, but ahead of "unclassified" style trailing buckets.
        for rest in byKey.keys.sorted() {
            let group = DocumentGroup(id: rest, title: title(rest), subtitle: subtitle(rest), rows: byKey[rest] ?? [])
            if let last = ranked?.last, result.last?.id == last {
                result.insert(group, at: result.count - 1)
            } else {
                result.append(group)
            }
        }
        return result
    }

    static func trustTitle(_ key: String) -> LocalizedStringResource {
        switch key {
        case "source_of_truth": ShellText.library("library.documents.trust.source_of_truth")
        case "current": ShellText.library("library.documents.trust.current")
        case "proposal": ShellText.library("library.documents.trust.proposal")
        case "working_notes": ShellText.library("library.documents.trust.working_notes")
        case "historical": ShellText.library("library.documents.trust.historical")
        case "superseded": ShellText.library("library.documents.trust.superseded")
        default: ShellText.library("library.documents.trust.unlabelled")
        }
    }

    static func freshnessTitle(_ key: String) -> LocalizedStringResource {
        switch key {
        case "fresh": HealthPhrase.upToDate.title
        case "drifting": HealthPhrase.mayBeOutOfDate.title
        case "stale": HealthPhrase.needsALook.title
        case "exempt": HealthPhrase.keptAsRecord.title
        default: HealthPhrase.notCheckedYet.title
        }
    }

    private static func ageTitle(_ key: String) -> LocalizedStringResource {
        switch key {
        case "today": ShellText.library("library.documents.changed.today")
        case "week": ShellText.library("library.documents.changed.week")
        case "month": ShellText.library("library.documents.changed.month")
        case "older": ShellText.library("library.documents.changed.older")
        default: ShellText.library("library.documents.changed.uncommitted")
        }
    }

    static func directory(of path: String) -> String {
        guard let slash = path.lastIndex(of: "/") else { return "" }
        return String(path[..<slash])
    }

    private static func age(of row: DocumentRow, now: Date, calendar: Calendar) -> String {
        guard let date = row.lastChangedAt else { return "uncommitted" }
        if date >= calendar.startOfDay(for: now) { return "today" }
        if calendar.isDate(date, equalTo: now, toGranularity: .weekOfYear) { return "week" }
        if calendar.isDate(date, equalTo: now, toGranularity: .month) { return "month" }
        return "older"
    }

    // MARK: Folder outline

    private final class Folder {
        var subfolders: [String: Folder] = [:]
        var docs: [DocumentRow] = []
    }

    /// The folder outline of rows (already sorted): folders first in name order, then the folder's own documents in
    /// the chosen order. Every folder row carries the number of documents under it.
    static func tree(of rows: [DocumentRow]) -> [DocumentNode] {
        let root = Folder()
        for row in rows {
            var folder = root
            for part in row.path.split(separator: "/").dropLast() {
                let name = String(part)
                if let next = folder.subfolders[name] {
                    folder = next
                } else {
                    let next = Folder()
                    folder.subfolders[name] = next
                    folder = next
                }
            }
            folder.docs.append(row)
        }
        return nodes(of: root, path: "").nodes
    }

    private static func nodes(of folder: Folder, path: String) -> (nodes: [DocumentNode], count: Int) {
        var result: [DocumentNode] = []
        var total = folder.docs.count
        for name in folder.subfolders.keys.sorted(by: { $0.localizedStandardCompare($1) == .orderedAscending }) {
            guard let sub = folder.subfolders[name] else { continue }
            let subPath = path.isEmpty ? name : path + "/" + name
            let inner = nodes(of: sub, path: subPath)
            total += inner.count
            result.append(DocumentNode(folderPath: subPath, name: name, count: inner.count, children: inner.nodes))
        }
        result.append(contentsOf: folder.docs.map(DocumentNode.init(row:)))
        return (result, total)
    }
}

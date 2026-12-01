import Foundation
import Observation
import PlumbClient

/// The unique values among rows as (key, title) by title, for a filter menu: `key` is what the filter compares with.
struct KnowledgeChoice: Hashable, Identifiable {
    let key: String
    let title: String
    var id: String { key }
}

/// What the Decisions screen shows and in which order (APP_DESIGN 4.5.6): how the rows are grouped, how they sort inside a
/// group, the filters and the search. The groups are rebuilt only when a row or a choice changes, never in `body`
/// (KNW-07), and the build is a pure static function so it is tested without a screen.
@MainActor
@Observable
final class DecisionsViewState {
    enum Grouping: String, CaseIterable, Identifiable {
        case system, status, source, date
        var id: String { rawValue }
    }

    enum SortKey: String, CaseIterable, Identifiable {
        case newest, oldest, title, status
        var id: String { rawValue }
    }

    struct Filters: Equatable {
        var status: String?
        /// A system key; `Filters.noSystem` for decisions that belong to none.
        var system: String?
        var source: String?
        var search = ""
        /// The capsule above the list. It is not a filter of the menu: Clear Filters keeps it.
        var lens = DecisionLens.all

        static let noSystem = ""
        var isEmpty: Bool { status == nil && system == nil && source == nil && search.isEmpty }
        /// The filters other than the search (the toolbar badge counts these).
        var menuCount: Int { [status, system, source].compactMap { $0 }.count }
    }

    var grouping = Grouping.system { didSet { rebuild() } }
    var sortKey = SortKey.newest { didSet { rebuild() } }
    var filters = Filters() { didSet { rebuild() } }

    private(set) var groups: [KnowledgeGroup<DecisionRow>] = []
    private(set) var shown = 0
    /// Counts every time the groups were rebuilt, so a screen that derives from them (the narrow column's rows) knows to refresh.
    private(set) var revision = 0
    private(set) var total = 0
    private(set) var statuses: [String] = []
    private(set) var systems: [KnowledgeChoice] = []
    private(set) var sources: [String] = []
    /// How many decisions each lens holds (all of them, whatever else is filtered).
    private(set) var lensCounts: [DecisionLens: Int] = [:]
    @ObservationIgnored private var entries: [ListEntry<DecisionRow>] = []
    @ObservationIgnored private let rebuilder = SearchRebuilder()

    /// The rows changed (a page arrived or an index run ended).
    func update(_ entries: [ListEntry<DecisionRow>]) {
        self.entries = entries
        total = entries.count
        lensCounts = DecisionLens.counts(of: entries.map(\.row))
        statuses = KnowledgeGrouping.presentStatuses(entries, order: KnowledgeGrouping.decisionStatusOrder, status: \.row.status)
        sources = Self.sourceOrder.filter { kind in entries.contains { $0.row.sourceKind == kind } }
            + Set(entries.map(\.row.sourceKind)).subtracting(Self.sourceOrder).sorted()
        var titles: [String: String] = [:]
        var anyWithout = false
        for entry in entries {
            if let key = entry.row.subsystem, !key.isEmpty { titles[key] = entry.row.subsystemTitle ?? key } else { anyWithout = true }
        }
        systems = titles.map { KnowledgeChoice(key: $0.key, title: $0.value) }.sorted { $0.title.localizedStandardCompare($1.title) == .orderedAscending }
        if anyWithout && !systems.isEmpty { systems.append(KnowledgeChoice(key: Filters.noSystem, title: KnowledgeGrouping.noSystemTitle)) }
        rebuild()
    }

    /// Clears the menu's filters and the search; the lens stays.
    func clearFilters() { filters = Filters(lens: filters.lens) }

    /// Filters, sorts and groups: at once for a small list, off the main thread for a big one (b2-34).
    private func rebuild() {
        let (entries, grouping, sort, filters) = (entries, grouping, sortKey, filters)
        rebuilder.run(count: entries.count, compute: { Self.build(entries, grouping: grouping, sort: sort, filters: filters) }) { [weak self] groups in
            self?.groups = groups
            self?.shown = groups.reduce(0) { $0 + $1.entries.count }
            self?.revision += 1
        }
    }

    /// Waits for the rebuild asked for last (tests).
    func settled() async { await rebuilder.settled() }

    /// Where decisions come from, most certain first (APP_DESIGN 4.5.6).
    nonisolated static let sourceOrder = ["adr", "commit_trailer", "agent", "doc_section", "code_comment", "commit_pattern", "ai_extracted"]
    nonisolated static let possibleID = "possible"

    nonisolated static func build(
        _ entries: [ListEntry<DecisionRow>], grouping: Grouping, sort: SortKey, filters: Filters
    ) -> [KnowledgeGroup<DecisionRow>] {
        let query = SearchQuery(filters.search)
        let kept = entries.filter { matches($0.row, filters, query: query) }.sorted { ordered($0.row, $1.row, by: sort) }
        // What an AI only guessed is never mixed in with what a record says: it has its own group at the end.
        let possible = grouping == .source ? [] : kept.filter { $0.row.basis == .hypothesis }
        let rest = grouping == .source ? kept : kept.filter { $0.row.basis != .hypothesis }
        var groups: [KnowledgeGroup<DecisionRow>]
        switch grouping {
        case .status:
            groups = KnowledgeGrouping.byStatus(rest, order: KnowledgeGrouping.decisionStatusOrder, status: \.row.status, title: KnowledgeText.decisionStatus)
        case .source:
            groups = (sourceOrder + Set(rest.map(\.row.sourceKind)).subtracting(sourceOrder).sorted()).compactMap { kind in
                let rows = rest.filter { $0.row.sourceKind == kind }
                return rows.isEmpty ? nil : KnowledgeGroup(id: kind, title: KnowledgeText.decisionSource(kind), entries: rows)
            }
        case .system:
            var bySystem: [String: KnowledgeGroup<DecisionRow>] = [:]
            for entry in rest {
                let key = entry.row.subsystem ?? ""
                let title = key.isEmpty ? KnowledgeGrouping.noSystemTitle : (entry.row.subsystemTitle ?? key)
                bySystem[key, default: KnowledgeGroup(id: key, title: title, entries: [])].entries.append(entry)
            }
            groups = bySystem.values.sorted { a, b in
                if a.id.isEmpty != b.id.isEmpty { return b.id.isEmpty }
                return a.title.localizedStandardCompare(b.title) == .orderedAscending
            }
        case .date:
            var byYear: [Int: [ListEntry<DecisionRow>]] = [:]
            var undated: [ListEntry<DecisionRow>] = []
            for entry in rest {
                if let date = entry.row.decidedAt { byYear[Calendar.current.component(.year, from: date), default: []].append(entry) } else { undated.append(entry) }
            }
            let years = byYear.keys.sorted(by: sort == .oldest ? (<) : (>))
            groups = years.map { KnowledgeGroup(id: "\($0)", title: String($0), entries: byYear[$0] ?? []) }
            if !undated.isEmpty { groups.append(KnowledgeGroup(id: "undated", title: KnowledgeText.w("word.group.noDate", "No date"), entries: undated)) }
        }
        if !possible.isEmpty {
            groups.append(KnowledgeGroup(id: possibleID, title: KnowledgeText.w("word.group.possibleDecisions", "Possible decisions"), entries: possible))
        }
        return groups
    }

    nonisolated static func matches(_ row: DecisionRow, _ filters: Filters) -> Bool {
        matches(row, filters, query: SearchQuery(filters.search))
    }

    nonisolated static func matches(_ row: DecisionRow, _ filters: Filters, query: SearchQuery) -> Bool {
        if !filters.lens.contains(row) { return false }
        if let status = filters.status, row.status != status { return false }
        if let system = filters.system, (row.subsystem ?? "") != system { return false }
        if let source = filters.source, row.sourceKind != source { return false }
        return query.matches(row.title, row.question, row.decision, row.subsystemTitle)
    }

    nonisolated static func ordered(_ a: DecisionRow, _ b: DecisionRow, by key: SortKey) -> Bool {
        let byTitle = a.title.localizedStandardCompare(b.title)
        switch key {
        case .title:
            return byTitle == .orderedAscending
        case .status:
            let order = KnowledgeGrouping.decisionStatusOrder
            let ra = order.firstIndex(of: a.status) ?? order.count, rb = order.firstIndex(of: b.status) ?? order.count
            return ra != rb ? ra < rb : byTitle == .orderedAscending
        case .newest, .oldest:
            switch (a.decidedAt, b.decidedAt) {
            case let (x?, y?) where x != y: return key == .newest ? x > y : x < y
            case (.some, nil): return true
            case (nil, .some): return false
            default: return byTitle == .orderedAscending
            }
        }
    }
}

/// What the Ideas screen shows and in which order (APP_DESIGN 4.5.7): grouped by status (what is worth a second look first)
/// or by system or by where it came from; inside a group the ideas with a "revisit when" condition come first.
@MainActor
@Observable
final class IdeasViewState {
    enum Grouping: String, CaseIterable, Identifiable {
        case status, system, source
        var id: String { rawValue }
    }

    enum SortKey: String, CaseIterable, Identifiable {
        case revisit, title
        var id: String { rawValue }
    }

    struct Filters: Equatable {
        var status: String?
        var system: String?
        var source: String?
        var search = ""
        /// The capsule above the list. It is not a filter of the menu: Clear Filters keeps it.
        var lens = IdeaLens.all

        var isEmpty: Bool { status == nil && system == nil && source == nil && search.isEmpty }
        var menuCount: Int { [status, system, source].compactMap { $0 }.count }
    }

    var grouping = Grouping.status { didSet { rebuild() } }
    var sortKey = SortKey.revisit { didSet { rebuild() } }
    var filters = Filters() { didSet { rebuild() } }

    private(set) var groups: [KnowledgeGroup<IdeaRow>] = []
    private(set) var shown = 0
    private(set) var total = 0
    private(set) var statuses: [String] = []
    private(set) var systems: [KnowledgeChoice] = []
    private(set) var sources: [String] = []
    /// How many ideas each lens holds (all of them, whatever else is filtered).
    private(set) var lensCounts: [IdeaLens: Int] = [:]
    @ObservationIgnored private var entries: [ListEntry<IdeaRow>] = []
    @ObservationIgnored private let rebuilder = SearchRebuilder()

    func update(_ entries: [ListEntry<IdeaRow>]) {
        self.entries = entries
        total = entries.count
        lensCounts = IdeaLens.counts(of: entries.map(\.row))
        statuses = KnowledgeGrouping.presentStatuses(entries, order: KnowledgeGrouping.ideaStatusOrder, status: \.row.status)
        systems = KnowledgeGrouping.ideaSystems(entries).map { KnowledgeChoice(key: $0.key, title: $0.title) }
        sources = Self.sourceOrder.filter { kind in entries.contains { Self.sourceKind($0.row) == kind } }
        rebuild()
    }

    /// Clears the menu's filters and the search; the lens stays.
    func clearFilters() { filters = Filters(lens: filters.lens) }

    /// Filters, sorts and groups: at once for a small list, off the main thread for a big one (b2-34).
    private func rebuild() {
        let (entries, grouping, sort, filters) = (entries, grouping, sortKey, filters)
        rebuilder.run(count: entries.count, compute: { Self.build(entries, grouping: grouping, sort: sort, filters: filters) }) { [weak self] groups in
            self?.groups = groups
            self?.shown = groups.reduce(0) { $0 + $1.entries.count }
        }
    }

    /// Waits for the rebuild asked for last (tests).
    func settled() async { await rebuilder.settled() }

    /// Where an idea came from, as the filter and the grouping see it.
    nonisolated static let sourceOrder = ["rule", "agent", "ai"]

    nonisolated static func sourceKind(_ row: IdeaRow) -> String {
        if row.extractor.hasPrefix("ai:") { return "ai" }
        return row.extractor == "agent" ? "agent" : "rule"
    }

    nonisolated static func build(_ entries: [ListEntry<IdeaRow>], grouping: Grouping, sort: SortKey, filters: Filters) -> [KnowledgeGroup<IdeaRow>] {
        let query = SearchQuery(filters.search)
        let kept = entries.filter { matches($0.row, filters, query: query) }.sorted { ordered($0.row, $1.row, by: sort) }
        switch grouping {
        case .status:
            return KnowledgeGrouping.byStatus(kept, order: KnowledgeGrouping.ideaStatusOrder, status: \.row.status, title: KnowledgeText.ideaGroupTitle)
        case .source:
            return sourceOrder.compactMap { kind in
                let rows = kept.filter { sourceKind($0.row) == kind }
                return rows.isEmpty ? nil : KnowledgeGroup(id: kind, title: KnowledgeText.ideaOrigin(kind), entries: rows)
            }
        case .system:
            var bySystem: [String: KnowledgeGroup<IdeaRow>] = [:]
            for entry in kept {
                let key = entry.row.subsystem ?? ""
                let title = key.isEmpty ? KnowledgeGrouping.noSystemTitle : (entry.row.subsystemTitle ?? key)
                bySystem[key, default: KnowledgeGroup(id: key, title: title, entries: [])].entries.append(entry)
            }
            return bySystem.values.sorted { a, b in
                if a.id.isEmpty != b.id.isEmpty { return b.id.isEmpty }
                return a.title.localizedStandardCompare(b.title) == .orderedAscending
            }
        }
    }

    nonisolated static func matches(_ row: IdeaRow, _ filters: Filters) -> Bool {
        matches(row, filters, query: SearchQuery(filters.search))
    }

    nonisolated static func matches(_ row: IdeaRow, _ filters: Filters, query: SearchQuery) -> Bool {
        if !filters.lens.contains(row) { return false }
        if let status = filters.status, row.status != status { return false }
        if let system = filters.system, (row.subsystem ?? "") != system { return false }
        if let source = filters.source, sourceKind(row) != source { return false }
        return query.matches(row.title, row.summary, row.reasoning, row.whyNot, row.subsystemTitle)
    }

    nonisolated static func ordered(_ a: IdeaRow, _ b: IdeaRow, by key: SortKey) -> Bool {
        let byTitle = a.title.localizedStandardCompare(b.title)
        if key == .revisit {
            let ra = (a.revisitWhen ?? "").isEmpty ? 1 : 0, rb = (b.revisitWhen ?? "").isEmpty ? 1 : 0
            if ra != rb { return ra < rb }
        }
        return byTitle == .orderedAscending
    }
}

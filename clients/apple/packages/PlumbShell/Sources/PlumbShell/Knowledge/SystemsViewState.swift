import Foundation
import Observation
import PlumbClient

/// What the Systems screen shows and in which order (APP_DESIGN 4.5.4): the lens, the search and the sort.
/// The sorted rows are kept here and rebuilt only when the rows or the sort change, never in `body` (KNW-07).
@MainActor
@Observable
final class SystemsViewState {
    /// Gallery, Map or List (the window's choice lives in the screen, with the profile default).
    typealias Mode = SystemsViewMode

    /// The Sort By menu's orders. Attention is the default: what needs a look first.
    enum SortKey: String, CaseIterable, Identifiable {
        case attention, name, documents, code, freshness, open, changes, leastDocumented
        var id: String { rawValue }
    }

    var sortOrder: [KeyPathComparator<ListEntry<SystemRow>>] = SystemsViewState.comparators(.attention) {
        didSet { resort() }
    }

    /// What the search field says (b2-34): narrows the table and the map to systems that match every word.
    var search = "" {
        didSet {
            guard search != oldValue else { return }
            resort()
        }
    }

    private(set) var sorted: [ListEntry<SystemRow>] = []
    /// The Gallery's cards, in the same order and with the same search as `sorted`; every word is worked out here, once.
    private(set) var cards: [SystemCardContent] = []
    /// The capsule above the list (All, Needs a look, Thinly documented, Changed this week).
    var lens = SystemLens.all {
        didSet { if lens != oldValue { resort() } }
    }
    /// How many systems each lens holds (whatever the search says).
    private(set) var lensCounts: [SystemLens: Int] = [:]
    private(set) var count = 0
    /// How many systems match the search (all of them with none).
    private(set) var shown = 0
    /// How many of those are planned (no code yet). `shown` leaves them out so the page and the sidebar agree (decisions/fp-24b-areas.md).
    private(set) var shownPlanned = 0
    @ObservationIgnored private var rows: [ListEntry<SystemRow>] = []

    /// The rows changed (a page arrived or an index run ended).
    func update(_ entries: [ListEntry<SystemRow>]) {
        rows = entries
        rebuildAllCards()
        count = entries.count
        lensCounts = SystemLens.counts(of: entries.map(\.row))
        resort()
    }

    func clearSearch() { search = "" }

    /// How many decisions each system has, by system key, once the screen knows them (`systems.list` does not carry
    /// them); nil keeps the decisions line off the cards. Rebuilds the cards.
    func setDecisionCounts(_ counts: [String: Int64]?) {
        guard counts != decisionCounts else { return }
        decisionCounts = counts
        rebuildAllCards()
        resort()
    }

    @ObservationIgnored private var decisionCounts: [String: Int64]?
    @ObservationIgnored private var allCards: [Int: SystemCardContent] = [:]

    /// The words the cards were built in. A card's health line and summary are worded when it is built, so a change of
    /// profile must rebuild them (pp-19): nothing shows the old register until a reload.
    @ObservationIgnored private var cardRegister = PageNames.currentRegister

    /// The profile's words changed: rebuild the cards in them. Does nothing when they are already in them.
    func reword(_ register: WordRegister) {
        guard register != cardRegister else { return }
        rebuildAllCards()
        resort()
    }

    private func rebuildAllCards() {
        cardRegister = PageNames.currentRegister
        var built: [Int: SystemCardContent] = [:]
        built.reserveCapacity(rows.count)
        for entry in rows { built[entry.id] = SystemCardContent(entry: entry, decisions: decisionCounts.map { $0[entry.row.key] ?? 0 }) }
        allCards = built
    }

    /// What the search reads of a system: its name, kind, paths and the files that are its source of truth.
    nonisolated static func fields(_ row: SystemRow) -> [String?] {
        [row.title, row.key, row.kind, row.sourceOfTruthPath] + row.rootPaths.map { Optional($0) }
    }

    func sort(by key: SortKey) {
        sortOrder = Self.comparators(key)
    }

    /// The Sort By key the current order starts with, nil for a column-header sort the menu does not name.
    var sortKey: SortKey? {
        SortKey.allCases.first { Self.comparators($0).first?.keyPath == sortOrder.first?.keyPath }
    }

    private func resort() {
        let query = SearchQuery(search)
        let inLens = lens == .all ? rows : rows.filter { lens.contains($0.row) }
        sorted = query.filter(inLens) { Self.fields($0.row) }.sorted(using: sortOrder)
        shownPlanned = sorted.filter { $0.row.status == "planned" }.count
        shown = sorted.count - shownPlanned
        cards = sorted.compactMap { allCards[$0.id] }
    }

    static func comparators(_ key: SortKey) -> [KeyPathComparator<ListEntry<SystemRow>>] {
        let name = KeyPathComparator(\ListEntry<SystemRow>.row.title, comparator: .localizedStandard)
        switch key {
        case .attention: return [KeyPathComparator(\.row.attention, order: .reverse), name]
        case .name: return [name]
        case .documents: return [KeyPathComparator(\.row.documentCount, order: .reverse), name]
        case .code: return [KeyPathComparator(\.row.sourceFiles, order: .reverse), name]
        case .freshness: return [KeyPathComparator(\.row.freshnessRank, order: .reverse), name]
        case .open: return [KeyPathComparator(\.row.openCount, order: .reverse), name]
        case .changes: return [KeyPathComparator(\.row.changedRecently, order: .reverse), name]
        case .leastDocumented: return [KeyPathComparator(\.row.coverageRank), KeyPathComparator(\.row.documentCount), name]
        }
    }
}

/// The list's facts with their defaults, for sorting and for the columns (an absent fact counts as none).
extension SystemRow {
    var documentCount: Int64 { documents ?? 0 }
    var openCount: Int64 { openFindings ?? 0 }
    var changedRecently: Int64 { changed7d ?? 0 }
    var competingCount: Int64 { competing ?? 0 }

    /// How well documented, worst first when ascending: no documents, few, well documented, not measured.
    var coverageRank: Int {
        switch coverage {
        case "missing": 0
        case "thin": 1
        case "documented": 2
        default: 3
        }
    }

    /// Worse freshness sorts higher: stale, drifting, unknown, fresh, exempt, not scored.
    var freshnessRank: Int {
        switch freshness {
        case "stale": 4
        case "drifting": 3
        case "unknown": 2
        case "fresh": 1
        default: 0
        }
    }

    /// The Attention order (decisions/b2-24-system-page.md): open findings first, then competing sources of truth,
    /// then stale or drifting freshness, then documents changed in the last 7 days.
    var attention: Int64 {
        let open = min(openCount, 999) * 1_000_000
        let competing = min(competingCount, 99) * 10000
        let fresh = Int64(freshnessRank >= 3 ? freshnessRank : 0) * 1000
        return open + competing + fresh + min(changedRecently, 999)
    }

    /// The sort key of the Source of truth column: its path, systems without one last.
    var sourceSortKey: String { sourceOfTruthPath ?? "\u{10FFFF}" }
}

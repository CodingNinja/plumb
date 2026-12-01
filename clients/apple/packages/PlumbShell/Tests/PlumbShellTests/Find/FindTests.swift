import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

// b2-34: ⌘F everywhere. The pure parts: the query, the model-side filters of each list and the routing of Edit > Find.

@Suite("Search query")
struct SearchQueryTests {
    @Test("every word must be somewhere in the row, in any field, ignoring case and accents")
    func words() {
        let query = SearchQuery("  café   STORAGE ")
        #expect(query.terms == ["café", "STORAGE"])
        #expect(query.matches("Storage engine", "notes about Cafe"))
        #expect(query.matches(["cafe storage", nil]))
        #expect(!query.matches("Storage engine", nil))
        #expect(SearchQuery.none.matches([nil]))
        #expect(SearchQuery("   ").isEmpty)
    }

    @Test("filter keeps order and returns everything for an empty query")
    func filter() {
        let items = ["alpha one", "beta two", "alpha three"]
        #expect(SearchQuery("alpha").filter(items) { [$0] } == ["alpha one", "alpha three"])
        #expect(SearchQuery("").filter(items) { [$0] } == items)
    }
}

@MainActor
@Suite("Search rebuilder")
struct SearchRebuilderTests {
    @Test("a small list is rebuilt at once, a big one in the background, and only the newest answer is published")
    func schedules() async {
        let rebuilder = SearchRebuilder()
        var published: [Int] = []
        rebuilder.run(count: 10, compute: { 1 }) { published.append($0) }
        #expect(published == [1])
        #expect(!rebuilder.isWorking)
        rebuilder.run(count: SearchRebuilder.backgroundThreshold + 1, compute: { 2 }) { published.append($0) }
        #expect(rebuilder.isWorking)
        #expect(published == [1])
        // A newer request overtakes the one in flight.
        rebuilder.run(count: SearchRebuilder.backgroundThreshold + 1, compute: { 3 }) { published.append($0) }
        await rebuilder.settled()
        #expect(published == [1, 3])
        #expect(!rebuilder.isWorking)
    }
}

@Suite("List filters")
struct ListFilterTests {
    private func entries<Row: Hashable & Sendable>(_ rows: [Row]) -> [ListEntry<Row>] {
        rows.enumerated().map { ListEntry(id: $0.offset, row: $0.element) }
    }

    @Test("decisions: several words across title, question and decision, and none shown says so")
    func decisions() {
        var a = DecisionRow(key: "a", title: "Use SQLite", status: "accepted", sourceKind: "adr", basis: .observed)
        a.question = "Which store?"
        a.decision = "Embedded database"
        let b = DecisionRow(key: "b", title: "Use Postgres", status: "accepted", sourceKind: "adr", basis: .observed)
        var filters = DecisionsViewState.Filters()
        filters.search = "sqlite store"
        let groups = DecisionsViewState.build(entries([a, b]), grouping: .status, sort: .title, filters: filters)
        #expect(groups.flatMap(\.entries).map(\.row.key) == ["a"])
        filters.search = "mongo"
        #expect(DecisionsViewState.build(entries([a, b]), grouping: .status, sort: .title, filters: filters).isEmpty)
    }

    @Test("ideas: the search reads the summary and the reasoning")
    func ideas() {
        var a = IdeaRow(key: "a", title: "Cache it", status: "open", basis: .observed, extractor: "agent")
        a.summary = "Keep rendered pages"
        let b = IdeaRow(key: "b", title: "Drop it", status: "open", basis: .observed, extractor: "agent")
        var filters = IdeasViewState.Filters()
        filters.search = "RENDERED"
        #expect(IdeasViewState.build(entries([a, b]), grouping: .status, sort: .title, filters: filters).flatMap(\.entries).map(\.row.key) == ["a"])
    }

    @Test("a big decisions list is filtered in the background and settles to the same answer")
    @MainActor
    func bigList() async {
        let rows = (0 ..< SearchRebuilder.backgroundThreshold + 200).map { index in
            DecisionRow(key: "k\(index)", title: index % 2 == 0 ? "Even \(index)" : "Odd \(index)", status: "accepted", sourceKind: "adr", basis: .observed)
        }
        let state = DecisionsViewState()
        state.update(entries(rows))
        await state.settled()
        #expect(state.shown == rows.count)
        state.filters.search = "even"
        await state.settled()
        #expect(state.shown == (rows.count + 1) / 2)
    }

    @Test("documents: the layout holds only what matches, counts follow, and the search is remembered for the empty state")
    func documents() {
        func doc(_ path: String, title: String, summary: String? = nil) -> DocumentRow {
            var row = DocumentRow(docUID: "d_\(path)", path: path, title: title, kind: "markdown", sizeBytes: 10)
            row.summary = summary
            return row
        }
        let rows = [doc("docs/a.md", title: "Storage design", summary: "How rows are stored"), doc("docs/b.md", title: "Reader notes"), doc("README.md", title: "Readme")]
        let options = DocumentsViewOptions()
        let all = DocumentsLayoutBuilder.build(rows: rows, options: options, now: .now)
        #expect(all.visibleCount == 3 && all.search.isEmpty)
        let found = DocumentsLayoutBuilder.build(rows: rows, options: options, now: .now, search: SearchQuery("stored docs"))
        #expect(found.visibleCount == 1 && found.documentCount == 3 && found.search == "stored docs")
        let none = DocumentsLayoutBuilder.build(rows: rows, options: options, now: .now, search: SearchQuery("zzz"))
        #expect(none.visibleCount == 0 && none.search == "zzz")
    }

    @Test("systems: the table and the map narrow together and the count follows")
    @MainActor
    func systems() {
        let state = SystemsViewState()
        let rows = [
            SystemRow(key: "engine", title: "Engine trim", titleBasis: "observed", kind: "module", status: "ok", coverage: "full", rootPaths: ["src/engine"], sourceFiles: 4, sourceLines: 100),
            SystemRow(key: "reader", title: "Reader", titleBasis: "observed", kind: "module", status: "ok", coverage: "full", rootPaths: ["src/reader"], sourceFiles: 2, sourceLines: 50),
        ]
        state.update(rows.enumerated().map { ListEntry(id: $0.offset, row: $0.element) })
        #expect(state.shown == 2 && state.count == 2)
        state.search = "src/reader"
        #expect(state.sorted.map(\.row.key) == ["reader"] && state.shown == 1 && state.count == 2)
        state.clearSearch()
        #expect(state.shown == 2)
    }
}

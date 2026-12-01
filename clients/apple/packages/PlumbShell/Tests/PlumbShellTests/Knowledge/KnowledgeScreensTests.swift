import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization
import Testing

private func decision(_ key: String, status: String = "accepted", system: String? = nil, title: String? = nil) -> DecisionRow {
    var row = DecisionRow(key: key, title: key, status: status, sourceKind: "adr", basis: .observed)
    row.subsystem = system
    row.subsystemTitle = title
    return row
}

private func idea(_ key: String, status: String, system: String? = nil, title: String? = nil) -> IdeaRow {
    var row = IdeaRow(key: key, title: key, status: status, basis: .observed, extractor: "agent")
    row.subsystem = system
    row.subsystemTitle = title
    return row
}

private func entries<Row: Hashable & Sendable>(_ rows: [Row]) -> [ListEntry<Row>] {
    rows.enumerated().map { ListEntry(id: $0.offset, row: $0.element) }
}

private func dated(_ key: String, _ date: Date?, status: String = "accepted", basis: Basis = .observed, source: String = "adr") -> DecisionRow {
    var row = DecisionRow(key: key, title: key, status: status, sourceKind: source, basis: basis)
    row.decidedAt = date
    return row
}

private func at(_ year: Int, _ month: Int = 6) -> Date {
    Calendar.current.date(from: DateComponents(year: year, month: month, day: 15, hour: 12)) ?? .distantPast
}

@MainActor
@Suite("Knowledge grouping")
struct KnowledgeGroupingTests {
    private func build(_ rows: [DecisionRow], _ grouping: DecisionsViewState.Grouping, sort: DecisionsViewState.SortKey = .newest, filters: DecisionsViewState.Filters = .init()) -> [KnowledgeGroup<DecisionRow>] {
        DecisionsViewState.build(entries(rows), grouping: grouping, sort: sort, filters: filters)
    }

    @Test("decisions group by system with titles sorted and the unassigned last")
    func bySystem() {
        let groups = build([
            decision("a", system: "storage", title: "Storage"), decision("b"), decision("c", system: "engine", title: "Engine Trim"),
            decision("d", system: "storage", title: "Storage"),
        ], .system, sort: .title)
        #expect(groups.map(\.title) == ["Engine Trim", "Storage", KnowledgeGrouping.noSystemTitle])
        #expect(groups[1].entries.map(\.row.key) == ["a", "d"])
    }

    @Test("decisions group by status in the spec's order, unknown statuses last, and the filter narrows")
    func byStatus() {
        let rows = [decision("a", status: "rejected"), decision("b", status: "accepted"), decision("c", status: "weird"), decision("d", status: "proposed")]
        let groups = build(rows, .status)
        #expect(groups.map(\.id) == ["proposed", "accepted", "rejected", "weird"])
        #expect(groups.map(\.title) == ["Proposed", "Accepted", "Rejected", "Weird"])
        var filters = DecisionsViewState.Filters()
        filters.status = "accepted"
        #expect(build(rows, .system, filters: filters).flatMap(\.entries).map(\.row.key) == ["b"])
    }

    @Test("newest first puts undated decisions last; by date groups are years, newest year first, then no date")
    func byDate() {
        let rows = [dated("old", at(2024)), dated("none", nil), dated("new", at(2026)), dated("mid", at(2026, 2))]
        let groups = build(rows, .date)
        #expect(groups.map(\.title) == ["2026", "2024", "No date"])
        #expect(groups[0].entries.map(\.row.key) == ["new", "mid"])
        let oldest = build(rows, .date, sort: .oldest)
        #expect(oldest.map(\.title) == ["2024", "2026", "No date"])
        #expect(oldest[1].entries.map(\.row.key) == ["mid", "new"])
    }

    @Test("what an AI only guessed has its own group at the end, except when grouped by source")
    func possible() {
        let rows = [dated("a", at(2026)), dated("guess", at(2026), status: "proposed", basis: .hypothesis, source: "ai_extracted")]
        let groups = build(rows, .status)
        #expect(groups.map(\.id) == ["accepted", DecisionsViewState.possibleID])
        #expect(groups.last?.entries.map(\.row.key) == ["guess"])
        #expect(build(rows, .source).map(\.id) == ["adr", "ai_extracted"])
    }

    @Test("filters by system, source and search compose; no system is its own choice")
    func filters() {
        let rows = [
            decision("a", system: "engine", title: "Engine Trim"), decision("b"), dated("c", at(2026), source: "doc_section"),
        ]
        var f = DecisionsViewState.Filters()
        f.system = "engine"
        #expect(build(rows, .status, filters: f).flatMap(\.entries).map(\.row.key) == ["a"])
        f.system = DecisionsViewState.Filters.noSystem
        #expect(Set(build(rows, .status, filters: f).flatMap(\.entries).map(\.row.key)) == ["b", "c"])
        f.source = "doc_section"
        #expect(build(rows, .status, filters: f).flatMap(\.entries).map(\.row.key) == ["c"])
        var search = DecisionsViewState.Filters()
        search.search = "  engine "
        #expect(build(rows, .status, filters: search).flatMap(\.entries).map(\.row.key) == ["a"])
        #expect(!search.isEmpty && DecisionsViewState.Filters().isEmpty)
    }

    @Test("the view state keeps the choices the toolbar menus list")
    func choices() {
        let state = DecisionsViewState()
        state.update(entries([decision("a", status: "rejected", system: "s", title: "Storage"), decision("b", status: "accepted")]))
        #expect(state.statuses == ["accepted", "rejected"])
        #expect(state.systems.map(\.title) == ["Storage", KnowledgeGrouping.noSystemTitle])
        #expect(state.shown == 2)
        state.filters.status = "rejected"
        #expect(state.shown == 1)
        state.clearFilters()
        #expect(state.shown == 2)
    }

    private func ideaGroups(_ rows: [IdeaRow], _ grouping: IdeasViewState.Grouping = .status, sort: IdeasViewState.SortKey = .revisit, filters: IdeasViewState.Filters = .init()) -> [KnowledgeGroup<IdeaRow>] {
        IdeasViewState.build(entries(rows), grouping: grouping, sort: sort, filters: filters)
    }

    @Test("ideas group by status, deferred first, and filter by status and system")
    func ideas() {
        let list = [
            idea("a", status: "implemented"), idea("b", status: "deferred", system: "engine", title: "Engine Trim"),
            idea("c", status: "open_question", system: "engine", title: "Engine Trim"), idea("d", status: "proposed"),
        ]
        #expect(ideaGroups(list).map(\.title) == ["Deferred", "Proposed", "Open questions", "Implemented"])
        var f = IdeasViewState.Filters()
        f.system = "engine"
        #expect(ideaGroups(list, filters: f).flatMap(\.entries).map(\.row.key) == ["b", "c"])
        #expect(KnowledgeGrouping.ideaSystems(entries(list)).map(\.title) == ["Engine Trim"])
    }

    @Test("ideas with a revisit condition come first in a group, and ideas group by where they came from")
    func ideaRevisitAndOrigin() {
        var withRevisit = idea("z", status: "deferred")
        withRevisit.revisitWhen = "when the sensor allows it"
        var ai = idea("ai", status: "proposed")
        ai.extractor = "ai:ideas.extract@1"
        var rule = idea("r", status: "proposed")
        rule.extractor = "rule:madr-options@1"
        let list = [idea("a", status: "deferred"), withRevisit]
        #expect(ideaGroups(list)[0].entries.map(\.row.key) == ["z", "a"])
        #expect(ideaGroups(list, sort: .title)[0].entries.map(\.row.key) == ["a", "z"])
        #expect(ideaGroups([ai, rule], .source).map(\.id) == ["rule", "ai"])
        #expect(ideaGroups([ai, rule], .system).map(\.title) == [KnowledgeGrouping.noSystemTitle])
    }
}

@Suite("Agent briefs")
struct KnowledgeBriefTests {
    @Test("a decision brief holds the author's words, the options, the tripwires and the source")
    func decisionBrief() {
        var row = DecisionRow(key: "poll", title: "Poll at 10 Hz", status: "accepted", sourceKind: "doc_section", basis: .inferred)
        row.decision = "Poll ten times a second."
        row.rationale = "Subscriptions are not established."
        row.sourcePath = "TRIM.md"
        row.sourceLine = 58
        row.subsystemTitle = "Engine Trim"
        let detail = DecisionsGetResult(
            decision: row,
            options: [DecisionOptionRow(title: "Polling", outcome: "chosen", reason: "Simple")],
            assumptions: [DecisionAssumption(text: "No subscriptions", state: "changed")], supersedes: [], replacedBy: [],
            tripwires: [DecisionTripwire(id: "t", kind: "keyword", pattern: "subscribe(", enabled: true, hitCount: 1, hits: [TripwireHit(path: "docs/a.md", line: 3)])],
            watches: [],
            meta: ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
        )
        let brief = KnowledgeBrief.decision(row, detail: detail)
        #expect(brief.hasPrefix("# Decision: Poll at 10 Hz\n"))
        #expect(brief.contains("- Status: Accepted") && brief.contains("- System: Engine Trim"))
        #expect(brief.contains("Source: Section of a document, TRIM.md:58"))
        #expect(brief.contains("\u{201C}Subscriptions are not established.\u{201D}"))
        #expect(brief.contains("- **Polling** (Chosen): Simple"))
        #expect(brief.contains("No subscriptions (May have changed)"))
        #expect(brief.contains("Watches for the word \u{201C}subscribe(\u{201D}") && brief.contains("  - docs/a.md:3"))
        // Without the page's read the brief is still whole, minus what only the page knows.
        #expect(!KnowledgeBrief.decision(row).contains("Options considered"))
    }

    @Test("an AI guess says so in the brief")
    func guess() {
        let row = DecisionRow(key: "g", title: "Use pnpm", status: "proposed", sourceKind: "ai_extracted", basis: .hypothesis)
        #expect(KnowledgeBrief.decision(row).contains("Suggested by on-device AI"))
    }

    @Test("an idea brief holds its reasoning, why not, revisit condition, decision and code")
    func ideaBrief() {
        var row = IdeaRow(key: "i", title: "CAN event subscriptions", status: "deferred", basis: .observed, extractor: "rule:madr-options@1")
        row.reasoning = "Reduce bus traffic."
        row.whyNot = "Hardware support not established."
        row.revisitWhen = "captures show subscriptions"
        row.relatedDecisionTitle = "Poll at 10 Hz"
        row.relatedDecision = "poll"
        row.relatedPaths = ["src/trim/trim_control.cpp"]
        let brief = KnowledgeBrief.idea(row)
        #expect(brief.hasPrefix("# Idea: CAN event subscriptions\n"))
        for part in ["## Original reasoning", "Reduce bus traffic.", "## Why it was not taken", "## Revisit when", "## Related decision", "Poll at 10 Hz", "- `src/trim/trim_control.cpp`"] {
            #expect(brief.contains(part), "missing \(part)")
        }
        #expect(!brief.contains("## What it is"))
    }
}

@Suite("Knowledge words")
struct KnowledgeWordsTests {
    @Test("statuses read as plain words, and an unknown one is shown as sent")
    func statuses() {
        #expect(KnowledgeText.decisionStatus("superseded") == "Replaced")
        #expect(KnowledgeText.decisionStatus("new_kind") == "New kind")
        #expect(KnowledgeText.ideaStatus("open_question") == "Open question")
        #expect(KnowledgeText.systemStatus("planned") == "Planned, no code yet")
        #expect(KnowledgeText.coverage("missing") == "No documents")
        #expect(KnowledgeText.optionOutcome("chosen") == "Chosen")
        #expect(KnowledgeText.assumptionState("changed") == "May have changed")
    }

    @Test("every known status has a tooltip")
    func tooltips() {
        for status in KnowledgeGrouping.decisionStatusOrder { #expect(!KnowledgeText.decisionStatusHelp(status).isEmpty) }
        for status in KnowledgeGrouping.ideaStatusOrder { #expect(!KnowledgeText.ideaStatusHelp(status).isEmpty) }
        for status in ["implemented", "planned", "removed"] { #expect(!KnowledgeText.systemStatusHelp(status).isEmpty) }
        for status in ["documented", "thin", "missing"] { #expect(!KnowledgeText.coverageHelp(status).isEmpty) }
    }

    @Test("a member's reason words read as a sentence")
    func memberReason() {
        #expect(KnowledgeText.memberReason("link, path x2") == "Links to it, mentions a path inside it")
        #expect(KnowledgeText.memberReason("heading") == "Has its name as a heading")
        #expect(KnowledgeText.memberReason("") == "")
    }

    @Test("the facts line of a system and the counts")
    func facts() {
        var row = SystemRow(key: "k", title: "Engine Trim", titleBasis: "path", kind: "module", status: "implemented", coverage: "thin", rootPaths: ["src/trim"], sourceFiles: 1, sourceLines: 10)
        #expect(KnowledgeText.systemFacts(row) == "Module · src/trim · 1 source file")
        row.sourceFiles = 8
        #expect(KnowledgeText.systemFacts(row).hasSuffix("8 source files"))
    }

    @Test("what found an idea reads in words")
    func ideaSource() {
        #expect(KnowledgeText.ideaSource("rule:madr-options@1") == "Options of a decision record")
        #expect(KnowledgeText.ideaSource("rule:todo-comment@2") == "TODO comment in code")
        #expect(KnowledgeText.ideaSource("ai:ideas.extract@3") == "Suggested by on-device AI")
        #expect(KnowledgeText.ideaSource("rule:something-new@1") == "Found automatically")
        #expect(KnowledgeText.ideaSource("agent") == "Registered by an AI assistant")
    }

    @Test("the reader request needs a document and a path, and marks the source line")
    func openRequest() {
        #expect(knowledgeOpenRequest(repoID: "r", docUID: nil, path: "a.md", line: 3) == nil)
        #expect(knowledgeOpenRequest(repoID: "r", docUID: "d", path: "", line: 3) == nil)
        let request = knowledgeOpenRequest(repoID: "r", docUID: "d", path: "a.md", line: 7)
        #expect(request?.docUID == "d")
        #expect(request?.evidence?.lineStart == 7)
    }
}

@MainActor
@Suite("Knowledge detail model")
struct KnowledgeDetailModelTests {
    @Test("show reads the key and a newer show replaces the phase")
    func shows() async {
        let model = KnowledgeDetailModel<String> { key in "detail of \(key)" }
        await model.show("a")
        guard case let .ready(key, value) = model.phase else { Issue.record("not ready: \(model.phase)"); return }
        #expect(key == "a" && value == "detail of a")
        await model.show(nil)
        guard case .idle = model.phase else { Issue.record("not idle: \(model.phase)"); return }
    }

    @Test("a failure is kept for the key and does not throw")
    func fails() async {
        let failure = ShellError(plumbCode: .notFound, messageKey: "error.not_found", retryable: false)
        let model = KnowledgeDetailModel<String> { _ in throw failure }
        await model.show("gone")
        guard case let .failed(key, error) = model.phase else { Issue.record("not failed: \(model.phase)"); return }
        #expect(key == "gone" && error == failure)
    }

    @Test("a cancelled read leaves the phase to the newer one")
    func cancelled() async {
        let model = KnowledgeDetailModel<String> { key in
            if key == "slow" { try await Task.sleep(for: .seconds(30)) }
            return key
        }
        let slow = Task { await model.show("slow") }
        _ = await eventually { if case .loading = model.phase { true } else { false } }
        slow.cancel()
        await slow.value
        await model.show("fast")
        guard case let .ready(key, _) = model.phase else { Issue.record("not ready: \(model.phase)"); return }
        #expect(key == "fast")
    }

    @Test("the detail fetchers ask the backend for the key in the scope")
    func fetchers() async {
        let backend = LibraryTestBackend()
        let fetch = KnowledgeFetch.decisionDetail(scope: LibraryFixtures.scope, backend: backend)
        await #expect(throws: ShellError.self) { _ = try await fetch("adr:1") }
    }
}

@MainActor
@Suite("Knowledge list model, designed screens")
struct KnowledgeAutoLoadTests {
    private final class Pages: Sendable {
        private let log = Mutex<[String?]>([])
        var cursors: [String?] { log.withLock { $0 } }

        var fetch: KnowledgeListModel<DecisionRow>.Fetch {
            { [self] cursor in
                log.withLock { $0.append(cursor) }
                switch cursor {
                case nil: return ListPage(rows: [decision("a")], next: "2")
                case "2": return ListPage(rows: [decision("b")], next: "3")
                default: return ListPage(rows: [decision("c")], next: "4")
                }
            }
        }
    }

    @Test("the model reads on by itself up to its limit, and Load more reads the rest")
    func autoLoads() async {
        let pages = Pages()
        let model = KnowledgeListModel(repoID: "r", backend: LibraryTestBackend(), retryClock: ImmediateClock(), autoLoadLimit: 2, fetch: pages.fetch)
        model.start()
        #expect(await eventually { model.phase == .ready && model.entries.count == 2 })
        #expect(pages.cursors == [nil, "2"])
        #expect(model.hasMore)
        #expect(model.reloads == 1)
        await model.loadMore()
        #expect(model.entries.map(\.row.key) == ["a", "b", "c"])
        model.stop()
    }
}

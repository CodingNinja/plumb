import Foundation
import Observation
import PlumbClient

/// What one agent loads at a folder: the stack it reads, with the sizes and the trouble in its files.
struct AgentLoad: Identifiable, Hashable, Sendable {
    /// The list entry id of the stack row.
    let id: Int
    var listID: String { "stack-\(id)" }
    let agent: String
    let row: StackRow
    /// The folder the files really come from when the chosen folder has none of its own (the agent reads its parent's).
    let inheritedFrom: String?
    var files: [String] { row.entries.map(\.path) }
    var imports: Int { row.entries.reduce(0) { $0 + $1.imports.count } }
    var brokenImports: Int { row.entries.reduce(0) { $0 + $1.brokenImports.count } }
    /// Problems Plumb checked whose file is one of these: what "needs a look" means everywhere on the page.
    var problems: Int
    /// Problems Plumb only suspects ("Possible") in these files: counted apart, never inside `problems`.
    var possible: Int = 0
}

/// How many problems need a look (Plumb checked them) and how many are only possible (Plumb suspects them). The one
/// definition every count on the Agents page uses, so the header, the list sections and the rows cannot disagree.
struct ProblemCounts: Equatable, Sendable {
    var checked = 0
    var possible = 0

    var isEmpty: Bool { checked == 0 && possible == 0 }

    /// "Needs a look" is only a finding Plumb checked directly (or the person confirmed). A suspected one is "possible";
    /// anything settled (dismissed, history, fixed, ...) is neither.
    nonisolated static func isChecked(_ row: FindingRow) -> Bool { row.state == .confirmed }
    nonisolated static func isPossible(_ row: FindingRow) -> Bool { row.state == .suspected }

    nonisolated init(checked: Int = 0, possible: Int = 0) {
        self.checked = checked
        self.possible = possible
    }

    nonisolated init(_ rows: some Sequence<FindingRow>) {
        for row in rows {
            if Self.isChecked(row) { checked += 1 } else if Self.isPossible(row) { possible += 1 }
        }
    }
}

/// One thing the list of Agent Context can have selected.
enum AgentContextItem: Hashable, Sendable {
    case stack(Int)
    case directive(Int)
    case problem(String)
}

/// The model of the Agent Context screen (APP_DESIGN 4.5.10): what each agent loads for a folder (`stacks.list`), the
/// problems in the agent files (`findings.list` narrowed to the instructions and agent categories), and the rules the
/// files give (`directives.list`) with the Must, Must not and Prefer filter. Filtering and joining happen here, once per
/// change, and are cached for the view.
@MainActor
@Observable
final class AgentContextModel {
    let stacks: KnowledgeListModel<StackRow>
    let directives: KnowledgeListModel<DirectiveRow>
    let problems: FindingsModel
    let documentOpening: DocumentOpening?
    let repoID: String

    var modality: ModalityFilter = .all
    /// Which lens of the Agents page is open: what the agents read, their rules, or their sessions. The page keeps the
    /// person's choice until the route itself changes (`ShellWindowRoot` gives each route its own model).
    var lens: AgentsLens = .reads {
        didSet {
            guard lens != oldValue else { return }
            // What was selected belongs to the other lens, so its page would be about something not in this list.
            selected = nil
        }
    }
    /// What the search field says (b2-34): narrows what each agent loads, the problems and the rules to those that match
    /// every word. The problems list is the Findings model, which does the same for its own rows.
    var search = "" {
        didSet {
            guard search != oldValue else { return }
            problems.searchText = search
        }
    }
    /// The folder "what each agent loads" is for; nil is the repository root.
    var folder: String?
    var selected: AgentContextItem? {
        didSet {
            guard selected != oldValue else { return }
            if case let .problem(id) = selected { problems.selection = [id] } else if !problems.selection.isEmpty { problems.selection = [] }
        }
    }

    @ObservationIgnored private var loadsCache: (key: LoadsKey, value: [AgentLoad])?
    @ObservationIgnored private var directivesCache: (key: DirectivesKey, value: [ListEntry<DirectiveRow>])?
    @ObservationIgnored private var foldersCache: (key: Int, value: [String])?
    @ObservationIgnored private var countsCache: (key: Int, value: [ModalityFilter: Int])?

    private struct LoadsKey: Equatable { var stacks: Int, reloads: Int, folder: String, problems: Int, rows: Int, search: String }
    private struct DirectivesKey: Equatable { var count: Int, reloads: Int, modality: ModalityFilter, search: String }

    init(scope: Scope, environment: ShellEnvironment) {
        let backend = environment.backend
        repoID = scope.repoID
        documentOpening = environment.documentOpening
        stacks = KnowledgeListModel(
            repoID: scope.repoID, backend: backend, autoLoadLimit: KnowledgeFetch.designedAutoLoad
        ) { cursor in
            let page = try await backend.stacksList(StacksListParams(scope: scope, cursor: cursor, limit: KnowledgeFetch.designedPageLimit))
            return ListPage(rows: page.stacks, next: page.nextCursor)
        }
        directives = KnowledgeListModel(
            repoID: scope.repoID, backend: backend, autoLoadLimit: KnowledgeFetch.designedAutoLoad
        ) { cursor in
            let page = try await backend.directivesList(DirectivesListParams(scope: scope, cursor: cursor, limit: KnowledgeFetch.designedPageLimit))
            return ListPage(rows: page.directives, next: page.nextCursor)
        }
        problems = FindingsModel(mode: .agentContext, scope: scope, environment: environment)
    }

    func start() {
        stacks.start()
        directives.start()
        problems.start()
    }

    func stop() {
        stacks.stop()
        directives.stop()
        problems.stop()
    }

    // MARK: Phases

    enum Phase: Equatable {
        case loading
        case indexing(done: Int64, total: Int64)
        case failed(ShellError)
        case empty
        case ready
    }

    /// The screen's state: the first thing that is not ready decides. No agent file at all is its own state.
    var phase: Phase {
        if case let .indexing(done, total) = problems.feed.phase { return .indexing(done: done, total: total) }
        if case let .failed(error) = stacks.phase { return .failed(error) }
        if case let .failed(error) = directives.phase { return .failed(error) }
        if stacks.phase == .loading || directives.phase == .loading { return .loading }
        if stacks.entries.isEmpty, directives.entries.isEmpty, problems.visibleCount == 0 { return .empty }
        return .ready
    }

    // MARK: Folders

    /// Folders that have stacks of their own, the root first; the picker shows only when there is a choice.
    var folders: [String] {
        let key = stacks.entries.count &* 31 &+ stacks.reloads
        if let cache = foldersCache, cache.key == key { return cache.value }
        let all = Set(stacks.entries.map { Self.normalised($0.row.directory) })
        let value = all.sorted { a, b in
            if a.isEmpty != b.isEmpty { return a.isEmpty }
            return a.localizedStandardCompare(b) == .orderedAscending
        }
        foldersCache = (key, value)
        return value
    }

    private static func normalised(_ directory: String) -> String { directory == "." ? "" : directory }

    // MARK: What each agent loads

    /// For each agent, the stack it reads at `folder`: the folder's own, or the nearest parent's.
    var loads: [AgentLoad] {
        let chosen = Self.normalised(folder ?? "")
        let key = LoadsKey(stacks: stacks.entries.count, reloads: stacks.reloads, folder: chosen, problems: problems.feed.revision, rows: problems.feed.rows.count, search: search)
        if let cache = loadsCache, cache.key == key { return cache.value }
        // The same rows the list shows (agent files only), counted by the same definition as the header and the sections.
        var rowsByPath: [String: [FindingRow]] = [:]
        for row in problems.feed.rows where FindingsModel.agentCategories.contains(row.category) {
            if let path = row.subject?.path { rowsByPath[path, default: []].append(row) }
        }
        var best: [String: ListEntry<StackRow>] = [:]
        for entry in stacks.entries {
            let directory = Self.normalised(entry.row.directory)
            guard directory.isEmpty || chosen == directory || chosen.hasPrefix(directory + "/") else { continue }
            if let current = best[entry.row.agent], Self.normalised(current.row.directory).count >= directory.count { continue }
            best[entry.row.agent] = entry
        }
        let query = SearchQuery(search)
        let value = best.values.sorted { $0.id < $1.id }.filter { query.matches([Optional($0.row.agent)] + $0.row.entries.map { Optional($0.path) }) }.map { entry in
            let directory = Self.normalised(entry.row.directory)
            let counts = ProblemCounts(entry.row.entries.flatMap { rowsByPath[$0.path] ?? [] })
            return AgentLoad(
                id: entry.id, agent: entry.row.agent, row: entry.row, inheritedFrom: directory == chosen ? nil : directory,
                problems: counts.checked, possible: counts.possible
            )
        }
        loadsCache = (key, value)
        return value
    }

    func load(_ id: Int) -> AgentLoad? { loads.first { $0.id == id } }

    // MARK: Directives

    var shownDirectives: [ListEntry<DirectiveRow>] {
        let key = DirectivesKey(count: directives.entries.count, reloads: directives.reloads, modality: modality, search: search)
        if let cache = directivesCache, cache.key == key { return cache.value }
        let query = SearchQuery(search)
        let value = directives.entries.filter { modality.includes($0.row.modality) && query.matches(Self.fields($0.row)) }
        directivesCache = (key, value)
        return value
    }

    /// What the search reads of a rule: its words, the file it comes from, what it is about and the agents it is for.
    nonisolated static func fields(_ row: DirectiveRow) -> [String?] {
        [row.text, row.sourcePath, row.subject, row.scopeGlob] + row.agents.map { Optional($0) }
    }

    /// A search matched nothing in the lens's lists.
    var searchFoundNothing: Bool {
        guard !search.isEmpty else { return false }
        switch lens {
        case .reads: return loads.isEmpty && problems.visibleCount == 0
        case .rules: return shownDirectives.isEmpty && modality == .all
        case .sessions: return false
        }
    }

    // MARK: Lens header

    /// How many each lens holds, read by VoiceOver on the capsule. The sessions list is not built, so it has no count.
    func lensCount(_ lens: AgentsLens) -> Int? {
        switch lens {
        case .reads: phase == .ready ? loads.count : nil
        case .rules: phase == .ready ? directives.entries.count : nil
        case .sessions: nil
        }
    }

    /// The listed problems counted once, by the one definition: the header, both list sections and their headings read this.
    var problemCounts: ProblemCounts { ProblemCounts(problems.rows) }

    /// The listed problems Plumb checked directly (or the person confirmed): the ones that "need a look".
    var confirmedProblemCount: Int { problemCounts.checked }

    /// The listed problems Plumb only suspects ("Possible"): still listed, counted apart everywhere.
    var possibleProblemCount: Int { problemCounts.possible }

    /// The listed problems that need a look, in list order (the "Needs a look" section).
    var checkedProblemRows: [FindingRow] { problems.rows.filter(ProblemCounts.isChecked) }

    /// The listed problems Plumb only suspects, in list order (the "Possible" section).
    var possibleProblemRows: [FindingRow] { problems.rows.filter(ProblemCounts.isPossible) }

    /// The line under the title: one count in plain words ("Instruction files for 2 AI agents · 1 needs a look").
    var subtitle: String {
        if lens != .sessions {
            // No count is claimed while Plumb is still reading or could not read: "none found" would be untrue.
            switch phase {
            case .indexing: return AgentWords.string("agents.subtitle.reading")
            case .empty where problems.feed.stillChecking: return AgentWords.string("agents.subtitle.reading")
            case .loading, .failed: return ""
            case .empty, .ready: break
            }
        }
        switch lens {
        case .reads:
            let reads = loads.isEmpty
                ? AgentWords.string("agents.subtitle.reads.none")
                : String(localized: ShellText.agentContext("agents.subtitle.reads \(loads.count)"))
            // Only what Plumb checked is "need a look"; guesses are counted apart so they cannot inflate it.
            var line = reads
            let (checked, possible) = (problemCounts.checked, problemCounts.possible)
            if checked > 0 {
                line = String(localized: ShellText.agentContext("agents.subtitle.join \(line) \(String(localized: HealthWords.count(checked)))"))
            }
            if possible > 0 {
                line = String(localized: ShellText.agentContext("agents.subtitle.join \(line) \(AgentWords.possibleCount(possible))"))
            }
            return line
        case .rules:
            let n = directives.entries.count
            return n == 0 ? AgentWords.string("agents.subtitle.rules.none") : String(localized: ShellText.agentContext("agents.subtitle.rules \(n)"))
        case .sessions:
            return AgentWords.string("agents.subtitle.sessions")
        }
    }

    /// "Copy for an AI Agent": what each agent reads here (for the chosen folder) and every rule, as pasteable text.
    var briefText: String {
        AgentsBrief.make(loads: loads, rules: directives.entries.map(\.row))
    }

    func clearSearch() { search = "" }

    func directive(_ id: Int) -> DirectiveRow? { directives.entries.first { $0.id == id }?.row }

    /// How many rules each filter holds, for the segmented control's labels (counted once per change of the list).
    var modalityCounts: [ModalityFilter: Int] {
        let key = directives.entries.count &* 31 &+ directives.reloads
        if let cache = countsCache, cache.key == key { return cache.value }
        let value = Dictionary(uniqueKeysWithValues: ModalityFilter.allCases.map { filter in
            (filter, directives.entries.filter { filter.includes($0.row.modality) }.count)
        })
        countsCache = (key, value)
        return value
    }

    func count(_ filter: ModalityFilter) -> Int { modalityCounts[filter] ?? 0 }

    func openRequest(path: String, docUID: String, line: Int64?) -> DocumentOpening.Request? {
        knowledgeOpenRequest(repoID: repoID, docUID: docUID, path: path, line: line)
    }

    /// The starter file the empty state offers (clipboard only, APP_DESIGN 12.9).
    static var starterSnippet: String { AgentWords.string("agentContext.starter.text") }
}

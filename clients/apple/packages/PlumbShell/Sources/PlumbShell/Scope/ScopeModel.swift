import Foundation
import Observation
import PlumbClient

/// The Scope pill's model for one window (APP_DESIGN §4.2, §4.5.14): the repository's scopes from `scopes.list`
/// (paged by cursor, filtered by name or commit prefix), the current scope, the default branch, the working tree's
/// uncommitted count, and the "Not yet in main" deltas on each row. Choosing a row sets the window's scope; every
/// scope-aware model (the sidebar, later Today, Findings and Documents) reads `WindowModel.scope` and resubscribes.
@Observable @MainActor
public final class ScopeModel {
    /// `scopes.list` for one page; the backend adds the page limit itself (S10).
    public typealias Fetch = @Sendable (ScopesListParams) async throws -> ScopesListResult
    /// `scopes.index`: reads a branch or copy the repository's settings left out.
    public typealias IndexNow = @Sendable (ScopesIndexParams) async throws -> ScopeIndexResult

    public let window: WindowModel

    /// Rows of the pages loaded so far, in the order the backend sent them.
    public private(set) var rows: [ScopeRow] = []
    public private(set) var defaultBranch: String?
    /// Uncommitted changes in the main checkout.
    public private(set) var workingTreeDirty = 0
    /// The scope the backend resolved for the window; nil until the first page.
    public private(set) var current: Scope?
    /// The branch the main checkout has checked out when it is not the default branch; the service names it in `current`.
    public var checkedOutBranch: String? {
        guard let current, current.kind == .workingTree, let name = current.name, !name.isEmpty else { return nil }
        return name
    }
    /// The picker model shares the window but must not move it.
    @ObservationIgnored private var isWindowModel = true
    public private(set) var hasMore = false
    public private(set) var isLoading = false
    public private(set) var error: ShellError?
    /// The picker's filter text; changing it with `search(_:)` reloads from the first page.
    public private(set) var query = ""
    /// True while the "Pick a commit or tag…" sheet (or ⇧⌘B) shows the picker.
    public var isPickerPresented = false
    /// The repository's display name for the pill label; the view sets it from the sidebar's repository list.
    public var repoName: String?

    /// How many pages `reload()` follows. The toolbar menu follows many, so it lists every branch, worktree and tag a
    /// repository normally has; the picker (a model of its own, so its filter never touches the menu) follows one and
    /// pages on scroll. The menu's cap is `menuPageCap`.
    @ObservationIgnored private let pageCap: Int
    @ObservationIgnored private let fetch: Fetch
    @ObservationIgnored private let indexNow: IndexNow?
    /// Branches and copies the person asked Plumb to read, until the list shows them as read.
    public private(set) var reading: Set<Scope> = []
    /// Set when a request to read a branch or copy failed; the menu says so, in plain words.
    public private(set) var readError: String?
    @ObservationIgnored private var watchTask: Task<Void, Never>?
    @ObservationIgnored private var cursor: String?
    @ObservationIgnored private var generation = 0
    @ObservationIgnored private var loadedRepo: String?

    public init(window: WindowModel, pageCap: Int = 1, fetch: @escaping Fetch, indexNow: IndexNow? = nil) {
        self.window = window
        self.pageCap = max(1, pageCap)
        self.fetch = fetch
        self.indexNow = indexNow
    }

    /// The model of the toolbar menu: it follows up to `menuPageCap` pages, so the menu is the whole list.
    public convenience init(window: WindowModel, backend: any ShellBackend) {
        let fetch: Fetch = { params in try await backend.scopesList(params) }
        var index: IndexNow?
        if let indexer = backend as? any ScopeIndexing {
            index = { params in try await indexer.scopesIndex(params) }
        }
        self.init(window: window, pageCap: Self.menuPageCap, fetch: fetch, indexNow: index)
    }

    /// The most pages the menu loads; beyond them the menu says so and the picker (search) finds the rest.
    public static let menuPageCap = 8

    /// A model for the "Pick a commit or tag…" sheet: its own rows, filter and paging, so typing there never filters or
    /// reloads the menu behind it (SCP-04).
    public func makePickerModel() -> ScopeModel {
        let picker = ScopeModel(window: window, pageCap: 1, fetch: fetch, indexNow: indexNow)
        picker.isWindowModel = false
        return picker
    }

    /// True when the menu stopped at its page cap with more scopes still on the server: the menu says so.
    public var isTruncated: Bool { hasMore && pageCap > 1 }

    // MARK: Loading

    /// Loads the first page for the window's repository (and the current query). Does nothing in "All
    /// repositories", which always reads the default branches. A newer call supersedes an older one in flight.
    public func reload() async {
        generation += 1
        let mine = generation
        guard let repoID = window.repo.repoID else {
            clear()
            return
        }
        if loadedRepo != repoID { clear() }
        loadedRepo = repoID
        cursor = nil
        await load(repoID: repoID, generation: mine, append: false)
        var pages = 1
        while pages < pageCap, hasMore, error == nil, mine == generation, let next = cursor {
            await load(repoID: repoID, generation: mine, append: true, cursor: next)
            pages += 1
        }
    }

    /// Loads the next page, when there is one.
    public func loadMore() async {
        guard hasMore, !isLoading, let repoID = window.repo.repoID, let cursor else { return }
        generation += 1
        let mine = generation
        await load(repoID: repoID, generation: mine, append: true, cursor: cursor)
    }

    /// Filters the picker by name or commit prefix and reloads the first page.
    public func search(_ text: String) async {
        query = text
        await reload()
    }

    private func load(repoID: String, generation mine: Int, append: Bool, cursor: String? = nil) async {
        isLoading = true
        let trimmed = query.trimmingCharacters(in: .whitespaces)
        let params = ScopesListParams(repoID: repoID, query: trimmed.isEmpty ? nil : trimmed, cursor: cursor)
        do {
            let result = try await fetch(params)
            guard mine == generation else { return }
            if append {
                // A repeated row (the repository moved between pages) keeps its first place.
                let known = Set(rows.map(\.scope))
                rows += result.scopes.filter { !known.contains($0.scope) }
            } else {
                rows = result.scopes
            }
            current = result.current
            if isWindowModel, result.current.kind == .workingTree, result.current.name != nil { window.adoptCheckedOut() }
            defaultBranch = result.defaultBranch
            workingTreeDirty = Int(result.workingTreeDirty)
            self.cursor = result.nextCursor
            hasMore = result.nextCursor != nil
            error = nil
        } catch {
            guard mine == generation else { return }
            self.error = error as? ShellError ?? ShellError(client: error)
        }
        isLoading = false
    }

    private func clear() {
        rows = []
        current = nil
        defaultBranch = nil
        workingTreeDirty = 0
        cursor = nil
        hasMore = false
        isLoading = false
        error = nil
    }

    // MARK: Sections

    /// Worktrees, agent-owned first (a stable order otherwise).
    public var worktrees: [ScopeRow] {
        let all = rows.filter { $0.scope.kind == .worktree && !Self.isMerged($0) && !Self.isNotIndexed($0) }
        return all.filter { $0.agent != nil } + all.filter { $0.agent == nil }
    }

    /// Merged, clean worktrees: the index skips them (nothing new), so they are listed, greyed and not selectable, in a
    /// section of their own after the live ones.
    public var mergedWorktrees: [ScopeRow] {
        rows.filter(Self.isMerged)
    }

    /// With more merged worktrees than this the menu folds them into one submenu (a long flat list buries the live
    /// rows); at most `mergedMenuLimit` of them are listed there, the picker has them all.
    public static let mergedInlineLimit = 5
    public static let mergedMenuLimit = 25

    /// True for a row the backend marks "merged": a worktree with nothing new in it.
    public static func isMerged(_ row: ScopeRow) -> Bool {
        row.state == .merged
    }

    /// True for a row the repository's settings leave out: Plumb has not read it yet.
    public static func isNotIndexed(_ row: ScopeRow) -> Bool {
        row.state == .notIndexed
    }

    /// Branches and copies Plumb has not read, listed after the others.
    public var notIndexedRows: [ScopeRow] {
        rows.filter(Self.isNotIndexed)
    }

    /// True while Plumb reads this row (the person asked, or the backend says so).
    public func isReading(_ row: ScopeRow) -> Bool {
        reading.contains(row.scope) || Self.isIndexing(row)
    }

    /// True when "Read Now" is offered: not read yet, the settings allow reading it on demand, and not already being read.
    public func canIndexNow(_ row: ScopeRow) -> Bool {
        Self.isNotIndexed(row) && row.indexable == true && !isReading(row) && indexNow != nil
    }

    /// "Index Now": asks the daemon to read the branch or copy at once, then watches the list until it is read.
    public func indexNow(_ row: ScopeRow) {
        guard canIndexNow(row), let indexNow, let repoID = window.repo.repoID else { return }
        reading.insert(row.scope)
        readError = nil
        let params = ScopesIndexParams(scope: row.scope, meta: WriteMetaFactory().newWrite(repoID: repoID))
        Task { [weak self] in
            do {
                _ = try await indexNow(params)
                await self?.reload()
                self?.watchReading()
            } catch {
                guard let self else { return }
                self.reading.remove(row.scope)
                self.readError = String(localized: ShellText.scope("scope.row.read_failed \(row.label)"))
            }
        }
    }

    /// Re-reads the list every few seconds (at most a few minutes) until every branch the person asked for is read.
    private func watchReading() {
        guard watchTask == nil else { return }
        watchTask = Task { [weak self] in
            var tries = 0
            while tries < 60, !Task.isCancelled {
                try? await Task.sleep(for: .seconds(3))
                guard let self, !self.reading.isEmpty else { break }
                await self.reload()
                self.reading = self.reading.filter { scope in self.rows.contains { $0.scope == scope && Self.isNotIndexed($0) || $0.scope == scope && Self.isIndexing($0) } }
                tries += 1
            }
            self?.reading = []
            self?.watchTask = nil
        }
    }

    /// True for a row the backend marks "indexing": a branch or worktree indexed in the background, whose findings and
    /// Today are not there yet. It stays selectable: picking it makes the service index it next.
    public static func isIndexing(_ row: ScopeRow) -> Bool {
        row.state == .indexing
    }

    /// The default branch first, then the tracked branches (and a working-tree row, if the backend lists one).
    public var branches: [ScopeRow] {
        let all = rows.filter { !Self.isNotIndexed($0) }.filter { $0.scope.kind == .default || $0.scope.kind == .branch || $0.scope.kind == .workingTree }
        return all.filter { $0.scope.kind == .default } + all.filter { $0.scope.kind != .default }
    }

    /// Tags and commits; empty (and hidden by the view) when the repository has none.
    public var tags: [ScopeRow] {
        rows.filter { $0.scope.kind == .commit }
    }

    // MARK: Choosing

    /// The row the window's scope names, when loaded.
    public func isCurrent(_ row: ScopeRow) -> Bool {
        ScopeSelection(row.scope) == window.scope
    }

    /// Switches the window to a row's scope and closes the picker. A scope this client cannot represent is ignored, and
    /// so is a merged worktree (it has nothing of its own to show: its documents are the default branch's).
    public func select(_ row: ScopeRow) {
        if Self.isNotIndexed(row) {
            // Choosing a branch or copy Plumb has not read starts reading it; the scope switches once it is read.
            indexNow(row)
            return
        }
        guard !Self.isMerged(row), let selection = ScopeSelection(row.scope) else { return }
        window.setScope(selection)
        closePicker()
    }

    /// Switches the window back to the default branch.
    public func selectDefault() {
        window.setScope(.defaultBranch)
        closePicker()
    }

    /// The hook ⇧⌘B binds (m7a-12): shows the picker over every branch, worktree and tag.
    public func open() {
        guard !window.isAllRepositories else { return }
        isPickerPresented = true
    }

    /// Esc or Cancel: closes the picker and drops its filter.
    public func closePicker() {
        isPickerPresented = false
        if !query.isEmpty {
            query = ""
            Task { [weak self] in await self?.reload() }
        }
    }

    // MARK: Derived

    /// A commit or tag scope is a read-only past snapshot.
    public var isPast: Bool {
        if case .commit = window.scope { return !window.isAllRepositories }
        return false
    }

    /// A non-default scope tints the sidebar header (8% accent) and shows the branch glyph and name (§4.2).
    public var isNonDefault: Bool {
        !window.isAllRepositories && !window.scope.isDefault
    }

    /// The scope's name for the pill: the default branch's name, the branch, worktree or tag, "Working tree", or a
    /// short commit id.
    public var scopeName: String {
        switch window.scope {
        case .defaultBranch: defaultBranch ?? current?.name ?? ""
        case .workingTree:
            if let branch = checkedOutBranch {
                String(localized: ShellText.scope("scope.checked_out_branch \(branch)"))
            } else {
                String(localized: ShellText.scope("scope.working_tree"))
            }
        case let .branch(name), let .worktree(name): name
        case let .commit(id, tag): tag ?? String(id.prefix(7))
        }
    }

    /// True when the uncommitted count belongs in the pill: the main checkout's scopes.
    public var showsUncommitted: Bool {
        switch window.scope {
        case .defaultBranch, .workingTree: true
        default: false
        }
    }

    /// The pill's visible label, `main · 3 uncommitted`: the scope's name and, in the main checkout, what is not
    /// committed yet. The repository is named in the sidebar, so it is not repeated here; no glyphs sit in the text.
    public var pillTitle: String {
        guard showsUncommitted, workingTreeDirty > 0 else { return scopeName }
        let dirty = String(localized: ShellText.scope("scope.pill.uncommitted \(workingTreeDirty)"))
        return String(localized: ShellText.scope("scope.pill.title \(scopeName) \(dirty)"))
    }

    /// What VoiceOver calls the pill: a pop-up button named for what it chooses.
    public var pillAccessibilityLabel: String {
        String(localized: ShellText.scope("scope.pill.a11y_label"))
    }

    /// What VoiceOver reads as the pill's value: the scope and, in the main checkout, its uncommitted changes.
    public var pillAccessibilityValue: String {
        guard showsUncommitted, workingTreeDirty > 0 else { return scopeName }
        let dirty = String(localized: ShellText.scope("scope.pill.uncommitted_a11y \(workingTreeDirty)"))
        return String(localized: ShellText.scope("scope.pill.a11y \(scopeName) \(dirty)"))
    }

    /// The pill's tooltip: what it shows and what it does.
    public var pillHelp: String {
        if showsUncommitted, workingTreeDirty > 0 {
            return String(localized: ShellText.scope("scope.pill.help_dirty \(scopeName)"))
        }
        return String(localized: ShellText.scope("scope.pill.help \(scopeName)"))
    }

    /// "+2 docs · 1 conflict" for a row's deltas; nil when the row has none (default branch, tags, or all zero).
    public static func notInMainText(_ delta: NotInMain?) -> String? {
        guard let delta else { return nil }
        let docs = Int(delta.docs), conflicts = Int(delta.conflicts)
        let docsText = docs > 0 ? String(localized: ShellText.scope("scope.not_in_main.docs \(docs)")) : nil
        let conflictsText = conflicts > 0 ? String(localized: ShellText.scope("scope.not_in_main.conflicts \(conflicts)")) : nil
        switch (docsText, conflictsText) {
        case let (docs?, conflicts?): return String(localized: ShellText.scope("scope.not_in_main.join \(docs) \(conflicts)"))
        case let (docs?, nil): return docs
        case let (nil, conflicts?): return conflicts
        case (nil, nil): return nil
        }
    }
}

extension ShellText {
    /// The table of `Resources/Scope.xcstrings`.
    static let scopeTable = "Scope"

    static func scope(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: scopeTable)
    }
}

extension ScopeModel {
    /// One menu or picker row: the label, the agent badge when an agent owns it, and "+2 docs · 1 conflict".
    public static func rowTitle(_ row: ScopeRow) -> String {
        var parts = [row.label]
        if let agent = row.agent { parts.append(agent) }
        if isMerged(row) {
            parts.append(String(localized: ShellText.scope("scope.row.merged")))
        } else if let delta = notInMainText(row.notInMain) {
            parts.append(delta)
        }
        if isIndexing(row) {
            parts.append(String(localized: ShellText.scope("scope.row.indexing")))
        } else if isNotIndexed(row) {
            parts.append(String(localized: ShellText.scope(row.indexable == true ? "scope.row.not_read" : "scope.row.not_read_off")))
        }
        return parts.dropFirst().reduce(row.label) { String(localized: ShellText.scope("scope.not_in_main.join \($0) \($1)")) }
    }
}

/// A backend that can read a branch or copy on demand (`scopes.index`).
public protocol ScopeIndexing: Sendable {
    func scopesIndex(_ params: ScopesIndexParams) async throws -> ScopeIndexResult
}

extension PlumbClientShellBackend: ScopeIndexing {
    public func scopesIndex(_ params: ScopesIndexParams) async throws -> ScopeIndexResult {
        do {
            return try await client.api.scopesIndex(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch let error as ShellError {
            throw error
        } catch {
            throw ShellError(client: error)
        }
    }
}

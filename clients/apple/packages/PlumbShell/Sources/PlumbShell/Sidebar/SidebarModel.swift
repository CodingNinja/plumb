import Foundation
import Observation
import PlumbClient

/// The sidebar of one window (APP_DESIGN 4.4): the repository switcher rows, the nine rows with the counts of the
/// window's repository and scope, the index footer and the live marker. It subscribes `repos`, `repos.summary` for
/// (repository, scope) and resubscribes when either changes, `index.progress` and `agents.activity`; selection is
/// `WindowModel.destination`. A model only reads: the sidebar never writes.
@Observable @MainActor
public final class SidebarModel {
    public let window: WindowModel
    public let connection: ConnectionModel
    public var lens: LensDefinition
    /// The word register of the chosen profile (pp-07): row names, the window title, the breadcrumb and the spoken
    /// labels all follow it. `SidebarView` keeps it in step with Settings, so the switch is immediate.
    public var register: WordRegister
    /// The indexing activity popover of this window (b2-22): opened from the footer and from Window > Indexing Activity.
    public let activity: IndexActivityModel

    public private(set) var repos: [RepoRow] = []
    /// The summary of the window's (repository, scope); nil in "All repositories" and until the first snapshot.
    public private(set) var summary: ReposSummary?
    /// Index runs in progress, by repository; meaningful once `progressLoaded`.
    public private(set) var running: [String: IndexProgress] = [:]
    public private(set) var progressLoaded = false
    /// Live agent sessions by session id; nil until the first `agents.activity` snapshot.
    public private(set) var sessions: [String: AgentSession]?

    @ObservationIgnored private let backend: any ShellBackend
    @ObservationIgnored private let scopeFor: @Sendable (String, ScopeSelection) -> Scope
    @ObservationIgnored private var tasks: [Task<Void, Never>] = []
    @ObservationIgnored private var summaryTask: Task<Void, Never>?
    /// Watches the profile preference, so a change in Settings reaches every window at once, with the sidebar shown
    /// or hidden (the window title and breadcrumb read `register` too).
    @ObservationIgnored private var profileObserver: (any NSObjectProtocol)?

    /// `scopeFor` builds the wire scope of a (repository, scope selection) pair; the default is
    /// `ScopeSelection.scope(repoID:)`. `activity` is the indexing activity popover model; the default asks `backend`
    /// when it can answer `index.activity`.
    public init(
        window: WindowModel,
        backend: any ShellBackend,
        connection: ConnectionModel = ConnectionModel(),
        lens: LensDefinition = LensCatalog.build,
        register: WordRegister = ProfileDefaults.wordRegister(),
        scopeFor: @escaping @Sendable (String, ScopeSelection) -> Scope = { $1.scope(repoID: $0) },
        activity: IndexActivityModel? = nil
    ) {
        self.window = window
        self.backend = backend
        self.connection = connection
        self.lens = lens
        self.register = register
        self.scopeFor = scopeFor
        self.activity = activity ?? IndexActivityModel(
            reader: backend as? any IndexActivityReading,
            focusRepoID: { [window] in window.repo.repoID },
            isOffline: { [connection] in connection.isOffline }
        )
        profileObserver = NotificationCenter.default.addObserver(
            forName: UserDefaults.didChangeNotification, object: nil, queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated { self?.syncRegister() }
        }
    }

    /// Takes the word register of the profile now stored (cheap; only a real change touches the observable).
    private func syncRegister() {
        let stored = ProfileDefaults.wordRegister()
        if stored != register { register = stored }
    }

    isolated deinit {
        if let profileObserver { NotificationCenter.default.removeObserver(profileObserver) }
        tasks.forEach { $0.cancel() }
        summaryTask?.cancel()
    }

    // MARK: Lifecycle

    /// Starts every subscription. Calling it again restarts them.
    public func start() {
        stop()
        tasks = [
            Task { [weak self] in await self?.runRepos() },
            Task { [weak self] in await self?.runIndexProgress() },
            Task { [weak self] in await self?.runAgents() },
            Task { [weak self] in await self?.followWindow() },
        ]
    }

    public func stop() {
        tasks.forEach { $0.cancel() }
        tasks = []
        summaryTask?.cancel()
        summaryTask = nil
    }

    // MARK: Derived: selection and header

    /// The row the sidebar highlights.
    public var selection: SidebarDestination {
        // Agent Context is a lens of the one Agents page (decisions/pp-12-agents.md): an old route highlights that row.
        window.destination == .agentContext ? .agents : window.destination
    }

    public func select(_ destination: SidebarDestination) {
        window.show(destination)
    }

    public func selectRepo(_ selection: RepoSelection) {
        window.select(selection)
    }

    /// The repository (or "All repositories") the window shows, for the switcher's check mark.
    public var repoSelection: RepoSelection { window.repo }

    /// What "Add a Repository…" in the switcher does. The Add Repository flow (qa-12) sets it where the model is built,
    /// to run the File > Add Repository… command; until then the item is dimmed (it has nothing to open).
    public var addRepositoryAction: (@MainActor () -> Void)?

    /// Runs the Add Repository command; false when it is not wired yet.
    @discardableResult
    public func addRepository() -> Bool {
        guard let action = addRepositoryAction else { return false }
        action()
        return true
    }

    public var isAllRepositories: Bool { window.isAllRepositories }

    /// The repository the window shows; nil in "All repositories" or while the list has not arrived.
    public var currentRepo: RepoRow? {
        window.repo.repoID.flatMap { id in repos.first { $0.repoID == id } }
    }

    /// The switcher's rows.
    public var switcherRepos: [SidebarRepo] {
        repos.map(Self.repo)
    }

    /// True when the header carries the non-default scope tint, glyph and name (APP_DESIGN 4.2).
    public var isNonDefaultScope: Bool {
        !isAllRepositories && !window.scope.isDefault
    }

    /// The scope's name for the header: branch, worktree or tag name, "Working tree", or a short commit id.
    public var scopeName: String? {
        guard isNonDefaultScope else { return nil }
        switch window.scope {
        case .defaultBranch: return nil
        case .workingTree: return String(localized: ShellText.sidebar("sidebar.scope.working_tree"))
        case let .branch(name), let .worktree(name): return name
        case let .commit(id, tag): return tag ?? String(id.prefix(7))
        }
    }

    // MARK: Derived: rows

    /// Today's count: the current repository's items needing judgment, or every repository's in "All repositories".
    public var todayCount: Int {
        if isAllRepositories {
            return repos.reduce(0) { $0 + Self.int($1.needsYouCount) }
        }
        return summary.map { Self.int($0.counts.today) } ?? currentRepo.map { Self.int($0.needsYouCount) } ?? 0
    }

    /// True while the window's repository (or any repository, in "All repositories") has an index run in progress.
    /// A count of 0 read during a run may only mean "not counted yet", so it is not shown as a number.
    public var isIndexing: Bool {
        if progressLoaded { return !footerRuns.isEmpty }
        return summary?.index.activity == .indexing
    }

    /// Today's badge value: nil while the count is not computed (or a 0 read mid-index), so the row shows nothing
    /// rather than a wrong 0. Mail hides a zero unread count the same way.
    var todayBadge: Int? {
        if isAllRepositories {
            let rows = repos.filter { $0.notComputed?.contains("needs_you_count") != true }
            return Self.shown(Int64(rows.reduce(0) { $0 + Self.int($1.needsYouCount) }), computed: !rows.isEmpty, indexing: isIndexing)
        }
        if let summary, summary.counts.notComputed?.contains("today") != true {
            return Self.shown(summary.counts.today, computed: true, indexing: isIndexing)
        }
        guard let repo = currentRepo else { return nil }
        return Self.shown(repo.needsYouCount, computed: repo.notComputed?.contains("needs_you_count") != true, indexing: isIndexing)
    }

    /// The count of a summary member for a sidebar row: nil while no summary has arrived, while the daemon says the
    /// member is not computed yet (`not_computed`), and for a 0 read while the repository is indexing.
    private func shownCount(_ name: String, _ value: (SidebarCounts) -> Int64) -> Int? {
        guard let counts = summary?.counts else { return nil }
        return Self.shown(value(counts), computed: counts.notComputed?.contains(name) != true, indexing: isIndexing)
    }

    /// The row of `destination` with the counts of the current scope.
    public func row(for destination: SidebarDestination) -> SidebarRow {
        let title = self.title(of: destination)
        let name = String(localized: title)
        let accessory: SidebarAccessory
        let label: LocalizedStringResource
        var findingsExplanation: LocalizedStringResource?
        switch destination {
        case .today:
            if let n = todayBadge, n > 0 {
                accessory = .badge(n)
                label = ShellText.sidebar("sidebar.a11y.today \(n)")
            } else {
                (accessory, label) = (.none, title)
            }
        case .systems:
            (accessory, label) = Self.counted(name, shownCount("systems", \.systems))
        case .decisions:
            (accessory, label) = Self.counted(name, shownCount("decisions", \.decisions))
        case .ideas:
            (accessory, label) = Self.counted(name, shownCount("ideas", \.ideas))
        case .documents:
            (accessory, label) = Self.counted(name, shownCount("documents", \.documents))
        case .agentContext, .agents:
            // The one Agents row (agents and Agent Context were two). The warning glyph and the count of agent-file
            // findings show when something in the instruction files needs a look; else a live session shows its dot;
            // nothing to say, or not counted yet, shows no badge (APP_DESIGN 4.4, Mail's zero unread count).
            if let n = shownCount("agent_context", \.agentContext), n > 0 {
                accessory = .warning(n)
                label = ShellText.sidebar("sidebar.a11y.agents_needs \(name) \(String(localized: HealthWords.count(n)))")
            } else if agentsLive {
                accessory = .live
                label = ShellText.sidebar("sidebar.a11y.agents_live \(name)")
            } else {
                (accessory, label) = (.none, title)
            }
        case .timeline, .folder, .file, .repository:
            accessory = .none
            label = title
        case .findings(nil):
            // The same number as the Findings page and the window's count: every open finding (FindingsLens.openCounts,
            // decisions/fp-24c-findings-counts.md). The tooltip says how many of them need a look and how many are only possible.
            let possible = Int(summary?.counts.findingsPossible ?? 0)
            let total = shownCount("findings", \.findings)
            (accessory, label) = Self.counted(name, total)
            findingsExplanation = total.flatMap { FindingsLens.split(needsALook: max(0, $0 - possible), possible: possible) }
                .map { ShellText.sidebar("sidebar.count.findings_split \($0)") }
        case let .findings(filter?):
            let value: Int?
            switch filter {
            case .safeToArchive: value = shownCount("safe_to_archive", \.safeToArchive)
            case .conflicts: value = shownCount("conflicts", \.conflicts)
            case .agentFiles: value = shownCount("agent_files", \.agentFiles)
            case .heldByQuietStart: value = nil
            }
            (accessory, label) = Self.counted(name, value)
        }
        return SidebarRow(destination: destination, title: title, accessory: accessory, accessibilityLabel: label,
                          isAvailable: window.isAvailable(destination), shortcutNumber: lens.shortcutNumber(of: destination),
                          explanation: findingsExplanation ?? Self.explanation(of: destination, accessory: accessory))
    }

    /// What a neutral count counts, so the number never stands alone (a tooltip and the VoiceOver hint). Today and the
    /// agent-file warning already say what they count in their own labels.
    static func explanation(of destination: SidebarDestination, accessory: SidebarAccessory) -> LocalizedStringResource? {
        switch (destination, accessory) {
        case let (.systems, .count(n)): ShellText.sidebar("sidebar.count.systems \(n)")
        case let (.decisions, .count(n)): ShellText.sidebar("sidebar.count.decisions \(n)")
        case let (.ideas, .count(n)): ShellText.sidebar("sidebar.count.ideas \(n)")
        case let (.documents, .count(n)): ShellText.sidebar("sidebar.count.documents \(n)")
        case (_, .live): ShellText.sidebar("sidebar.count.live")
        default: nil
        }
    }

    /// The lens's rows without Agent Context: it is a lens of the Agents row now (decisions/pp-12-agents.md).
    private var visibleOrder: [SidebarDestination] { lens.visibleSidebarOrder.filter { $0 != .agentContext } }

    /// Today, above the sections, when the lens shows it.
    public var todayRow: SidebarRow? {
        visibleOrder.first == .today ? row(for: .today) : nil
    }

    /// Knowledge, Sources and Activity with the lens's rows in the lens's order; sections the lens empties are
    /// left out.
    public var groups: [SidebarGroup] {
        SidebarSection.allCases.compactMap { section in
            let rows = visibleOrder.filter { $0.section == section }.map(row(for:))
            return rows.isEmpty ? nil : SidebarGroup(section: section, rows: rows)
        }
    }

    /// True while a live agent session is in progress for the window's repository (or any repository).
    public var agentsLive: Bool {
        if let sessions {
            let repoID = window.repo.repoID
            return sessions.values.contains { $0.live && (repoID == nil || $0.repoID == repoID) }
        }
        return (summary?.counts.agentsLive ?? 0) > 0
    }

    // MARK: Derived: footer

    public var footer: SidebarFooter {
        if connection.isOffline {
            return .offline
        }
        if progressLoaded {
            if let indexing = SidebarFooter.forRuns(footerRuns) { return indexing }
        } else if let index = summary?.index, index.activity == .indexing {
            return SidebarFooter.forCount(done: index.done, total: index.total)
        }
        if let summary, summary.watchingPaused || summary.index.activity == .paused {
            return .watchingPaused
        }
        return .none
    }

    /// The runs the footer speaks for: the window's repository, or every running repository in All repositories.
    private var footerRuns: [IndexProgress] {
        window.repo.repoID.map { id in running[id].map { [$0] } ?? [] } ?? Array(running.values)
    }

    /// The plain-words phase under the footer's count ("Reading files"); nil when several runs are in different
    /// phases, or when the phase is only known from the summary.
    public var indexingPhaseWord: LocalizedStringResource? {
        progressLoaded ? SidebarFooter.phaseWord(runs: footerRuns) : nil
    }

    // MARK: Subscriptions

    private func runRepos() async {
        await consume(.repos) { model, snapshot in
            if case let .repos(result) = snapshot { model.repos = result.repos }
        } event: { model, event in
            switch event {
            case let .repoAddedV1(row), let .repoUpdatedV1(row): model.upsert(row)
            case let .repoRemovedV1(removed): model.repos.removeAll { $0.repoID == removed.repoID }
            default: break
            }
        }
    }

    private func runIndexProgress() async {
        await consume(.indexProgress(repoID: nil)) { model, snapshot in
            if case let .indexProgress(result) = snapshot {
                model.running = Dictionary(result.running.map { ($0.repoID, $0) }, uniquingKeysWith: { _, new in new })
                model.progressLoaded = true
            }
        } event: { model, event in
            switch event {
            case let .indexProgressV1(progress): model.running[progress.repoID] = progress
            case let .indexIdleV1(idle): model.running[idle.repoID] = nil
            default: break
            }
            model.activity.progressMoved()
        }
    }

    private func runAgents() async {
        await consume(.agentsActivity(repoID: nil)) { model, snapshot in
            if case let .agentsActivity(result) = snapshot {
                model.sessions = Dictionary(result.live.map { ($0.sessionID, $0) }, uniquingKeysWith: { _, new in new })
            }
        } event: { model, event in
            switch event {
            case let .agentSessionStartedV1(session), let .agentSessionUpdatedV1(session):
                model.sessions?[session.sessionID] = session
            case let .agentSessionEndedV1(session):
                model.sessions?[session.sessionID] = nil
            default: break
            }
        }
    }

    /// Follows the window's repository and scope; each change replaces the `repos.summary` subscription.
    private func followWindow() async {
        let changes = Observations { [window] in WindowKey(repo: window.repo, scope: window.scope) }
        for await key in changes {
            subscribeSummary(key)
        }
    }

    private func subscribeSummary(_ key: WindowKey) {
        summaryTask?.cancel()
        guard let repoID = key.repo.repoID else {
            summary = nil
            summaryTask = nil
            return
        }
        if summary?.scope.repoID != repoID {
            summary = nil
        }
        let scope = scopeFor(repoID, key.scope)
        summaryTask = Task { [weak self] in
            await self?.consume(.reposSummary(scope)) { model, snapshot in
                if case let .reposSummary(result) = snapshot { model.summary = result }
            } event: { model, event in
                if case let .repoSummaryUpdatedV1(result) = event,
                   result.scope.repoID == scope.repoID, result.scope.kind == scope.kind {
                    model.summary = result
                }
            }
        }
    }

    /// Runs one topic: a snapshot replaces the state, events apply until a reset, and nothing applies after a reset
    /// until the next snapshot. A subscription that ends or fails leaves the last state on screen; the connection
    /// footer says why.
    private func consume(
        _ topic: ShellTopic,
        snapshot: (SidebarModel, TopicSnapshot) -> Void,
        event: (SidebarModel, EventData) -> Void
    ) async {
        var needsSnapshot = false
        do {
            for try await update in backend.subscribe(topic) {
                switch update {
                case let .snapshot(value):
                    snapshot(self, value)
                    needsSnapshot = false
                case let .event(data):
                    if !needsSnapshot { event(self, data) }
                case .reset:
                    needsSnapshot = true
                }
            }
        } catch {
            return
        }
    }

    private func upsert(_ row: RepoRow) {
        if let index = repos.firstIndex(where: { $0.repoID == row.repoID }) {
            repos[index] = row
        } else {
            repos.append(row)
        }
    }

    // MARK: Helpers

    private struct WindowKey: Equatable, Sendable {
        let repo: RepoSelection
        let scope: ScopeSelection
    }

    /// The title of `destination` in the profile's register: the plain names for a reader, the lens's names for a
    /// developer. The window title, the breadcrumb and the row's spoken label all use this one function.
    public func title(of destination: SidebarDestination) -> LocalizedStringResource {
        // The root folder page is the repository's home page, so it carries the repository's name (Finder names a
        // folder window for the folder).
        if case .folder(path: "") = destination, let name = currentRepo?.name {
            return ShellText.core("sidebar.folder \(name)")
        }
        return PageNames.title(of: destination, register: register, lens: lens)
    }

    private static func int(_ value: Int64) -> Int {
        Int(clamping: value)
    }

    /// The count to show: nil while it is not computed, or a 0 read while indexing (it may only be "not yet").
    static func shown(_ value: Int64, computed: Bool, indexing: Bool) -> Int? {
        guard computed, !(value == 0 && indexing) else { return nil }
        return int(value)
    }

    /// A counted row: the neutral count and "Name, 12" for VoiceOver; no accessory (and just the name) for a count
    /// that is 0 or not known, like Mail's unread count.
    private static func counted(_ name: String, _ value: Int?) -> (SidebarAccessory, LocalizedStringResource) {
        guard let n = value, n > 0 else { return (.none, ShellText.sidebar("sidebar.a11y.name \(name)")) }
        return (.count(n), ShellText.sidebar("sidebar.a11y.count \(name) \(n)"))
    }

    private static func repo(_ row: RepoRow) -> SidebarRepo {
        let word = stateWord(health: row.health, state: row.state)
        let phrase = HealthWords.phrase(repoHealth: row.health, state: row.state)
        let name = row.name
        let needs = int(row.needsYouCount)
        let label = HealthWords.repoLabel(name: name, word: word, phrase: phrase, needs: needs)
        return SidebarRepo(
            id: row.repoID, name: name, health: row.health, phrase: phrase, stateWord: word, needsYouCount: needs,
            accessibilityLabel: label, versionIssue: RepoVersionIssue(row.state)
        )
    }

    /// The state word of a repository, in the shared health words ("Needs a look", "May be out of date", "Up to
    /// date", "Checking…"); a repository that is paused, lost access, missing or empty says so in its own words.
    static func stateWord(health: RepoHealth, state: RepoState) -> LocalizedStringResource {
        if let phrase = HealthWords.phrase(repoHealth: health, state: state) { return phrase.title }
        if health == .paused || state == .paused { return ShellText.sidebar("sidebar.state.paused") }
        if health == .lostAccess { return ShellText.sidebar("sidebar.state.lost_access") }
        if state == .missing { return ShellText.sidebar("sidebar.state.missing") }
        if state == .needsUpgrade { return ShellText.sidebar("sidebar.state.needs_rebuild") }
        if state == .newerVersion { return ShellText.sidebar("sidebar.state.newer_version") }
        return ShellText.sidebar("sidebar.state.empty")
    }
}

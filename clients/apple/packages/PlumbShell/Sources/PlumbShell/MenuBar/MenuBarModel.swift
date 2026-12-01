import Foundation
import Observation
import PlumbClient
import PlumbCore

/// The four glyph states of the menu bar extra (APP_DESIGN 4.10), by shape: the bob hangs straight, tilts, tilts with
/// a dot, or sits under a short bar. There is no animation and no numeric health score.
public enum MenuBarGlyphState: String, CaseIterable, Sendable {
    case calm
    case needsYou
    case drifting
    case paused

    /// The custom template symbol of `Resources/MenuBar.xcassets`.
    public var symbolName: String {
        switch self {
        case .calm: "plumb.bob"
        case .needsYou: "plumb.bob.tilted"
        case .drifting: "plumb.bob.tilted.dot"
        case .paused: "plumb.bob.paused"
        }
    }
}

/// Where a menu bar action takes the user; the host opens the matching window.
public enum MenuBarRoute: Hashable, Sendable {
    /// Today of one repository, or "All repositories".
    case today(RepoSelection)
    /// One Today item of a repository.
    case item(repoID: String, itemID: String)
    /// Brings Plumb forward.
    case app
}

/// Opens a route in the main window. Injected by the host (m7a-13), so the model never touches windows.
public struct MenuBarOpening: Sendable {
    private let action: @MainActor @Sendable (MenuBarRoute) -> Void

    public init(_ action: @escaping @MainActor @Sendable (MenuBarRoute) -> Void) {
        self.action = action
    }

    @MainActor
    public func callAsFunction(_ route: MenuBarRoute) {
        action(route)
    }
}

/// One repository row of the panel.
public struct MenuBarRepoRow: Identifiable, Sendable {
    public struct TopItem: Hashable, Sendable {
        public let itemID: String
        public let title: String
    }

    public let id: String
    public let name: String
    public let health: RepoHealth
    /// The shared health phrase behind the state word; nil for paused, lost access, missing and empty.
    public let phrase: HealthPhrase?
    /// "Needs a look", "May be out of date", "Up to date", ... (a word, so state never depends on colour).
    public let stateWord: LocalizedStringResource
    public let needsYouCount: Int
    /// "Claude Code live · 2 docs touched".
    public let liveLine: LocalizedStringResource?
    public let topItem: TopItem?
    /// True when the row is paused: the context menu offers Resume.
    public let isPaused: Bool
    /// True when Plumb lost access: the row reads "Lost access to <name>" with Show in Finder (a real Locate needs
    /// an op plumb.v1 lacks).
    public let lostAccess: Bool
    /// The repository's folder on this Mac, for Show in Finder on a row that lost access.
    public let localRoot: String?
    public let accessibilityLabel: LocalizedStringResource
}

/// The stats lines of the focused repository.
public struct MenuBarStatsText: Sendable {
    /// "148 docs · 4 need a look · 0 broken links".
    public let counts: LocalizedStringResource
    /// "Last indexed 2 minutes ago · iPad connected"; nil when there is nothing to say.
    public let status: LocalizedStringResource?
}

/// The menu bar extra's model: one per app, across every repository (APP_DESIGN 4.2, 4.10). It reads the `repos`
/// topic, Today of "All repositories" and `repos.summary` of the focused repository, and writes only
/// `repos.setWatching`.
@Observable @MainActor
public final class MenuBarModel {
    public private(set) var repos: [RepoRow] = []
    public private(set) var reposLoaded = false
    public internal(set) var today: TodaySummary?
    /// The opening sentence and top items (pp-14). Rebuilt when the data changes, read as-is by the panel.
    public internal(set) var briefing: MenuBarBriefing = .checking()
    public private(set) var summary: ReposSummary?
    /// The last repository the user worked in; the host sets it as windows change. Falls back to the first row.
    public var focusedRepoID: String? {
        didSet { if oldValue != focusedRepoID { subscribeSummary() } }
    }

    /// The row the keyboard is on; nil until an arrow key lands on one.
    public var selectedRowID: String?

    /// The top item the keyboard is on (a `MenuBarBriefing.Item` id); at most one of this and `selectedRowID` is set.
    public var selectedItemID: String?

    /// The app's connection to plumbd, set by the host. The panel says "Plumb isn't connected" and offers Reconnect Now
    /// from it.
    public var connection: ConnectionModel?

    /// Set when a subscription ended for good (the backend stopped); the panel says so instead of "Checking…".
    public internal(set) var subscriptionError: ShellError?

    /// The failure of the last watching change, for the panel to show; cleared by the next success.
    public private(set) var watchingError: ShellError?

    @ObservationIgnored let backend: any ShellBackend
    @ObservationIgnored let clock: any PlumbClock
    @ObservationIgnored private let writeMeta: WriteMetaFactory
    @ObservationIgnored let locale: Locale
    @ObservationIgnored var queue: [TodayItem] = []
    @ObservationIgnored var queueState: QueueState = .loading
    @ObservationIgnored var queueTask: Task<Void, Never>?
    /// How many items of the queue are read: one page, enough to rank the handful.
    static let queueLimit: Int64 = 200
    /// The order the open panel keeps (see `MenuBarBriefing.frozen`), and every item id known when it was fixed.
    @ObservationIgnored var frozenBriefing: MenuBarBriefing?
    @ObservationIgnored var frozenKnown: Set<String> = []
    /// True from opening until the first read of that opening arrives.
    @ObservationIgnored var awaitingFreshRead = true
    @ObservationIgnored private var tasks: [Task<Void, Never>] = []
    @ObservationIgnored private var summaryTask: Task<Void, Never>?
    @ObservationIgnored private var summaryRepoID: String?

    public init(
        backend: any ShellBackend,
        clock: any PlumbClock,
        writeMeta: WriteMetaFactory = WriteMetaFactory(),
        focusedRepoID: String? = nil,
        locale: Locale = .current
    ) {
        self.backend = backend
        self.clock = clock
        self.writeMeta = writeMeta
        self.focusedRepoID = focusedRepoID
        self.locale = locale
    }

    public convenience init(environment: ShellEnvironment, focusedRepoID: String? = nil) {
        self.init(
            backend: environment.backend, clock: environment.clock, writeMeta: environment.writeMeta,
            focusedRepoID: focusedRepoID
        )
    }

    isolated deinit {
        tasks.forEach { $0.cancel() }
        summaryTask?.cancel()
        queueTask?.cancel()
    }

    // MARK: Lifecycle

    /// Starts the subscriptions; calling it again restarts them.
    public func start() {
        stop()
        subscriptionError = nil
        awaitingFreshRead = true
        frozenBriefing = nil
        tasks = [
            Task { [weak self] in await self?.runRepos() },
            Task { [weak self] in await self?.runToday() },
        ]
        // What was last read shows at once, with the greeting for the hour now; the fresh read replaces it.
        rebuildBriefing()
    }

    public func stop() {
        tasks.forEach { $0.cancel() }
        tasks = []
        summaryTask?.cancel()
        summaryTask = nil
        summaryRepoID = nil
        queueTask?.cancel()
        queueTask = nil
    }

    // MARK: Glyph

    /// Paused when watching is paused everywhere, else drifting when any repository drifts, else needs you when any
    /// does, else calm. A repository that lost access shows in its own row and does not change the glyph.
    public var glyph: MenuBarGlyphState {
        Self.glyph(for: repos)
    }

    static func glyph(for repos: [RepoRow]) -> MenuBarGlyphState {
        if !repos.isEmpty, repos.allSatisfy(Self.isPaused) { return .paused }
        if repos.contains(where: { $0.health == .drifting }) { return .drifting }
        if repos.contains(where: { $0.health == .needsYou }) { return .needsYou }
        return .calm
    }

    private static func isPaused(_ row: RepoRow) -> Bool {
        row.health == .paused || row.state == .paused
    }

    /// Items needing a judgment across every repository.
    public var needsYouCount: Int {
        repos.reduce(0) { $0 + Int(clamping: $1.needsYouCount) }
    }

    /// The glyph's accessibility label: the state and the count ("Plumb, 3 items need you").
    public var glyphLabel: LocalizedStringResource {
        let count = needsYouCount
        switch glyph {
        case .paused: return ShellText.menuBar("menubar.a11y.paused")
        case .drifting: return ShellText.menuBar("menubar.a11y.drifting \(count)")
        case .needsYou: return ShellText.menuBar("menubar.a11y.needs_you \(count)")
        case .calm: return ShellText.menuBar("menubar.a11y.calm")
        }
    }

    // MARK: Panel content

    public var isEmpty: Bool { reposLoaded && repos.isEmpty }

    /// True when watching is paused for every repository (the panel then says so, with Resume).
    public var isWatchingPaused: Bool { glyph == .paused }

    /// "Today · 3 things need your judgment. · 9 problems fixed themselves overnight."; nil until Today
    /// loaded. The sentences come from the Today headline formatter, so the menu bar and Today never disagree.
    public var headline: LocalizedStringResource? {
        guard let today else { return nil }
        let text = HeadlineFormatter.text(today.headline, sinceAway: today.sinceAway, locale: locale)
        if let overnight = HeadlineFormatter.overnight(today.headline) {
            var resource = overnight
            resource.locale = locale
            return ShellText.menuBar("menubar.today_overnight \(text) \(String(localized: resource))")
        }
        return ShellText.menuBar("menubar.today \(text)")
    }

    public var rows: [MenuBarRepoRow] {
        repos.map(Self.row)
    }

    /// The repository the stats describe: the focused one when it is listed, else the first row.
    public var focusedRepo: RepoRow? {
        repos.first { $0.repoID == focusedRepoID } ?? repos.first
    }

    /// The stats of the focused repository; nil until `repos.summary` arrived.
    public var stats: MenuBarStatsText? {
        guard let summary, summary.scope.repoID == focusedRepo?.repoID else { return nil }
        let menu = summary.menuBar
        let counts = ShellText.menuBar(
            "menubar.stats \(Int(clamping: menu.documents)) \(Int(clamping: menu.awaitingReview)) \(Int(clamping: menu.brokenRefs))"
        )
        let indexed = (summary.lastIndexedAt ?? focusedRepo?.lastIndexedAt).map {
            ShellText.menuBar("menubar.indexed \(relative($0))")
        }
        let companion: LocalizedStringResource? = if !summary.companionConnected {
            nil
        } else if let name = summary.companionName {
            ShellText.menuBar("menubar.companion \(name)")
        } else {
            ShellText.menuBar("menubar.companion_generic")
        }
        let status: LocalizedStringResource? = switch (indexed, companion) {
        case let (indexed?, companion?): ShellText.menuBar("menubar.status_pair \(String(localized: indexed)) \(String(localized: companion))")
        case let (indexed?, nil): indexed
        case let (nil, companion?): companion
        case (nil, nil): nil
        }
        return MenuBarStatsText(counts: counts, status: status)
    }

    /// "2 minutes ago" from the injected clock.
    private func relative(_ date: Date) -> String {
        let formatter = RelativeDateTimeFormatter()
        formatter.locale = locale
        formatter.unitsStyle = .full
        formatter.dateTimeStyle = .numeric
        return formatter.localizedString(for: date, relativeTo: clock.now())
    }

    static func row(_ repo: RepoRow) -> MenuBarRepoRow {
        let name = repo.name
        let needs = Int(clamping: repo.needsYouCount)
        let word = SidebarModel.stateWord(health: repo.health, state: repo.state)
        let phrase = HealthWords.phrase(repoHealth: repo.health, state: repo.state)
        let lost = repo.health == .lostAccess
        let live = repo.liveSession.map {
            ShellText.menuBar("menubar.live \($0.agent) \(Int(clamping: $0.docsTouched))")
        }
        let label: LocalizedStringResource
        if lost {
            label = ShellText.menuBar("menubar.lost_access \(name)")
        } else {
            label = HealthWords.repoLabel(name: name, word: word, phrase: phrase, needs: needs)
        }
        return MenuBarRepoRow(
            id: repo.repoID, name: name, health: repo.health, phrase: phrase, stateWord: word, needsYouCount: needs, liveLine: live,
            topItem: repo.topItem.map { .init(itemID: $0.itemID, title: $0.title) },
            isPaused: isPaused(repo), lostAccess: lost, localRoot: repo.localRoot, accessibilityLabel: label
        )
    }

    // MARK: Writes

    /// Pauses or resumes watching for one repository, or for all when `repoID` is nil. One intent, one key.
    public func setWatching(paused: Bool, repoID: String? = nil) async {
        let params = ReposSetWatchingParams(repoID: repoID, paused: paused, meta: writeMeta.newWrite(repoID: repoID))
        do {
            _ = try await backend.reposSetWatching(params)
            watchingError = nil
        } catch let error as ShellError {
            watchingError = error
        } catch {
            watchingError = ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true)
        }
    }

    /// The ⏸ toggle: pauses everything, or resumes everything when it is all paused.
    public func toggleWatching() async {
        await setWatching(paused: !isWatchingPaused)
    }

    // MARK: Topics

    private func runRepos() async {
        await consume(.repos) { model, snapshot in
            if case let .repos(result) = snapshot {
                model.repos = result.repos
                model.reposLoaded = true
                model.subscribeSummary()
                model.rebuildBriefing()
            }
        } event: { model, event in
            switch event {
            case let .repoAddedV1(row), let .repoUpdatedV1(row): model.upsert(row)
            case let .repoRemovedV1(removed): model.repos.removeAll { $0.repoID == removed.repoID }
            default: break
            }
            model.subscribeSummary()
            model.rebuildBriefing()
        }
    }

    private func runToday() async {
        await consume(.today(repoID: nil)) { model, snapshot in
            if case let .today(summary) = snapshot {
                model.today = summary
                model.rebuildBriefing()
                model.refreshQueue()
            }
        } event: { model, event in
            if case let .todaySummaryUpdatedV1(summary) = event, summary.repoID == nil {
                model.today = summary
                model.rebuildBriefing()
            } else {
                model.applyQueueEvent(event)
            }
        }
    }

    /// Follows `repos.summary` of the focused repository; a change of that repository replaces the subscription.
    private func subscribeSummary() {
        guard !tasks.isEmpty else { return }
        let repoID = focusedRepo?.repoID
        guard repoID != summaryRepoID else { return }
        summaryTask?.cancel()
        summaryRepoID = repoID
        summary = nil
        guard let repoID else {
            summaryTask = nil
            return
        }
        let scope = Scope(repoID: repoID, kind: .default)
        summaryTask = Task { [weak self] in
            await self?.consume(.reposSummary(scope)) { model, snapshot in
                if case let .reposSummary(result) = snapshot { model.summary = result }
            } event: { model, event in
                if case let .repoSummaryUpdatedV1(result) = event, result.scope.repoID == repoID { model.summary = result }
            }
        }
    }

    private func upsert(_ row: RepoRow) {
        if let index = repos.firstIndex(where: { $0.repoID == row.repoID }) {
            repos[index] = row
        } else {
            repos.append(row)
        }
    }

    /// A snapshot replaces the state, events apply until a reset, and nothing applies after a reset until the next
    /// snapshot. A failed subscription leaves the last state on screen.
    private func consume(
        _ topic: ShellTopic,
        snapshot: (MenuBarModel, TopicSnapshot) -> Void,
        event: (MenuBarModel, EventData) -> Void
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
            guard !Task.isCancelled else { return }
            subscriptionError = (error as? ShellError) ?? ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true)
        }
    }
}

extension ShellText {
    /// The table of `Resources/MenuBar.xcstrings`.
    static let menuBarTable = "MenuBar"

    static func menuBar(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: menuBarTable)
    }
}

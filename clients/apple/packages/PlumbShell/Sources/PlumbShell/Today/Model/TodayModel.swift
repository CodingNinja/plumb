import Foundation
import Observation
import PlumbClient
import PlumbCore

/// One page-walked section below NEEDS YOU: LATER and RESOLVED load their items only when the user expands them.
public struct TodaySectionPage: Equatable, Sendable {
    public var items: [TodayItem] = []
    public var nextCursor: String?
    public var isLoaded = false
    public var isLoading = false
    public var isExpanded = false
    /// The count changed behind the loaded items (an item was held or resolved): reload on the next expand.
    var isStale = false

    public var hasMore: Bool { nextCursor != nil }
}

/// A repository whose folder moved or whose access was lost (APP_DESIGN 4.5.3 states: "Repo missing").
public struct MissingRepoRow: Identifiable, Hashable, Sendable {
    public var repoID: String
    public var name: String
    /// When the last index was taken; the read-only snapshot is labelled with it.
    public var snapshotDate: Date?

    public var id: String { repoID }
}

/// Today for one repository or for all (APP_DESIGN 4.5.3): the header (headline, chips, banners, AI footnote), the
/// three sections and the delta staging that keeps the card under the pointer where it is.
///
/// Data flow: `today.get` and the paged `today.list` first, then the `today` topic (snapshot, then deltas; a
/// `.reset` keeps what is shown until the fresh snapshot replaces all of it; AM1 5.5). The daemon owns the
/// attention budget, quiet start and auto-resolve; the model renders them as sent and invents no action.
@MainActor
@Observable
public final class TodayModel {
    public enum Phase: Equatable, Sendable {
        case loading
        case ready
        case failed(ShellError)
    }

    /// `limit` of every `today.list` page (S9, S10).
    public static let pageLimit: Int64 = 50
    /// A resolving item is removed by this timeout even when the view never calls `finishResolving` (the view's
    /// strike-through and fade take 0.25 s).
    public static let resolvingTimeout: Duration = .seconds(1)

    /// How long a removed item's position is remembered for an undo.
    public static let rememberedWindow: TimeInterval = 30
    static let dismissedKey = "plumb.shell.today.quietStartDismissed"
    static let overSeenKey = "plumb.shell.today.quietStartOverSeen"

    /// The repository this model shows; nil is "All repositories".
    public let repoID: String?
    /// ⇧⌘H of the window: hypothesis lines show only when this is on and the daemon says AI is available.
    public var showsHypotheses = true

    public internal(set) var phase: Phase = .loading
    public internal(set) var summary: TodaySummary?
    /// True from a `.reset` until the next snapshot: what is shown may be behind.
    public internal(set) var isStale = false
    /// NEEDS YOU in queue order, every page loaded (with the selected chips applied).
    public internal(set) var needsYou: [TodayItem] = [] { didSet { derivedCache = DerivedCache(); queueChanged() } }
    public internal(set) var later = TodaySectionPage()
    public internal(set) var resolved = TodaySectionPage()
    public internal(set) var selectedChips: [TodayChip] = []
    /// Items that struck through and are fading out; the view calls `finishResolving` after 0.25 s.
    public internal(set) var resolving: Set<String> = [] { didSet { derivedCache.focusOrder = nil } }
    /// Items that arrived while they would have pushed the focused card; they join when focus moves away.
    public internal(set) var staged: [TodayItem] = []
    /// The card with keyboard focus (set by the view); nothing above it ever moves.
    public internal(set) var focusedItemID: String?
    public internal(set) var missingRepos: [MissingRepoRow] = []
    public internal(set) var dismissedQuietStart: Set<String>
    public internal(set) var seenQuietStartOver: Set<String>

    /// The briefing's order, fixed when it was ranked (load, "N new", or nothing left to show) so background work never
    /// reorders it under the cursor; every entry of the whole queue, most consequential first.
    var briefingOrder: [BriefingEntry] = []
    /// Every item id `briefingOrder` knows: an item of the queue that is not in it arrived since, and is counted as new.
    @ObservationIgnored var briefingKnown: Set<String> = []
    /// The entry open in the focused one-item view; nil shows the briefing.
    public internal(set) var openEntryID: String?
    /// Items the person decided on that the daemon has not yet taken off the queue: hidden at once.
    public internal(set) var decided: Set<String> = []
    /// True once the person opened or decided something: the order then changes only on their say.
    @ObservationIgnored var briefingTouched = false
    /// Snapshots whose checks are running (findings.settled snapshot); `settledKnown` once the topic answered.
    public internal(set) var settlingSnapshots: [FindingsSettling] = []
    @ObservationIgnored var settledKnown = false
    @ObservationIgnored var settledTask: Task<Void, Never>?
    /// Finding changes held back while checks run; they apply as one diff when the snapshot settles.
    @ObservationIgnored var heldEvents: [EventData] = []
    @ObservationIgnored var holdTimer: Task<Void, Never>?

    @ObservationIgnored let backend: any ShellBackend
    /// The review models behind Today's proposal cards, one per repository (also in All repositories).
    @ObservationIgnored public private(set) lazy var proposalModels = TodayProposalModels(backend: backend)
    /// The repositories whose Try Again (checks incomplete) is on its way to the daemon.
    public internal(set) var retryingChecks: Set<String> = []
    @ObservationIgnored let checksWriteMeta = WriteMetaFactory()
    @ObservationIgnored let clock: any PlumbClock
    @ObservationIgnored let timeoutClock: any Clock<Duration>
    @ObservationIgnored let defaults: UserDefaults
    @ObservationIgnored var task: Task<Void, Never>?
    @ObservationIgnored var reposTask: Task<Void, Never>?
    @ObservationIgnored var timers: [String: Task<Void, Never>] = [:]
    @ObservationIgnored var loadedMeta: ResultMeta?
    @ObservationIgnored var awaitingSnapshot = false
    /// Where each removed item stood, for an undo that re-adds it.
    @ObservationIgnored var remembered: [String: (index: Int, at: Date)] = [:]
    /// Non-nil while a refetch is under way: events wait here and replay on the fresh list.
    @ObservationIgnored var buffered: [EventData]?
    @ObservationIgnored var repoRows: [String: RepoRow] = [:]
    @ObservationIgnored var reposMeta: ResultMeta?
    /// Items the person judged, snoozed or acknowledged since the queue was last loaded (an undo takes one back). The
    /// progress arrow counts only these: items the indexer adds or removes move both ends of it, not the distance.
    @ObservationIgnored var ownJudgedCount = 0
    @ObservationIgnored var ownJudgedIDs: Set<String> = []

    public init(
        repoID: String?,
        backend: any ShellBackend,
        clock: any PlumbClock,
        defaults: UserDefaults = .standard,
        timeoutClock: any Clock<Duration> = ContinuousClock()
    ) {
        self.repoID = repoID
        self.backend = backend
        self.clock = clock
        self.defaults = defaults
        self.timeoutClock = timeoutClock
        dismissedQuietStart = Set(defaults.stringArray(forKey: Self.dismissedKey) ?? [])
        seenQuietStartOver = Set(defaults.stringArray(forKey: Self.overSeenKey) ?? [])
    }

    public convenience init(repoID: String?, environment: ShellEnvironment, timeoutClock: any Clock<Duration> = ContinuousClock()) {
        self.init(
            repoID: repoID,
            backend: environment.backend,
            clock: environment.clock,
            defaults: environment.makeDefaults(),
            timeoutClock: timeoutClock
        )
    }

    isolated deinit {
        task?.cancel()
        reposTask?.cancel()
        settledTask?.cancel()
        holdTimer?.cancel()
        for timer in timers.values {
            timer.cancel()
        }
    }

    // MARK: Lifecycle

    /// Starts loading and following Today; safe to call twice.
    public func start() {
        guard task == nil else { return }
        task = Task { [weak self] in
            await self?.run()
        }
        reposTask = Task { [weak self] in
            await self?.runRepos()
        }
        settledTask = Task { [weak self] in
            await self?.runSettled()
        }
    }

    public func stop() {
        task?.cancel()
        reposTask?.cancel()
        settledTask?.cancel()
        holdTimer?.cancel()
        task = nil
        reposTask = nil
        settledTask = nil
        for timer in timers.values {
            timer.cancel()
        }
        timers = [:]
    }

    // MARK: Header

    /// "Today · Fri 14 Nov" from the injected clock.
    public func dateLine(locale: Locale = .current, timeZone: TimeZone = .current) -> LocalizedStringResource {
        HeadlineFormatter.dateLine(now: clock.now(), locale: locale, timeZone: timeZone)
    }

    public var headline: LocalizedStringResource? {
        summary.map { HeadlineFormatter.headline($0.headline, sinceAway: $0.sinceAway, checksIncomplete: $0.checksIncomplete ?? []) }
    }

    public var overnight: LocalizedStringResource? {
        summary.flatMap { HeadlineFormatter.overnight($0.headline) }
    }

    /// The deterministic catch-up paragraph after more than 3 days away, as the daemon sent it.
    public var sinceAwayParagraph: String? {
        summary?.sinceAway?.text
    }

    public var chips: TodayChips? { summary?.chips }

    public func count(of chip: TodayChip) -> Int {
        guard let chips = summary?.chips else { return 0 }
        let value: Int64 = switch chip {
        case .sessions: chips.sessions
        case .findings: chips.findings
        case .newDocs: chips.newDocs
        case .proposals: chips.proposals
        case .conflicts: chips.conflicts
        default: 0
        }
        return Int(value)
    }

    // MARK: Sections

    /// NEEDS YOU as lines: receipts are group headers, their items follow in queue order.
    /// Narrowed by the search field when one is typed (b2-34): an item stays when it matches every word, a group stays
    /// when it or one of its items matches (and then shows the items that match, or all of them if the group itself does).
    public var rows: [TodayRow] {
        // Stored between changes (b2-37): built from the queue and the search text only when either changes, not on every
        // read (the screen, the focus order and "done" each read it, per pass, with ~800 rows).
        _ = needsYou
        _ = searchText
        if let cached = derivedCache.rows { return cached }
        let built = buildRows()
        derivedCache.rows = built
        return built
    }

    /// The queue item with this id, an O(1) lookup (the index is rebuilt only after the queue changed).
    func needsYouItem(_ id: String) -> TodayItem? {
        _ = needsYou
        if derivedCache.itemIndex == nil {
            var index: [String: Int] = [:]
            index.reserveCapacity(needsYou.count)
            for (position, item) in needsYou.enumerated() where index[item.itemID] == nil { index[item.itemID] = position }
            derivedCache.itemIndex = index
        }
        return derivedCache.itemIndex?[id].map { needsYou[$0] }
    }

    /// The memoized values derived from the queue; cleared by the `didSet` of what they read.
    struct DerivedCache {
        var rows: [TodayRow]?
        var focusOrder: [String]?
        var itemIndex: [String: Int]?
    }

    @ObservationIgnored var derivedCache = DerivedCache()

    private func buildRows() -> [TodayRow] {
        let all = TodayRow.build(from: needsYou)
        let query = SearchQuery(searchText)
        guard !query.isEmpty else { return all }
        var headersThatMatch: Set<String> = []
        var childMatches: [String: Bool] = [:]
        for row in all {
            switch row.role {
            case .groupHeader: if Self.matches(row.item, query) { headersThatMatch.insert(row.id) }
            case let .groupChild(header): if Self.matches(row.item, query) { childMatches[header] = true }
            case .ungrouped: break
            }
        }
        return all.filter { row in
            switch row.role {
            case .ungrouped: Self.matches(row.item, query)
            case .groupHeader: headersThatMatch.contains(row.id) || childMatches[row.id] == true
            case let .groupChild(header): Self.matches(row.item, query) || headersThatMatch.contains(header)
            }
        }
    }

    /// What the search field says: Today narrows to the items that match every word.
    public var searchText = "" { didSet { derivedCache = DerivedCache() } }

    /// What the search reads of an item: its title, the document it is about, the repository, its state and who raised it.
    nonisolated static func matches(_ item: TodayItem, _ query: SearchQuery) -> Bool {
        query.matches(item.title, item.subjectText, item.subject?.path, item.subject?.title, item.repoName, item.label, item.actor?.name)
    }

    /// Items of LATER and RESOLVED THIS WEEK that match the search (all of them with none).
    func searched(_ items: [TodayItem]) -> [TodayItem] {
        let query = SearchQuery(searchText)
        return query.isEmpty ? items : items.filter { Self.matches($0, query) }
    }

    /// Every focusable card id in display order (items striking through are skipped), for triage (next, previous, "advance after a key").
    public var focusOrder: [String] {
        // Read everything the order depends on on every call, so an observer re-runs when any of them changes even
        // while the cached order is returned (tq-04-1: reading only `resolving` missed queue and search changes).
        _ = resolving
        _ = needsYou
        _ = searchText
        if let cached = derivedCache.focusOrder { return cached }
        let built = rows.map(\.id).filter { !resolving.contains($0) }
        derivedCache.focusOrder = built
        return built
    }

    /// Remaining NEEDS YOU for "3 → 0": the daemon's count, kept current by every removal and addition.
    public var progress: Int { Int(summary?.needsYouCount ?? 0) }

    /// "3 → 0": what is left plus what the person has judged since the load, so work the indexer adds or removes lowers
    /// or raises the start instead of counting as the person's progress.
    public var progressStart: Int { progress + ownJudgedCount }

    public var progressText: LocalizedStringResource {
        ShellText.today("today.progress \(progressStart) \(progress)")
    }

    public var laterCount: Int { Int(summary?.laterCount ?? 0) }

    /// "12 held by attention budget": the daemon's budget as sent. Held items stay reachable in Findings.
    public var laterCaption: LocalizedStringResource {
        ShellText.today("today.later.caption \(laterCount)")
    }

    /// "21 (17 automatically)".
    public var resolvedSummary: LocalizedStringResource {
        let count = summary?.resolvedWeek
        return ShellText.today("today.resolved.summary \(Int(count?.total ?? 0)) \(Int(count?.automatic ?? 0))")
    }

    /// True when the queue is empty: the overview modules replace the detail card.
    public var showsOverview: Bool {
        guard let summary else { return false }
        return summary.needsYouCount == 0 && needsYou.isEmpty && summary.overview != nil
    }

    public var overview: TodayOverview? {
        showsOverview ? summary?.overview : nil
    }

    /// Quick actions of a card, exactly as the daemon sent them.
    public func actions(for item: TodayItem) -> [TodayAction] {
        item.quickActions
    }

    // MARK: Hypotheses

    /// Hypothesis lines and the Thinking state exist only with AI available and ⇧⌘H on.
    public var hypothesesVisible: Bool {
        (summary?.ai.available ?? false) && showsHypotheses
    }

    public func hypothesis(for item: TodayItem) -> HypothesisLine? {
        hypothesesVisible ? item.hypothesis : nil
    }

    /// "○ Thinking…": the daemon is still writing this card's AI line.
    public func isThinking(_ item: TodayItem) -> Bool {
        hypothesesVisible && item.aiPending
    }

    private var aiFootnoteParts: (key: String, text: LocalizedStringResource)? {
        guard let ai = summary?.ai, !ai.available else { return nil }
        switch ai.reason {
        case .unsupportedDevice: return ("today.ai_off.unsupported_device", ShellText.today("today.ai_off.unsupported_device"))
        case .disabled: return ("today.ai_off.disabled", ShellText.today("today.ai_off.disabled"))
        case .modelNotReady: return ("today.ai_off.model_not_ready", ShellText.today("today.ai_off.model_not_ready"))
        case .onDeviceOnly: return ("today.ai_off.on_device_only", ShellText.today("today.ai_off.on_device_only"))
        default: return ("today.ai_off.unknown", ShellText.today("today.ai_off.unknown"))
        }
    }

    /// The catalog key of the AI footnote, nil while AI is available.
    public var aiFootnoteKey: String? { aiFootnoteParts?.key }

    /// "AI hypotheses off: ..." (no error: a missing AI is never one).
    public var aiFootnote: LocalizedStringResource? { aiFootnoteParts?.text }

    // MARK: Quiet start

    /// One banner per repository in quiet start (days 1-6), unless the user dismissed it.
    public var quietStartBanners: [QuietStart] {
        (summary?.quietStart ?? []).filter { !($0.ended ?? false) && !dismissedQuietStart.contains($0.repoID) }
    }

    /// The day-7 "Quiet start is over" lines not yet shown.
    public var quietStartOverLines: [QuietStart] {
        (summary?.quietStart ?? []).filter { ($0.ended ?? false) && !seenQuietStartOver.contains($0.repoID) }
    }

    public func bannerText(_ quiet: QuietStart) -> LocalizedStringResource {
        ShellText.today("today.quiet_start.banner \(Int(quiet.heldCount)) \(Int(quiet.day)) \(Int(quiet.days))")
    }

    public func overText(_ quiet: QuietStart) -> LocalizedStringResource {
        ShellText.today("today.quiet_start.over \(quiet.repoName) \(Int(quiet.dailyLimit))")
    }

    /// Dismisses the banner of one repository for good (persisted in the injected defaults).
    public func dismissQuietStart(repoID: String) {
        dismissedQuietStart.insert(repoID)
        defaults.set(dismissedQuietStart.sorted(), forKey: Self.dismissedKey)
    }

    /// Records that the one-time "Quiet start is over" line of a repository was shown.
    public func markQuietStartOverSeen(repoID: String) {
        seenQuietStartOver.insert(repoID)
        defaults.set(seenQuietStartOver.sorted(), forKey: Self.overSeenKey)
    }

    // MARK: Repository rows

    public func missingTitle(_ row: MissingRepoRow) -> LocalizedStringResource {
        ShellText.today("today.repo_missing.title \(row.name)")
    }

    /// "Snapshot from 2 days ago", relative to the injected clock.
    public func snapshotCaption(_ row: MissingRepoRow, locale: Locale = .current) -> LocalizedStringResource? {
        guard let date = row.snapshotDate else { return nil }
        let formatter = RelativeDateTimeFormatter()
        formatter.locale = locale
        formatter.unitsStyle = .full
        return ShellText.today("today.repo_missing.snapshot \(formatter.localizedString(for: date, relativeTo: clock.now()))")
    }
}

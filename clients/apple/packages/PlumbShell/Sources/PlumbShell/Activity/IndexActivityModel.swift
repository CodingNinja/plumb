import Foundation
import Observation
import PlumbClient

/// What reads `index.activity`: the real backend over a `PlumbClient`. A backend that predates the op (the test doubles
/// of other areas, the fixture backend) simply does not conform, and the popover says activity is not available
/// (decisions/b2-22-index-activity.md).
public protocol IndexActivityReading: Sendable {
    func indexActivity(_ params: IndexActivityParams) async throws -> IndexActivityResult
}

extension PlumbClientShellBackend: IndexActivityReading {
    public func indexActivity(_ params: IndexActivityParams) async throws -> IndexActivityResult {
        do {
            return try await client.api.indexActivity(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}

/// The indexing activity of one window (b2-22, b2-32): what the daemon last reported, whether the log popover is open,
/// and whether the stages show inline in the sidebar footer. The daemon keeps a model of what each index run is doing
/// (stages with counts and times, a rolled-up log); this asks for it when the popover opens and whenever `index.progress`
/// moves (the sidebar model forwards that), at most twice a second when nobody has the popover open and four times a
/// second when someone does. Times tick in the views from start times, with no traffic. Pure model: the views read it,
/// the Window menu and the sidebar footer toggle it.
@Observable @MainActor
public final class IndexActivityModel {
    /// What the popover shows besides the data.
    public enum Phase: Equatable, Sendable {
        /// Asked, nothing back yet.
        case loading
        case loaded
        /// The daemon could not answer (or this backend cannot be asked).
        case unavailable
    }

    public var isPresented = false {
        didSet { if isPresented, !oldValue { refresh() } }
    }

    public private(set) var phase: Phase = .loading
    public private(set) var repos: [IndexActivityRepo] = []
    /// What each unreadable file's buttons are doing, keyed `repoID/path` (fp-51b).
    public internal(set) var fileActions: [String: IndexFileAction] = [:]

    @ObservationIgnored private let reader: (any IndexActivityReading)?
    @ObservationIgnored let prioritiser: (any IndexPrioritising)?
    @ObservationIgnored private let focusRepoID: @MainActor () -> String?
    @ObservationIgnored private let isOffline: @MainActor () -> Bool
    /// The clock of the views and the estimate; a test fixes it.
    @ObservationIgnored let now: @MainActor () -> Date
    @ObservationIgnored private var inFlight: Task<Void, Never>?
    @ObservationIgnored private var again = false
    @ObservationIgnored private var trailing: Task<Void, Never>?
    @ObservationIgnored private var lastAsk = Date.distantPast
    @ObservationIgnored private var estimator = IndexActivityEstimator()
    @ObservationIgnored private var inlineHold = IndexActivityHold<IndexActivitySection>()

    /// True once a big run has shown its stages inline, until that repository stops indexing: the panel does not flicker
    /// closed and open as an estimate wavers.
    public private(set) var inlineLatched = false

    /// Work that earns the inline panel: a first index or a full re-check (the daemon says `large`), or anything that
    /// will take longer than this.
    public static let largeWorkSeconds: TimeInterval = 30
    /// The least time between two asks for the sections nobody is looking at, and for the open popover.
    static let idleInterval: TimeInterval = 0.5
    static let openInterval: TimeInterval = 0.25

    public init(
        reader: (any IndexActivityReading)?,
        focusRepoID: @escaping @MainActor () -> String? = { nil },
        isOffline: @escaping @MainActor () -> Bool = { false },
        now: @escaping @MainActor () -> Date = { Date() }
    ) {
        self.now = now
        self.reader = reader
        self.prioritiser = reader as? any IndexPrioritising
        self.focusRepoID = focusRepoID
        self.isOffline = isOffline
    }

    isolated deinit {
        inFlight?.cancel()
        trailing?.cancel()
    }

    public func toggle() { isPresented.toggle() }

    /// True when the daemon cannot be reached, so the popover says so instead of showing old data.
    public var isDisconnected: Bool { isOffline() }

    /// The sections the popover shows right now.
    public func sections(now: Date) -> [IndexActivitySection] {
        IndexActivityPresenter.sections(repos: repos, focus: focusRepoID(), now: now) { [estimator] repo, stage in
            guard let row = self.repos.first(where: { $0.repoID == repo })?.stages.first(where: { $0.id == stage }) else { return nil }
            return estimator.remaining(key: "\(repo)/\(stage)", done: row.done, total: row.total, now: now)
        }
    }

    /// The block the sidebar footer shows inline while a big run is on, nil when the slim bar is enough (or the shell is
    /// not connected: the footer then shows its connection note instead).
    public func inlineSection(now: Date) -> IndexActivitySection? {
        guard inlineLatched, phase == .loaded, !isDisconnected else {
            inlineHold.resolve(nil, now: now, grace: 0)
            return nil
        }
        // Between two steps the block may be missing for a moment: keep the last one for about a second.
        return inlineHold.resolve(sections(now: now).first { $0.kind == .indexing }, now: now)
    }

    /// How often the times in the popover must redraw; nil when nothing is running (the clock then stops).
    public func popoverTickInterval(now: Date) -> TimeInterval? {
        guard phase == .loaded, !isDisconnected else { return nil }
        return IndexActivityPresenter.tickInterval(sections: sections(now: now), now: now)
    }

    /// The same for the inline block, including the moment a held block is still on screen.
    public func inlineTickInterval(now: Date) -> TimeInterval? {
        guard phase == .loaded, !isDisconnected else { return nil }
        let shown = inlineSection(now: now)
        return IndexActivityPresenter.tickInterval(sections: shown.map { [$0] } ?? [], now: now, holding: inlineHold.isHolding)
    }

    /// `index.progress` moved: ask again, but not more often than the interval (a trailing ask follows, so the last
    /// state is never missed).
    public func progressMoved() {
        let interval = isPresented ? Self.openInterval : Self.idleInterval
        let wait = interval - now().timeIntervalSince(lastAsk)
        if wait <= 0 {
            refresh()
        } else if trailing == nil {
            trailing = Task { [weak self] in
                try? await Task.sleep(for: .seconds(wait))
                guard !Task.isCancelled else { return }
                self?.trailing = nil
                self?.refresh()
            }
        }
    }

    /// Asks the daemon. Calls that arrive while one is in flight are folded into one more ask afterwards, so a burst of
    /// progress events is a request at a time, never a pile.
    public func refresh() {
        guard inFlight == nil else {
            again = true
            return
        }
        guard let reader else {
            phase = .unavailable
            return
        }
        lastAsk = now()
        inFlight = Task { [weak self] in
            await self?.load(reader)
        }
    }

    private func load(_ reader: any IndexActivityReading) async {
        defer {
            inFlight = nil
            if again {
                again = false
                refresh()
            }
        }
        do {
            let result = try await reader.indexActivity(IndexActivityParams())
            repos = result.repos
            phase = .loaded
            learn(from: result.repos, now: now())
        } catch is CancellationError {
            return
        } catch {
            // A failed ask keeps what the popover already shows; only a first ask with nothing yet says unavailable.
            if repos.isEmpty { phase = .unavailable }
        }
    }

    /// Feeds the estimator with where each counted stage is, and decides whether the inline panel is earned.
    private func learn(from repos: [IndexActivityRepo], now: Date) {
        for repo in repos where repo.state == .indexing {
            for stage in repo.stages where stage.status == .running && stage.total > 0 {
                estimator.record(key: "\(repo.repoID)/\(stage.id)", done: stage.done, at: now)
            }
        }
        let focus = sections(now: now).first { $0.kind == .indexing }
        guard let focus else {
            inlineLatched = false
            return
        }
        guard !inlineLatched else { return }
        let slow = repos.first { $0.repoID == focus.id }.map { repo in
            repo.stages.contains { stage in
                stage.status == .running
                    && (estimator.remaining(key: "\(repo.repoID)/\(stage.id)", done: stage.done, total: stage.total, now: now) ?? 0)
                    > Self.largeWorkSeconds
            }
        } ?? false
        inlineLatched = focus.large || slow
    }
}

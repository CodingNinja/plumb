import Foundation
import Observation
import PlumbClient

/// The Timeline of one repository scope (APP_DESIGN 4.5.12, without the Change Report): `timeline.list` newest
/// first, a page at a time, then the `repo.changes` topic (snapshot, then `timeline.entry.added` deltas; a `.reset`
/// keeps what is shown until the fresh snapshot replaces it).
@MainActor
@Observable
public final class TimelineModel {
    public enum Phase: Equatable, Sendable {
        case loading
        case ready
        case failed(ShellError)
    }

    /// `limit` of every `timeline.list` page (S9, S10).
    public static let pageLimit: Int64 = 50

    public let scope: Scope
    public internal(set) var phase: Phase = .loading
    /// Entries newest first; the working tree entry (kind `working_tree`) is placed by the section builder.
    public internal(set) var entries: [TimelineEntry] = [] {
        didSet { if !growsAtTail { sectionCache = nil } }
    }
    /// True while an older page is being added at the end: the day groups then grow instead of being rebuilt.
    @ObservationIgnored private var growsAtTail = false
    public internal(set) var nextCursor: String?
    public internal(set) var isLoadingMore = false
    /// True from a `.reset` until the next snapshot: what is shown may be behind.
    public internal(set) var isStale = false
    /// Set when loading an earlier page failed; the list keeps what it has.
    public internal(set) var moreFailure: ShellError?

    /// How far back this repository's history is read; the end of the list says so and offers to read further.
    public let history: HistoryEdgeModel

    /// Set when the daemon reports the clone is shallow: the date the history starts (S-6). Nil until the wire carries it.
    public internal(set) var shallowSince: Date?
    /// Set when git could not read the history: git's own words. Nil until the wire carries it.
    public internal(set) var gitError: String?

    /// What the Timeline says above the day list; one at a time, the most pressing first.
    public enum HistoryNotice: Equatable {
        case gitError(String)
        case reading(done: Int, total: Int)
        case shallow(since: Date)
    }

    public var historyNotice: HistoryNotice? {
        if let gitError { return .gitError(gitError) }
        if let status = history.status, status.running || history.isRequesting {
            return .reading(done: Int(status.commits), total: Int(max(status.total, status.commits)))
        }
        if let shallowSince { return .shallow(since: shallowSince) }
        return nil
    }
    @ObservationIgnored let backend: any ShellBackend
    @ObservationIgnored var task: Task<Void, Never>?
    @ObservationIgnored var indexTask: Task<Void, Never>?
    @ObservationIgnored var loadedMeta: ResultMeta?
    @ObservationIgnored var awaitingSnapshot = false

    /// Repeats of a failed first load before the screen shows the error (see `DocumentsModel.automaticRetries`).
    public static let automaticRetries = 8

    /// The pause between automatic retries.
    public static let retryDelay: Duration = .seconds(2)

    @ObservationIgnored let retryClock: any Clock<Duration>

    public init(scope: Scope, backend: any ShellBackend, retryClock: any Clock<Duration> = ContinuousClock()) {
        self.scope = scope
        self.backend = backend
        self.retryClock = retryClock
        history = HistoryEdgeModel(repoID: scope.repoID, backend: backend)
        history.onFinished = { [weak self] in
            Task { try? await self?.loadFirstPage() }
        }
    }

    isolated deinit {
        task?.cancel()
        indexTask?.cancel()
    }

    public var hasMore: Bool { nextCursor != nil }

    // MARK: Lifecycle

    /// Starts loading and following the Timeline; safe to call twice.
    public func start() {
        guard task == nil else { return }
        history.start()
        task = Task { [weak self] in
            await self?.run()
        }
        indexTask = Task { [weak self] in
            await self?.followIndex()
        }
    }

    public func stop() {
        history.stop()
        task?.cancel()
        task = nil
        indexTask?.cancel()
        indexTask = nil
    }

    /// The history is read into the index in the background, and `repo.changes` announces only new commits: when an
    /// index run for this repository ends, the first page is read again.
    func followIndex() async {
        do {
            for try await update in backend.subscribe(.indexProgress(repoID: scope.repoID)) {
                if case let .event(.indexIdleV1(idle)) = update, idle.repoID == scope.repoID, phase == .ready {
                    try? await loadFirstPage()
                }
            }
        } catch {}
    }

    public func retry() {
        stop()
        phase = .loading
        start()
    }

    func run() async {
        var failures = 0
        while true {
            do {
                try await loadFirstPage()
                break
            } catch is CancellationError {
                return
            } catch {
                // A repository still on its first index answers `indexing`: not a failure, so the screen keeps
                // waiting quietly instead of running out of retries (b2-16).
                if ShellError(client: error).plumbCode != .indexing {
                    failures += 1
                }
                guard failures <= Self.automaticRetries else {
                    phase = .failed(ShellError(client: error))
                    break
                }
                do { try await retryClock.sleep(for: Self.retryDelay) } catch { return }
            }
        }
        do {
            for try await update in backend.subscribe(.repoChanges(scope)) {
                await handle(update)
            }
        } catch is CancellationError {
            return
        } catch {
            if phase != .ready {
                phase = .failed(ShellError(client: error))
            }
        }
    }

    func loadFirstPage() async throws {
        let page = try await backend.timelineList(TimelineListParams(scope: scope, limit: Self.pageLimit))
        entries = page.entries
        nextCursor = page.nextCursor
        loadedMeta = page.meta
        phase = .ready
    }

    /// The next, earlier page; a no-op while one is loading or when there is none.
    public func loadMore() async {
        guard let cursor = nextCursor, !isLoadingMore else { return }
        isLoadingMore = true
        moreFailure = nil
        defer { isLoadingMore = false }
        do {
            let page = try await backend.timelineList(TimelineListParams(scope: scope, cursor: cursor, limit: Self.pageLimit))
            let known = Set(entries.map(\.entryID))
            growsAtTail = true
            entries += page.entries.filter { !known.contains($0.entryID) }
            growsAtTail = false
            nextCursor = page.nextCursor
        } catch is CancellationError {
            return
        } catch {
            moreFailure = ShellError(client: error)
        }
    }

    func handle(_ update: ShellTopicUpdate) async {
        switch update {
        case let .snapshot(snapshot):
            guard case let .repoChanges(fresh) = snapshot else { return }
            awaitingSnapshot = false
            isStale = false
            if phase == .ready, fresh.meta == loadedMeta {
                return
            }
            entries = fresh.entries
            nextCursor = fresh.nextCursor
            loadedMeta = fresh.meta
            phase = .ready
        case let .event(data):
            guard !awaitingSnapshot else { return }
            apply(data)
        case .reset:
            awaitingSnapshot = true
            isStale = true
        }
    }

    func apply(_ data: EventData) {
        guard case let .timelineEntryAddedV1(entry) = data else { return }
        if let index = entries.firstIndex(where: { $0.entryID == entry.entryID }) {
            entries[index] = entry
        } else {
            let index = entries.firstIndex { $0.at < entry.at } ?? entries.endIndex
            entries.insert(entry, at: index)
        }
    }

    // MARK: Day groups

    /// What `sections(calendar:)` last built, and the entries it was built from.
    @ObservationIgnored fileprivate var sectionCache: (calendar: Calendar, count: Int, firstID: String?, lastID: String?, sections: [TimelineSection])?

    /// The day groups of `entries`, built once per change instead of on every redraw (TML-02). A page that only adds
    /// older entries is grouped on its own and joined to what is there; anything else rebuilds.
    func sections(calendar: Calendar) -> [TimelineSection] {
        if let cache = sectionCache, cache.calendar == calendar, cache.firstID == entries.first?.entryID {
            if cache.count == entries.count, cache.lastID == entries.last?.entryID { return cache.sections }
            if entries.count > cache.count, cache.count > 0, entries[cache.count - 1].entryID == cache.lastID {
                let grown = TimelineSections.append(to: cache.sections, entries: entries[cache.count...], calendar: calendar)
                sectionCache = (calendar, entries.count, cache.firstID, entries.last?.entryID, grown)
                return grown
            }
        }
        let built = TimelineSections.build(entries, calendar: calendar)
        sectionCache = (calendar, entries.count, entries.first?.entryID, entries.last?.entryID, built)
        return built
    }

    // MARK: Opening

    /// The document a line opens in the reader: its own, or for an entry's line its first document that still
    /// exists. Nil for a deleted document (the reader has nothing to show) and for a line without documents.
    func openRequest(for line: TimelineLine) -> DocumentOpening.Request? {
        switch line {
        case let .doc(_, change):
            return request(change)
        case let .entry(entry):
            return entry.docs.lazy.compactMap { self.request($0) }.first
        }
    }

    private func request(_ change: TimelineDocChange) -> DocumentOpening.Request? {
        guard change.change != .deleted else { return nil }
        return DocumentOpening.Request(repoID: scope.repoID, docUID: change.docUID, path: change.path)
    }
}

import Foundation
import Observation
import PlumbClient

/// One row of a basic list screen with an id that is unique in the list (the daemon's keys are not: the same
/// decision key can come from two documents).
public struct ListEntry<Row: Hashable & Sendable>: Identifiable, Hashable, Sendable {
    public let id: Int
    public let row: Row
}

/// One page of rows and the cursor of the next, from any paged list op.
public struct ListPage<Row: Hashable & Sendable>: Sendable {
    public var rows: [Row]
    public var next: String?
    /// The repository's index run, while one is still reading: an empty or short list may fill in when it ends.
    public var indexing: KnowledgeIndexing?

    public init(rows: [Row], next: String?, indexing: KnowledgeIndexing? = nil) {
        self.rows = rows
        self.next = next
        self.indexing = indexing
    }
}

/// How far the repository's index run has read, for the designed "still reading" state.
public struct KnowledgeIndexing: Equatable, Sendable {
    public var done: Int64
    public var total: Int64

    public init(done: Int64, total: Int64) {
        self.done = done
        self.total = total
    }

    init?(_ progress: IndexProgress?) {
        guard let progress else { return nil }
        self.init(done: progress.done, total: progress.total)
    }
}

/// The model behind the basic Systems, Decisions, Ideas and Findings screens (b2-11): the first page of a list op, a
/// "Load more" for the next, and a fresh first page when the repository's index run ends. Plain on purpose; the
/// designed screens (APP_DESIGN 4.5.x) bring their own models and reuse the list ops.
@MainActor
@Observable
public final class KnowledgeListModel<Row: Hashable & Sendable> {
    public enum Phase: Equatable, Sendable {
        case loading
        case ready
        case failed(ShellError)
    }

    public typealias Fetch = @Sendable (_ cursor: String?) async throws -> ListPage<Row>

    public let repoID: String
    public internal(set) var phase: Phase = .loading
    public internal(set) var entries: [ListEntry<Row>] = []
    public internal(set) var nextCursor: String?
    public internal(set) var isLoadingMore = false
    /// How many times the first page was read: a detail pane reads again when it changes (an index run ended).
    public internal(set) var reloads = 0
    /// Set when loading a later page failed; the list keeps what it has.
    public internal(set) var moreFailure: ShellError?
    /// Set while the repository's index is still reading and the list has nothing yet (the screen says so instead of
    /// "nothing here"); cleared when rows arrive or the run ends.
    public internal(set) var indexing: KnowledgeIndexing?
    /// True while Plumb can't be reached: the rows stay as last loaded (the narrow column says so with Reconnect Now),
    /// and a first load that can't reach Plumb keeps trying quietly until it answers.
    public internal(set) var isOffline = false

    /// Repeats of a failed first load before the screen shows the error (the daemon may still be starting).
    public static var automaticRetries: Int { 8 }
    public static var retryDelay: Duration { .seconds(2) }

    @ObservationIgnored private let backend: any ShellBackend
    @ObservationIgnored private let fetch: Fetch
    @ObservationIgnored private let retryClock: any Clock<Duration>
    /// Rows the model reads on its own after the first page (0: only "Load more" reads further). The designed screens
    /// group and filter what they hold, so they read the rest of a list of a few thousand rows at once.
    @ObservationIgnored private let autoLoadLimit: Int
    @ObservationIgnored private var task: Task<Void, Never>?
    @ObservationIgnored private var indexTask: Task<Void, Never>?
    @ObservationIgnored private var nextID = 0

    public init(
        repoID: String, backend: any ShellBackend, retryClock: any Clock<Duration> = ContinuousClock(), autoLoadLimit: Int = 0,
        fetch: @escaping Fetch
    ) {
        self.repoID = repoID
        self.backend = backend
        self.retryClock = retryClock
        self.autoLoadLimit = autoLoadLimit
        self.fetch = fetch
    }

    isolated deinit {
        task?.cancel()
        indexTask?.cancel()
    }

    public var hasMore: Bool { nextCursor != nil }

    public func start() {
        guard task == nil else { return }
        task = Task { [weak self] in await self?.run() }
        indexTask = Task { [weak self] in await self?.followIndex() }
    }

    public func stop() {
        task?.cancel()
        task = nil
        indexTask?.cancel()
        indexTask = nil
    }

    public func retry() {
        stop()
        // With rows on screen they stay (offline keeps what was last loaded); only an empty list shows "loading".
        if entries.isEmpty { phase = .loading }
        start()
    }

    /// Reconnect Now of the offline state: tries at once instead of waiting for the next quiet attempt.
    public func reconnect() { retry() }

    /// True when the failure is "Plumb is not answering" rather than a problem with the request.
    static func isUnreachable(_ error: ShellError) -> Bool {
        error.messageKey == ShellError.ClientKey.connectionLost || error.plumbCode == .unavailable
    }

    func run() async {
        var failures = 0
        while true {
            do {
                try await loadFirstPage()
                return
            } catch is CancellationError {
                return
            } catch {
                // A repository still on its first index answers `indexing`: not a failure, so the screen keeps
                // waiting quietly instead of running out of retries (b2-16).
                let failure = ShellError(client: error)
                if failure.plumbCode == .indexing {
                    indexing = KnowledgeIndexing(done: Int64(failure.details["done"] ?? "") ?? 0, total: Int64(failure.details["total"] ?? "") ?? 0)
                    isOffline = false
                } else if Self.isUnreachable(failure) {
                    // Plumb isn't running: say so (with Reconnect Now) and keep trying, never "failed".
                    isOffline = true
                } else {
                    failures += 1
                }
                guard failures <= Self.automaticRetries else {
                    phase = .failed(ShellError(client: error))
                    return
                }
                do { try await retryClock.sleep(for: Self.retryDelay) } catch { return }
            }
        }
    }

    /// A finished index run changes what the list holds: read the first page again.
    func followIndex() async {
        do {
            for try await update in backend.subscribe(.indexProgress(repoID: repoID)) {
                if case let .event(.indexIdleV1(idle)) = update, idle.repoID == repoID, phase == .ready || indexing != nil {
                    await refreshFirstPage()
                }
            }
        } catch {
            // The live feed dropped: Plumb stopped answering. Say so, then read again once it is back.
            guard !(error is CancellationError) else { return }
            if Self.isUnreachable(ShellError(client: error)) { isOffline = true }
        }
    }

    /// Reads the first page again; when Plumb doesn't answer the rows stay and the model says it is offline.
    private func refreshFirstPage() async {
        do { try await loadFirstPage() } catch {
            if Self.isUnreachable(ShellError(client: error)) { isOffline = true }
        }
    }

    func loadFirstPage() async throws {
        let page = try await fetch(nil)
        nextID = 0
        entries = page.rows.map(entry)
        nextCursor = page.next
        moreFailure = nil
        indexing = entries.isEmpty ? page.indexing : nil
        isOffline = false
        phase = .ready
        reloads += 1
        while hasMore, entries.count < autoLoadLimit, moreFailure == nil, !Task.isCancelled {
            await loadMore()
        }
    }

    /// The next page; a no-op while one is loading or when there is none.
    public func loadMore() async {
        guard let cursor = nextCursor, !isLoadingMore else { return }
        isLoadingMore = true
        moreFailure = nil
        defer { isLoadingMore = false }
        do {
            let page = try await fetch(cursor)
            entries += page.rows.map(entry)
            nextCursor = page.next
        } catch is CancellationError {
            return
        } catch {
            moreFailure = ShellError(client: error)
            if let failure = moreFailure, Self.isUnreachable(failure) { isOffline = true }
        }
    }

    private func entry(_ row: Row) -> ListEntry<Row> {
        defer { nextID += 1 }
        return ListEntry(id: nextID, row: row)
    }
}

/// The fetchers of the basic screens: one page of the daemon's list op for a scope.
public enum KnowledgeFetch {
    /// `limit` of every page (S9, S10).
    public static let pageLimit: Int64 = 50
    /// The page size and the most rows read on their own of the designed screens (the op's own maximum is 200).
    public static let designedPageLimit: Int64 = 200
    public static let designedAutoLoad = 5000

    public static func systems(scope: Scope, backend: any ShellBackend, limit: Int64 = pageLimit) -> KnowledgeListModel<SystemRow>.Fetch {
        { cursor in
            let page = try await backend.systemsList(SystemsListParams(scope: scope, cursor: cursor, limit: limit))
            return ListPage(rows: page.systems, next: page.nextCursor)
        }
    }

    public static func decisions(scope: Scope, backend: any ShellBackend, limit: Int64 = pageLimit) -> KnowledgeListModel<DecisionRow>.Fetch {
        { cursor in
            let page = try await backend.decisionsList(DecisionsListParams(scope: scope, cursor: cursor, limit: limit))
            return ListPage(rows: page.decisions, next: page.nextCursor, indexing: KnowledgeIndexing(page.meta.indexing))
        }
    }

    public static func ideas(scope: Scope, backend: any ShellBackend, limit: Int64 = pageLimit) -> KnowledgeListModel<IdeaRow>.Fetch {
        { cursor in
            let page = try await backend.ideasList(IdeasListParams(scope: scope, cursor: cursor, limit: limit))
            return ListPage(rows: page.ideas, next: page.nextCursor, indexing: KnowledgeIndexing(page.meta.indexing))
        }
    }

    /// The detail of one system, by key.
    public static func systemDetail(scope: Scope, backend: any ShellBackend) -> KnowledgeDetailModel<SystemsGetResult>.Fetch {
        { key in try await backend.systemsGet(SystemsGetParams(scope: scope, key: key)) }
    }

    /// The detail of one decision, by key.
    public static func decisionDetail(scope: Scope, backend: any ShellBackend) -> KnowledgeDetailModel<DecisionsGetResult>.Fetch {
        { key in try await backend.decisionsGet(DecisionsGetParams(scope: scope, key: key)) }
    }

    public static func directives(scope: Scope, backend: any ShellBackend) -> KnowledgeListModel<DirectiveRow>.Fetch {
        { cursor in
            let page = try await backend.directivesList(DirectivesListParams(scope: scope, cursor: cursor, limit: pageLimit))
            return ListPage(rows: page.directives, next: page.nextCursor)
        }
    }

    public static func stacks(scope: Scope, backend: any ShellBackend) -> KnowledgeListModel<StackRow>.Fetch {
        { cursor in
            let page = try await backend.stacksList(StacksListParams(scope: scope, cursor: cursor, limit: pageLimit))
            return ListPage(rows: page.stacks, next: page.nextCursor)
        }
    }

    public static func findings(scope: Scope, backend: any ShellBackend) -> KnowledgeListModel<FindingRow>.Fetch {
        { cursor in
            let page = try await backend.findingsPage(FindingsListParams(scope: scope, cursor: cursor, limit: pageLimit))
            return ListPage(rows: page.findings, next: page.nextCursor)
        }
    }
}

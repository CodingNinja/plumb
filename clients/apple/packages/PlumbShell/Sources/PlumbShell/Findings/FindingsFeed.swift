import Foundation
import Observation
import PlumbClient

/// What a Findings screen reads from `findings.list`: pages of rows for the states and severities asked for (the daemon
/// filters those two; category and basis are narrowed on the client). The first page shows at once and the model keeps
/// reading pages up to `autoLoadLimit` rows, so a repository with thousands of findings stays responsive and the screen
/// can group what it holds. A new query or a finished index run reads the first page again and keeps the rows on
/// screen until it lands (no flash of "Loading").
@MainActor
@Observable
final class FindingsFeed {
    enum Phase: Equatable, Sendable {
        case loading
        /// The repository's first index is still running; the screen waits and says so (b2-16).
        case indexing(done: Int64, total: Int64)
        case ready
        case failed(ShellError)
    }

    struct Query: Hashable, Sendable {
        var states: [FindingState]
        var severities: [Severity]
    }

    static var pageLimit: Int64 { 200 }
    static var autoLoadLimit: Int { 5000 }
    static var automaticRetries: Int { 8 }
    static var retryDelay: Duration { .seconds(2) }

    private(set) var phase: Phase = .loading
    private(set) var rows: [FindingRow] = []
    private(set) var counts: FindingCounts?
    private(set) var checkedAt: Date?
    /// Plumb is still reading or checking, so an empty list is not yet good news ("nothing needs you" must wait).
    private(set) var stillChecking = false
    private(set) var nextCursor: String?
    private(set) var isLoadingMore = false
    private(set) var moreFailure: ShellError?
    /// Bumped each time `rows` change, so a model can rebuild what it derives from them once.
    private(set) var revision = 0
    var query: Query {
        didSet { if query != oldValue, started { reload() } }
    }

    @ObservationIgnored var onChange: (@MainActor () -> Void)?
    @ObservationIgnored private let scope: Scope
    @ObservationIgnored private let backend: any ShellBackend
    @ObservationIgnored private let retryClock: any Clock<Duration>
    @ObservationIgnored private var task: Task<Void, Never>?
    @ObservationIgnored private var indexTask: Task<Void, Never>?
    @ObservationIgnored private var generation = 0
    @ObservationIgnored private var started = false

    init(scope: Scope, backend: any ShellBackend, query: Query, retryClock: any Clock<Duration> = ContinuousClock()) {
        self.scope = scope
        self.backend = backend
        self.query = query
        self.retryClock = retryClock
    }

    isolated deinit {
        task?.cancel()
        indexTask?.cancel()
    }

    var hasMore: Bool { nextCursor != nil }

    func start() {
        guard !started else { return }
        started = true
        reload()
        indexTask = Task { [weak self] in await self?.followIndex() }
    }

    func stop() {
        started = false
        task?.cancel()
        task = nil
        indexTask?.cancel()
        indexTask = nil
    }

    /// Reads the first page again. The rows on screen stay until it lands.
    func reload() {
        task?.cancel()
        generation += 1
        let mine = generation
        if rows.isEmpty, phase != .ready { phase = .loading }
        task = Task { [weak self] in await self?.run(generation: mine) }
    }

    func retry() {
        phase = .loading
        reload()
    }

    /// Replaces rows with `rows` at once (an optimistic judgment); the next read makes them true again.
    func replaceRows(_ rows: [FindingRow]) {
        self.rows = rows
        changed()
    }

    private func changed() {
        revision += 1
        onChange?()
    }

    private func run(generation mine: Int) async {
        var failures = 0
        while !Task.isCancelled {
            do {
                try await loadFirstPage(generation: mine)
                return
            } catch is CancellationError {
                return
            } catch {
                guard mine == generation else { return }
                let failure = ShellError(client: error)
                if failure.plumbCode == .indexing {
                    phase = .indexing(done: Int64(failure.details["done"] ?? "") ?? 0, total: Int64(failure.details["total"] ?? "") ?? 0)
                } else {
                    failures += 1
                }
                if failures > Self.automaticRetries {
                    phase = .failed(failure)
                    return
                }
                do { try await retryClock.sleep(for: Self.retryDelay) } catch { return }
            }
        }
    }

    private func params(cursor: String?) -> FindingsListParams {
        FindingsListParams(scope: scope, states: query.states, severities: query.severities.isEmpty ? nil : query.severities, cursor: cursor, limit: Self.pageLimit)
    }

    private func loadFirstPage(generation mine: Int) async throws {
        let page = try await backend.findingsPage(params(cursor: nil))
        guard mine == generation else { throw CancellationError() }
        rows = page.findings
        counts = page.counts
        checkedAt = page.meta.indexedAt
        stillChecking = page.meta.stale || page.meta.indexing != nil
        nextCursor = page.nextCursor
        moreFailure = nil
        if let indexing = page.meta.indexing, page.findings.isEmpty {
            phase = .indexing(done: indexing.done, total: indexing.total)
        } else {
            phase = .ready
        }
        changed()
        while hasMore, rows.count < Self.autoLoadLimit, moreFailure == nil, mine == generation {
            await loadMore(generation: mine)
        }
    }

    /// The next page; a no-op while one is loading or when there is none.
    func loadMore() async { await loadMore(generation: generation) }

    private func loadMore(generation mine: Int) async {
        guard let cursor = nextCursor, !isLoadingMore else { return }
        isLoadingMore = true
        moreFailure = nil
        defer { isLoadingMore = false }
        do {
            let page = try await backend.findingsPage(params(cursor: cursor))
            guard mine == generation else { return }
            rows += page.findings
            nextCursor = page.nextCursor
            changed()
        } catch is CancellationError {
            return
        } catch {
            moreFailure = ShellError(client: error)
        }
    }

    /// A finished index run changes what the list holds; progress changes the indexing note.
    private func followIndex() async {
        do {
            for try await update in backend.subscribe(.indexProgress(repoID: scope.repoID)) {
                switch update {
                case let .event(.indexIdleV1(idle)) where idle.repoID == scope.repoID:
                    switch phase {
                    case .ready, .indexing: reload()
                    default: break
                    }
                default:
                    break
                }
            }
        } catch {}
    }
}

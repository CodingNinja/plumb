import Foundation
import PlumbClient
@testable import PlumbShell
import Synchronization

/// A `ShellBackend` for menu bar tests: the test owns the topic snapshots and pushes deltas by hand, and every
/// `repos.setWatching` call is recorded.
final class MenuBarTestBackend: ShellBackend, Sendable {
    private struct State {
        var repos: [RepoRow]
        var today: TodaySummary
        var summaries: [String: ReposSummary] = [:]
        var continuations: [String: AsyncThrowingStream<ShellTopicUpdate, any Error>.Continuation] = [:]
        var watching: [ReposSetWatchingParams] = []
        var failWatching = false
        /// What `today.list` answers for NEEDS YOU, and whether it fails instead (pp-14 tests).
        var queue: [TodayItem] = []
        var failQueue = false
        var listCalls = 0
    }

    private let state: Mutex<State>

    init(repos: [RepoRow], today: TodaySummary, summaries: [ReposSummary] = []) {
        state = Mutex(State(
            repos: repos, today: today,
            summaries: Dictionary(uniqueKeysWithValues: summaries.map { ($0.scope.repoID, $0) })
        ))
    }

    var watching: [ReposSetWatchingParams] { state.withLock { $0.watching } }

    func setQueue(_ items: [TodayItem]) {
        state.withLock { $0.queue = items }
    }

    func failQueue(_ fail: Bool) {
        state.withLock { $0.failQueue = fail }
    }

    var listCalls: Int { state.withLock { $0.listCalls } }

    func failWatching(_ fail: Bool) {
        state.withLock { $0.failWatching = fail }
    }

    func isSubscribed(_ key: String) -> Bool {
        state.withLock { $0.continuations[key] != nil }
    }

    /// Ends one subscription with an error, as a stopped backend does.
    func finish(_ key: String, throwing error: any Error) {
        state.withLock { $0.continuations[key] }?.finish(throwing: error)
    }

    func push(_ update: ShellTopicUpdate, to key: String) {
        _ = state.withLock { $0.continuations[key] }?.yield(update)
    }

    func subscribe(_ topic: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
        let (stream, continuation) = AsyncThrowingStream<ShellTopicUpdate, any Error>.makeStream()
        let snapshot: TopicSnapshot? = state.withLock { state in
            switch topic {
            case .repos:
                state.continuations["repos"] = continuation
                return .repos(ReposListResult(repos: state.repos, meta: MenuBarFixtures.meta))
            case .today:
                state.continuations["today"] = continuation
                return .today(state.today)
            case let .reposSummary(scope):
                state.continuations["summary.\(scope.repoID)"] = continuation
                return state.summaries[scope.repoID].map { .reposSummary($0) }
            default:
                return nil
            }
        }
        if let snapshot { continuation.yield(.snapshot(snapshot)) }
        return stream
    }

    func reposSetWatching(_ params: ReposSetWatchingParams) async throws -> WatchingResult {
        let fail = state.withLock { state -> Bool in
            state.watching.append(params)
            return state.failWatching
        }
        if fail { throw ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true) }
        return WatchingResult(paused: params.paused, repoIds: params.repoID.map { [$0] } ?? [])
    }

    private func unsupported() -> ShellError {
        ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: false)
    }

    func reposList(_: ReposListParams) async throws -> ReposListResult { throw unsupported() }
    func reposSummary(_: ReposSummaryParams) async throws -> ReposSummary { throw unsupported() }
    func reposReconcile(_: ReposReconcileParams) async throws -> ReconcileResult { throw unsupported() }
    func scopesList(_: ScopesListParams) async throws -> ScopesListResult { throw unsupported() }
    func todayGet(_: TodayGetParams) async throws -> TodaySummary { throw unsupported() }
    func todayList(_ params: TodayListParams) async throws -> TodayListResult {
        let (items, fail) = state.withLock { state -> ([TodayItem], Bool) in
            state.listCalls += 1
            return (state.queue, state.failQueue)
        }
        if fail { throw ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true) }
        return TodayListResult(section: params.section, items: items, meta: MenuBarFixtures.meta)
    }
    func todayAck(_: TodayAckParams) async throws -> JudgmentResult { throw unsupported() }
    func findingsList(_: FindingsListParams) async throws -> FindingsListResult { throw unsupported() }
    func findingsGet(_: FindingsGetParams) async throws -> FindingDetail { throw unsupported() }
    func findingsSetState(_: FindingsSetStateParams) async throws -> JudgmentResult { throw unsupported() }
    func judgmentsUndo(_: JudgmentsUndoParams) async throws -> JudgmentResult { throw unsupported() }
    func documentsAnnotate(_: DocumentsAnnotateParams) async throws -> JudgmentResult { throw unsupported() }
}

enum MenuBarFixtures {
    static let now = Date(timeIntervalSince1970: 1_761_209_400)
    static let meta = ResultMeta(snapshotID: "snap_1", generation: 1, indexedAt: now, stale: false)

    static func repo(
        _ id: String, health: RepoHealth = .calm, state: RepoState = .ready, needs: Int64 = 0,
        top: TodayItemRef? = nil, live: LiveSessionRef? = nil, indexedAgo: TimeInterval? = nil, root: String? = nil
    ) -> RepoRow {
        RepoRow(
            repoID: id, name: id, health: health, state: state, needsYouCount: needs, topItem: top, liveSession: live,
            localRoot: root, lastIndexedAt: indexedAgo.map { now.addingTimeInterval(-$0) }
        )
    }

    static func today(needs: Int64 = 3, overnight: Int64 = 9) -> TodaySummary {
        TodaySummary(
            repoID: nil,
            headline: TodayHeadline(
                template: .mostlyInPlumb, text: "wire", counts: ["needs_you": needs, "resolved_overnight": overnight]
            ),
            chips: TodayChips(sessions: 0, findings: 0, newDocs: 0, proposals: 0, conflicts: 0),
            needsYouCount: needs, laterCount: 0, resolvedWeek: ResolvedCount(total: 0, automatic: 0),
            quietStart: [], ai: AIAvailability(available: true), meta: meta
        )
    }

    static func summary(
        _ id: String, docs: Int64 = 148, review: Int64 = 4, broken: Int64 = 0, indexedAgo: TimeInterval = 120,
        companion: String? = "iPad"
    ) -> ReposSummary {
        ReposSummary(
            scope: Scope(repoID: id, kind: .default),
            counts: SidebarCounts(
                today: 0, systems: 0, decisions: 0, ideas: 0, documents: docs, agentContext: 0, agentsLive: 0, findings: 0,
                safeToArchive: 0, conflicts: 0, agentFiles: 0
            ),
            index: IndexFooter(activity: .idle, done: 0, total: 0),
            menuBar: MenuBarStats(documents: docs, awaitingReview: review, brokenRefs: broken),
            lastIndexedAt: now.addingTimeInterval(-indexedAgo), watchingPaused: false,
            companionConnected: companion != nil, companionName: companion, meta: meta
        )
    }
}

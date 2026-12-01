import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization

/// A `ShellBackend` for the Documents and Timeline models: the test owns the answers and pushes topic updates by
/// hand. Everything else is unsupported (the protocol-extension defaults answer the two list reads when unset).
final class LibraryTestBackend: ShellBackend, Sendable {
    private struct State {
        var documents: Result<DocumentsListResult, ShellError>
        var pages: [String?: TimelineListResult] = [:]
        var timelineFailure: ShellError?
        var continuations: [String: AsyncThrowingStream<ShellTopicUpdate, any Error>.Continuation] = [:]
        var timelineCalls: [TimelineListParams] = []
        var documentsCalls = 0
    }

    private let state: Mutex<State>

    init(documents: DocumentsListResult = LibraryFixtures.documents([]), timeline: TimelineListResult = LibraryFixtures.timeline([])) {
        state = Mutex(State(documents: .success(documents), pages: [nil: timeline]))
    }

    var timelineCalls: [TimelineListParams] { state.withLock { $0.timelineCalls } }
    var documentsCalls: Int { state.withLock { $0.documentsCalls } }

    func setDocuments(_ result: Result<DocumentsListResult, ShellError>) {
        state.withLock { $0.documents = result }
    }

    /// The page answered for `cursor` (nil is the first page).
    func setTimeline(_ result: TimelineListResult, cursor: String? = nil) {
        state.withLock { $0.pages[cursor] = result }
    }

    func failTimeline(_ error: ShellError?) {
        state.withLock { $0.timelineFailure = error }
    }

    /// Every subscription takes the topic's name; the last one wins.
    func isSubscribed(_ topic: Topic) -> Bool {
        state.withLock { $0.continuations[topic.rawValue] != nil }
    }

    func push(_ update: ShellTopicUpdate, to topic: Topic) {
        _ = state.withLock { $0.continuations[topic.rawValue] }?.yield(update)
    }

    func fail(topic: Topic, with error: ShellError) {
        _ = state.withLock { $0.continuations[topic.rawValue] }?.finish(throwing: error)
    }

    func documentsList(_: DocumentsListParams) async throws -> DocumentsListResult {
        try state.withLock { state in
            state.documentsCalls += 1
            return try state.documents.get()
        }
    }

    func timelineList(_ params: TimelineListParams) async throws -> TimelineListResult {
        try state.withLock { state in
            state.timelineCalls.append(params)
            if let failure = state.timelineFailure {
                throw failure
            }
            guard let page = state.pages[params.cursor] else {
                throw ShellError(plumbCode: .notFound, messageKey: "error.not_found.cursor", retryable: false)
            }
            return page
        }
    }

    func subscribe(_ topic: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
        let (stream, continuation) = AsyncThrowingStream<ShellTopicUpdate, any Error>.makeStream()
        let name = topic.topic.rawValue
        let snapshot: TopicSnapshot? = state.withLock { state in
            state.continuations[name] = continuation
            switch topic {
            case .documentsList: return (try? state.documents.get()).map { .documentsList($0) }
            case .repoChanges: return state.timelineFailure == nil ? state.pages[nil].map { .repoChanges($0) } : nil
            default: return nil
            }
        }
        if let snapshot {
            continuation.yield(.snapshot(snapshot))
        }
        return stream
    }

    func reposList(_: ReposListParams) async throws -> ReposListResult {
        throw unsupported
    }

    func reposSummary(_: ReposSummaryParams) async throws -> ReposSummary {
        throw unsupported
    }

    func reposReconcile(_: ReposReconcileParams) async throws -> ReconcileResult {
        throw unsupported
    }

    func reposSetWatching(_: ReposSetWatchingParams) async throws -> WatchingResult {
        throw unsupported
    }

    func scopesList(_: ScopesListParams) async throws -> ScopesListResult {
        throw unsupported
    }

    func todayGet(_: TodayGetParams) async throws -> TodaySummary {
        throw unsupported
    }

    func todayList(_: TodayListParams) async throws -> TodayListResult {
        throw unsupported
    }

    func todayAck(_: TodayAckParams) async throws -> JudgmentResult {
        throw unsupported
    }

    func findingsList(_: FindingsListParams) async throws -> FindingsListResult {
        throw unsupported
    }

    func findingsGet(_: FindingsGetParams) async throws -> FindingDetail {
        throw unsupported
    }

    func findingsSetState(_: FindingsSetStateParams) async throws -> JudgmentResult {
        throw unsupported
    }

    func judgmentsUndo(_: JudgmentsUndoParams) async throws -> JudgmentResult {
        throw unsupported
    }

    func documentsAnnotate(_: DocumentsAnnotateParams) async throws -> JudgmentResult {
        throw unsupported
    }

    private var unsupported: ShellError {
        ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: false)
    }
}

enum LibraryFixtures {
    static let day = Date(timeIntervalSince1970: 1_800_000_000)
    static let meta = ResultMeta(snapshotID: "snap_1", generation: 1, indexedAt: day, stale: false)
    static let scope = Scope(repoID: "r_1", kind: .default)

    static func meta(_ generation: Int64) -> ResultMeta {
        ResultMeta(snapshotID: "snap_\(generation)", generation: generation, indexedAt: day, stale: false)
    }

    static func row(_ path: String, uid: String? = nil, title: String? = nil, kind: String = "markdown") -> DocumentRow {
        DocumentRow(docUID: uid ?? "d_\(path)", path: path, title: title ?? path, kind: kind, sizeBytes: 100)
    }

    static func documents(_ rows: [DocumentRow], meta: ResultMeta = LibraryFixtures.meta, next: String? = nil) -> DocumentsListResult {
        DocumentsListResult(items: rows, nextCursor: next, meta: meta)
    }

    static func entry(
        _ id: String,
        kind: String = "commit",
        at: Date = LibraryFixtures.day,
        subject: String = "Change",
        docs: [TimelineDocChange] = []
    ) -> TimelineEntry {
        TimelineEntry(
            entryID: id, kind: kind, at: at,
            commit: kind == "commit" ? TimelineCommit(oid: "abcdef0123456789", subject: subject, author: ActorInfo(kind: .human, name: "Dana")) : nil,
            docs: docs
        )
    }

    static func change(_ path: String, _ kind: CommitChange = .modified) -> TimelineDocChange {
        TimelineDocChange(docUID: "d_\(path)", path: path, change: kind)
    }

    static func timeline(_ entries: [TimelineEntry], meta: ResultMeta = LibraryFixtures.meta, next: String? = nil) -> TimelineListResult {
        TimelineListResult(entries: entries, nextCursor: next, meta: meta)
    }
}

/// Drives a model's quiet retries: advances the manual clock whenever the model is waiting on it, until `condition`
/// holds (30 s of real time at most; no real sleeping in the code under test).
@MainActor
func settle(_ clock: ManualClock, _ seconds: Double = 60, _ condition: () -> Bool) async -> Bool {
    await eventually(seconds) {
        if clock.sleepers > 0 { clock.advance(by: .seconds(2)) }
        return condition()
    }
}

/// A clock whose sleeps end at once: a model's retry loop runs without waiting (the retries still happen in order).
struct ImmediateClock: Clock {
    struct Instant: InstantProtocol {
        var offset: Duration
        static func < (lhs: Instant, rhs: Instant) -> Bool { lhs.offset < rhs.offset }
        func advanced(by duration: Duration) -> Instant { Instant(offset: offset + duration) }
        func duration(to other: Instant) -> Duration { other.offset - offset }
    }

    var now: Instant { Instant(offset: .zero) }
    var minimumResolution: Duration { .zero }

    func sleep(until _: Instant, tolerance _: Duration? = nil) async throws {
        try Task.checkCancellation()
    }
}

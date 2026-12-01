import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization

/// A backend whose judgment writes fail with "the helper is not answering" while `failing` is true, and otherwise go to the
/// fixture backend. Reads always go to the fixture.
final class FailingWritesBackend: ShellBackend, Sendable {
    private let inner: FixtureShellBackend
    private let state = Mutex((failing: true, writes: 0))

    init(wrapping inner: FixtureShellBackend) {
        self.inner = inner
        inner.stubJudgment(JudgmentResult(judgmentID: "j_retry", applied: []))
    }

    var failing: Bool {
        get { state.withLock { $0.failing } }
        set { state.withLock { $0.failing = newValue } }
    }

    /// Writes that reached the backend, failed or not.
    var writeCount: Int { state.withLock { $0.writes } }

    private func write<T>(_ body: () async throws -> T) async throws -> T {
        let fail = state.withLock { state -> Bool in
            state.writes += 1
            return state.failing
        }
        if fail { throw ShellError.connectionLost }
        return try await body()
    }

    func reposList(_ params: ReposListParams) async throws -> ReposListResult { try await inner.reposList(params) }
    func reposSummary(_ params: ReposSummaryParams) async throws -> ReposSummary { try await inner.reposSummary(params) }
    func reposReconcile(_ params: ReposReconcileParams) async throws -> ReconcileResult { try await inner.reposReconcile(params) }
    func reposSetWatching(_ params: ReposSetWatchingParams) async throws -> WatchingResult { try await inner.reposSetWatching(params) }
    func scopesList(_ params: ScopesListParams) async throws -> ScopesListResult { try await inner.scopesList(params) }
    func todayGet(_ params: TodayGetParams) async throws -> TodaySummary { try await inner.todayGet(params) }
    func todayList(_ params: TodayListParams) async throws -> TodayListResult { try await inner.todayList(params) }
    func todayAck(_ params: TodayAckParams) async throws -> JudgmentResult { try await write { try await inner.todayAck(params) } }
    func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult { try await inner.findingsList(params) }
    func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail { try await inner.findingsGet(params) }
    func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult {
        try await write { try await inner.findingsSetState(params) }
    }

    func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult { try await inner.judgmentsUndo(params) }
    func documentsAnnotate(_ params: DocumentsAnnotateParams) async throws -> JudgmentResult {
        try await write { try await inner.documentsAnnotate(params) }
    }

    func subscribe(_ topic: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> { inner.subscribe(topic) }
}

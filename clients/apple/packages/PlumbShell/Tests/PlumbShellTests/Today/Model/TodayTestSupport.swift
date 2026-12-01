import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization

/// A `ShellBackend` for Today tests: the test owns the answers of today.get / today.list and pushes snapshots,
/// deltas and resets into the topics by hand, so every ordering is exact.
final class ScriptedTodayBackend: ShellBackend, Sendable {
    private struct State {
        var summary: TodaySummary
        var lists: [String: [TodayItem]] = [:]
        var listCalls: [TodayListParams] = []
        var continuations: [String: AsyncThrowingStream<ShellTopicUpdate, any Error>.Continuation] = [:]
        var repos: ReposListResult?
    }

    private let state: Mutex<State>

    init(summary: TodaySummary, needsYou: [TodayItem] = [], later: [TodayItem] = [], resolved: [TodayItem] = [], repos: ReposListResult? = nil) {
        state = Mutex(State(
            summary: summary,
            lists: ["needs_you": needsYou, "later": later, "resolved": resolved],
            repos: repos
        ))
    }

    var summary: TodaySummary {
        get { state.withLock { $0.summary } }
        set { state.withLock { $0.summary = newValue } }
    }

    func setList(_ section: TodaySection, _ items: [TodayItem]) {
        state.withLock { $0.lists[section.rawValue] = items }
    }

    var listCalls: [TodayListParams] { state.withLock { $0.listCalls } }

    /// Pushes one update into the subscription of `topic` (it must have been opened).
    func push(_ update: ShellTopicUpdate, to topic: Topic = .today) {
        _ = state.withLock { $0.continuations[topic.rawValue] }?.yield(update)
    }

    func event(_ data: EventData) {
        push(.event(data))
    }

    func isSubscribed(_ topic: Topic) -> Bool {
        state.withLock { $0.continuations[topic.rawValue] != nil }
    }

    private func unsupported() -> ShellError {
        ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: false)
    }

    func todayGet(_: TodayGetParams) async throws -> TodaySummary {
        summary
    }

    func todayList(_ params: TodayListParams) async throws -> TodayListResult {
        let items = state.withLock { state -> [TodayItem] in
            state.listCalls.append(params)
            return state.lists[params.section.rawValue] ?? []
        }
        let chips = params.chips ?? []
        let kept = chips.isEmpty ? items : items.filter { item in chips.contains { $0.includes(item.kind) } }
        let meta = summary.meta
        return TodayListResult(section: params.section, items: kept, meta: meta)
    }

    func subscribe(_ topic: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
        let (stream, continuation) = AsyncThrowingStream<ShellTopicUpdate, any Error>.makeStream()
        let snapshot: TopicSnapshot? = state.withLock { state in
            state.continuations[topic.topic.rawValue] = continuation
            switch topic {
            case .today: return .today(state.summary)
            case .repos: return state.repos.map { .repos($0) }
            default: return nil
            }
        }
        if let snapshot {
            continuation.yield(.snapshot(snapshot))
        }
        return stream
    }

    func reposList(_: ReposListParams) async throws -> ReposListResult {
        throw unsupported()
    }

    func reposSummary(_: ReposSummaryParams) async throws -> ReposSummary {
        throw unsupported()
    }

    func reposReconcile(_: ReposReconcileParams) async throws -> ReconcileResult {
        throw unsupported()
    }

    func reposSetWatching(_: ReposSetWatchingParams) async throws -> WatchingResult {
        throw unsupported()
    }

    func scopesList(_: ScopesListParams) async throws -> ScopesListResult {
        throw unsupported()
    }

    func todayAck(_: TodayAckParams) async throws -> JudgmentResult {
        throw unsupported()
    }

    func findingsList(_: FindingsListParams) async throws -> FindingsListResult {
        throw unsupported()
    }

    func findingsGet(_: FindingsGetParams) async throws -> FindingDetail {
        throw unsupported()
    }

    func findingsSetState(_: FindingsSetStateParams) async throws -> JudgmentResult {
        throw unsupported()
    }

    func judgmentsUndo(_: JudgmentsUndoParams) async throws -> JudgmentResult {
        throw unsupported()
    }

    func documentsAnnotate(_: DocumentsAnnotateParams) async throws -> JudgmentResult {
        throw unsupported()
    }
}

enum TodayFixtures {
    static let day = Date(timeIntervalSince1970: 1_761_209_400)

    static func meta(_ id: String = "snap_1") -> ResultMeta {
        ResultMeta(snapshotID: id, generation: 1, indexedAt: day, stale: false)
    }

    static func summary(
        needs: Int64 = 0,
        later: Int64 = 0,
        template: HeadlineTemplate = .mostlyInPlumb,
        counts: [String: Int64]? = nil,
        ai: AIAvailability = AIAvailability(available: true),
        quietStart: [QuietStart] = [],
        sinceAway: SinceAway? = nil,
        overview: TodayOverview? = nil,
        resolved: ResolvedCount = ResolvedCount(total: 0, automatic: 0)
    ) -> TodaySummary {
        TodaySummary(
            repoID: "r_1",
            headline: TodayHeadline(template: template, text: "wire text", counts: counts ?? ["needs_you": needs, "drifting": 0]),
            sinceAway: sinceAway,
            chips: TodayChips(sessions: 0, findings: 0, newDocs: 0, proposals: 0, conflicts: 0),
            needsYouCount: needs,
            laterCount: later,
            resolvedWeek: resolved,
            quietStart: quietStart,
            ai: ai,
            overview: overview,
            meta: meta()
        )
    }

    static func item(
        _ id: String,
        kind: TodayItemKind = .finding,
        repo: String = "r_1",
        severity: Severity? = .medium,
        children: [String] = [],
        hypothesis: HypothesisLine? = nil,
        aiPending: Bool = false,
        actions: [TodayAction] = [.confirm, .dismiss]
    ) -> TodayItem {
        let receipt = kind == .sessionReceipt ? SessionReceipt(
            sessionID: "s_\(id)", agent: "Claude Code", startedAt: day, commits: 1, docsAdded: 0, docsChanged: 0, docsRead: 0,
            staleReadCount: 0,
            entries: children.map {
                ReceiptEntry(
                    change: .new, doc: DocRef(docUID: "d_\($0)", path: "\($0).md"), sessionArtifact: false, facts: [],
                    rewordedLines: 0, itemID: $0
                )
            },
            staleReads: [], couldNotVerify: []
        ) : nil
        return TodayItem(
            itemID: id, kind: kind, repoID: repo, repoName: repo, title: "Item \(id)", severity: severity, evidence: [],
            hypothesis: hypothesis, createdAt: day, unread: true, quickActions: actions, aiPending: aiPending, receipt: receipt, peeks: []
        )
    }

    static func quiet(_ repo: String, day: Int64 = 2, held: Int64 = 58, ended: Bool? = nil) -> QuietStart {
        QuietStart(repoID: repo, repoName: repo, day: day, days: 7, heldCount: held, ended: ended, dailyLimit: 5)
    }

    static func hypothesis() throws -> HypothesisLine {
        let data = Data("""
        {"text":"v2 says the ledger computes invoices","model":"on-device","prompt_version":"v3","input_hash":"h",
         "generated_at":"2025-11-14T03:52:00Z","on_device":true,"evidence":[]}
        """.utf8)
        return try PlumbCoding.makeDecoder().decode(HypothesisLine.self, from: data)
    }
}

/// Polls a main-actor condition until it holds (events cross tasks).
@MainActor
func eventually(_ seconds: Double = 30, _ condition: () -> Bool) async -> Bool {
    let clock = ContinuousClock()
    let deadline = clock.now + .milliseconds(Int(seconds * 1000))
    while clock.now < deadline {
        if condition() {
            return true
        }
        try? await Task.sleep(for: .milliseconds(5))
    }
    return condition()
}

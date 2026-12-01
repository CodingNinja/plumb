import Foundation
import PlumbClient
import PlumbShell
import Synchronization

/// A write the shell sent, with its params exactly as the model built them (keys included).
public enum RecordedWrite: Hashable, Sendable {
    case reposReconcile(ReposReconcileParams)
    case reposSetWatching(ReposSetWatchingParams)
    case reposUpgradeIndex(ReposUpgradeIndexParams)
    case todayAck(TodayAckParams)
    case findingsSetState(FindingsSetStateParams)
    case judgmentsUndo(JudgmentsUndoParams)
    case documentsAnnotate(DocumentsAnnotateParams)
    case annotationsExport(AnnotationsExportParams)
    case annotationsRevoke(AnnotationsRevokeParams)
    case ledgerExport(LedgerExportParams)
    case ledgerImport(LedgerImportParams)
}

/// What a fixture lookup or script load can get wrong. A missing fixture is a test failure: the backend never
/// guesses an answer.
public enum FixtureError: Error, CustomStringConvertible, Equatable {
    case missing(method: String, params: String)
    case noScript(topic: String)
    case noWriteAnswer(method: String)
    case malformed(file: String, reason: String)

    public var description: String {
        switch self {
        case let .missing(method, params): "no fixture for \(method) with params \(params)"
        case let .noScript(topic): "no event script for topic \(topic)"
        case let .noWriteAnswer(method): "no answer stubbed for the write \(method)"
        case let .malformed(file, reason): "fixture \(file) is malformed: \(reason)"
        }
    }
}

/// `ShellBackend` over the committed demo exports (`fixtures-demo/responses/shell`, `events/shell`; format in
/// decisions/m6a-03-export-format.md), for tests that must not start a daemon.
///
/// - Reads: the answer whose method and params (minus `_meta`) equal the request's, found through `index.json`.
///   An error outcome throws the `ShellError` of the recorded error object. No match throws
///   `FixtureError.missing` and is remembered in `missingFixtures`.
/// - Writes: recorded in `writes`, then answered with the stubbed result (`stubJudgment` and friends); an
///   unstubbed write throws `FixtureError.noWriteAnswer`.
/// - Topics: the first line of the topic's script is the snapshot, each later line is one event, delivered
///   `eventInterval` apart on the injected clock (`ManualClock` in tests that step time).
public final class FixtureShellBackend: ShellBackend, Sendable {
    /// The script each shell topic replays, relative to `fixtures-demo/events/shell`.
    public static let defaultScripts: [String: String] = [
        Topic.repos.rawValue: "repos/pause.jsonl",
        Topic.indexProgress.rawValue: "index.progress/climb.jsonl",
        Topic.today.rawValue: "today/triage.jsonl",
        Topic.agentsActivity.rawValue: "agents.activity/session.jsonl",
        Topic.notifications.rawValue: "notifications/digest.jsonl",
    ]

    /// One exported call.
    public struct Call: Sendable {
        public let method: String
        public let isError: Bool
        public let file: String
        fileprivate let params: String
    }

    private struct State {
        var writes: [RecordedWrite] = []
        var missing: [FixtureError] = []
        var judgment: JudgmentResult?
        var reconcile: ReconcileResult?
        var watching: WatchingResult?
        var upgrade: IndexUpgradeResult?
        var documents: DocumentsListResult?
        var timeline: TimelineListResult?
        var annotationsStatus: AnnotationsStatusResult?
        var annotationsPreview: AnnotationsExportPreview?
        var annotationsExport: AnnotationsExportResult?
        var annotationsList: AnnotationsListResult?
        var annotationsRevoke: AnnotationsRevokeResult?
        var ledgerExport: LedgerExportResult?
        var ledgerImport: LedgerImportResult?
    }

    private let fixtures: DemoFixtures
    private let clock: any Clock<Duration>
    private let eventInterval: Duration
    private let scripts: [String: String]
    private let state = Mutex(State())

    /// Every call in `responses/shell/index.json`, in export order.
    public let calls: [Call]

    public init(
        fixtures: DemoFixtures,
        clock: any Clock<Duration> = ContinuousClock(),
        eventInterval: Duration = .milliseconds(200),
        scripts: [String: String] = FixtureShellBackend.defaultScripts
    ) throws {
        self.fixtures = fixtures
        self.clock = clock
        self.eventInterval = eventInterval
        self.scripts = scripts
        let data = try fixtures.data("responses/shell/index.json")
        guard let root = try JSONSerialization.jsonObject(with: data) as? [String: Any],
              root["format"] as? Int == 1,
              let entries = root["calls"] as? [[String: Any]]
        else { throw FixtureError.malformed(file: "responses/shell/index.json", reason: "not an index of format 1") }
        calls = try entries.map { entry in
            guard let method = entry["method"] as? String, let file = entry["file"] as? String,
                  let params = entry["params"] as? [String: Any], let outcome = entry["outcome"] as? String
            else { throw FixtureError.malformed(file: "responses/shell/index.json", reason: "a call lacks method, params, outcome or file") }
            return Call(method: method, isError: outcome == "error", file: "responses/shell/\(file)", params: Self.canonical(params))
        }
    }

    // MARK: Inspection and stubs

    /// Every write received, in order.
    public var writes: [RecordedWrite] { state.withLock { $0.writes } }

    /// Every read that found no fixture.
    public var missingFixtures: [FixtureError] { state.withLock { $0.missing } }

    public func stubJudgment(_ result: JudgmentResult) {
        state.withLock { $0.judgment = result }
    }

    public func stubReconcile(_ result: ReconcileResult) {
        state.withLock { $0.reconcile = result }
    }

    public func stubUpgrade(_ result: IndexUpgradeResult) {
        state.withLock { $0.upgrade = result }
    }

    public func stubWatching(_ result: WatchingResult) {
        state.withLock { $0.watching = result }
    }

    /// The answer of `documentsList` and the snapshot of the `documents.list` topic. The committed demo exports hold
    /// no documents.list call, so the Documents screen's tests stub it (an unstubbed read falls back to the exports).
    public func stubDocuments(_ result: DocumentsListResult) {
        state.withLock { $0.documents = result }
    }

    /// The answer of `timelineList` (all of it, whatever the cursor) and the snapshot of the `repo.changes` topic.
    public func stubTimeline(_ result: TimelineListResult) {
        state.withLock { $0.timeline = result }
    }

    /// The raw JSON of one exported answer (a result, or an error object).
    public func answerData(_ call: Call) throws -> Data {
        try fixtures.data(call.file)
    }

    // MARK: Reads

    public func reposList(_ params: ReposListParams) async throws -> ReposListResult {
        try read(PlumbMethod.reposList, params)
    }

    public func reposSummary(_ params: ReposSummaryParams) async throws -> ReposSummary {
        try read(PlumbMethod.reposSummary, params)
    }

    public func scopesList(_ params: ScopesListParams) async throws -> ScopesListResult {
        try read(PlumbMethod.scopesList, params)
    }

    public func todayGet(_ params: TodayGetParams) async throws -> TodaySummary {
        try read(PlumbMethod.todayGet, params)
    }

    public func todayList(_ params: TodayListParams) async throws -> TodayListResult {
        try read(PlumbMethod.todayList, params)
    }

    public func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult {
        try read(PlumbMethod.findingsList, params)
    }

    public func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail {
        try read(PlumbMethod.findingsGet, params)
    }

    public func documentsList(_ params: DocumentsListParams) async throws -> DocumentsListResult {
        if let stubbed = state.withLock({ $0.documents }) {
            return stubbed
        }
        return try read(PlumbMethod.documentsList, params)
    }

    public func timelineList(_ params: TimelineListParams) async throws -> TimelineListResult {
        if let stubbed = state.withLock({ $0.timeline }) {
            return stubbed
        }
        return try read(PlumbMethod.timelineList, params)
    }

    // MARK: Writes

    public func reposReconcile(_ params: ReposReconcileParams) async throws -> ReconcileResult {
        record(.reposReconcile(params))
        return try stub(PlumbMethod.reposReconcile) { $0.reconcile }
    }

    public func reposUpgradeIndex(_ params: ReposUpgradeIndexParams) async throws -> IndexUpgradeResult {
        record(.reposUpgradeIndex(params))
        return try stub(PlumbMethod.reposUpgradeIndex) { $0.upgrade }
    }

    public func reposSetWatching(_ params: ReposSetWatchingParams) async throws -> WatchingResult {
        record(.reposSetWatching(params))
        return try stub(PlumbMethod.reposSetWatching) { $0.watching }
    }

    public func todayAck(_ params: TodayAckParams) async throws -> JudgmentResult {
        record(.todayAck(params))
        return try stub(PlumbMethod.todayAck) { $0.judgment }
    }

    public func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult {
        record(.findingsSetState(params))
        return try stub(PlumbMethod.findingsSetState) { $0.judgment }
    }

    public func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult {
        record(.judgmentsUndo(params))
        return try stub(PlumbMethod.judgmentsUndo) { $0.judgment }
    }

    public func documentsAnnotate(_ params: DocumentsAnnotateParams) async throws -> JudgmentResult {
        record(.documentsAnnotate(params))
        return try stub(PlumbMethod.documentsAnnotate) { $0.judgment }
    }

    /// Answers for the Annotations ops (the committed demo exports hold none); an unstubbed one is a test failure.
    public func stubAnnotations(
        status: AnnotationsStatusResult? = nil, preview: AnnotationsExportPreview? = nil,
        export: AnnotationsExportResult? = nil, list: AnnotationsListResult? = nil,
        revoke: AnnotationsRevokeResult? = nil, ledgerExport: LedgerExportResult? = nil,
        ledgerImport: LedgerImportResult? = nil
    ) {
        state.withLock {
            $0.annotationsStatus = status ?? $0.annotationsStatus
            $0.annotationsPreview = preview ?? $0.annotationsPreview
            $0.annotationsExport = export ?? $0.annotationsExport
            $0.annotationsList = list ?? $0.annotationsList
            $0.annotationsRevoke = revoke ?? $0.annotationsRevoke
            $0.ledgerExport = ledgerExport ?? $0.ledgerExport
            $0.ledgerImport = ledgerImport ?? $0.ledgerImport
        }
    }

    public func annotationsStatus(_: AnnotationsStatusParams) async throws -> AnnotationsStatusResult {
        try stub(PlumbMethod.annotationsStatus) { $0.annotationsStatus }
    }

    public func annotationsExportPreview(_: AnnotationsExportPreviewParams) async throws -> AnnotationsExportPreview {
        try stub(PlumbMethod.annotationsExportPreview) { $0.annotationsPreview }
    }

    public func annotationsList(_: AnnotationsListParams) async throws -> AnnotationsListResult {
        try stub(PlumbMethod.annotationsList) { $0.annotationsList }
    }

    public func annotationsExport(_ params: AnnotationsExportParams) async throws -> AnnotationsExportResult {
        record(.annotationsExport(params))
        return try stub(PlumbMethod.annotationsExport) { $0.annotationsExport }
    }

    public func annotationsRevoke(_ params: AnnotationsRevokeParams) async throws -> AnnotationsRevokeResult {
        record(.annotationsRevoke(params))
        return try stub(PlumbMethod.annotationsRevoke) { $0.annotationsRevoke }
    }

    public func ledgerExport(_ params: LedgerExportParams) async throws -> LedgerExportResult {
        record(.ledgerExport(params))
        return try stub(PlumbMethod.ledgerExport) { $0.ledgerExport }
    }

    public func ledgerImport(_ params: LedgerImportParams) async throws -> LedgerImportResult {
        record(.ledgerImport(params))
        return try stub(PlumbMethod.ledgerImport) { $0.ledgerImport }
    }

    // MARK: Topics

    public func subscribe(_ topic: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
        AsyncThrowingStream { continuation in
            let task = Task {
                do {
                    let (snapshot, events) = try await load(topic)
                    continuation.yield(.snapshot(snapshot))
                    for event in events {
                        try await clock.sleep(for: eventInterval)
                        continuation.yield(.event(event.data))
                    }
                } catch is CancellationError {
                    continuation.finish()
                } catch {
                    continuation.finish(throwing: error)
                }
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    // MARK: Internals

    private func record(_ write: RecordedWrite) {
        state.withLock { $0.writes.append(write) }
    }

    private func stub<Result>(_ method: String, _ pick: (State) -> Result?) throws -> Result {
        if let result = state.withLock({ pick($0) }) {
            return result
        }
        let error = FixtureError.noWriteAnswer(method: method)
        state.withLock { $0.missing.append(error) }
        throw error
    }

    private func read<Params: Encodable, Result: Decodable>(_ method: String, _ params: Params) throws -> Result {
        let wanted = try Self.comparable(params)
        guard let call = calls.first(where: { $0.method == method && $0.params == wanted }) else {
            let error = FixtureError.missing(method: method, params: wanted)
            state.withLock { $0.missing.append(error) }
            throw error
        }
        let data = try answerData(call)
        let decoder = PlumbCoding.makeDecoder()
        if call.isError {
            throw try ShellError(rpc: decoder.decode(RPCError.self, from: data))
        }
        return try decoder.decode(Result.self, from: data)
    }

    /// The params as JSON without `_meta` and without nulls: the form `index.json` stores.
    private static func comparable(_ params: some Encodable) throws -> String {
        let data = try PlumbCoding.makeEncoder().encode(params)
        guard let object = try JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            throw FixtureError.malformed(file: "request params", reason: "not a JSON object")
        }
        return canonical(strip(object))
    }

    /// Sorted-key compact JSON, so structurally equal params compare equal as strings.
    private static func canonical(_ object: [String: Any]) -> String {
        let data = (try? JSONSerialization.data(withJSONObject: object, options: [.sortedKeys, .withoutEscapingSlashes])) ?? Data()
        return String(decoding: data, as: UTF8.self)
    }

    private static func strip(_ object: [String: Any]) -> [String: Any] {
        var result: [String: Any] = [:]
        for (key, value) in object where key != "_meta" && !(value is NSNull) {
            result[key] = (value as? [String: Any]).map(strip) ?? value
        }
        return result
    }

    private func load(_ topic: ShellTopic) async throws -> (TopicSnapshot, [SubEventParams]) {
        let name = topic.topic.rawValue
        if let path = scripts[name] {
            let lines = try fixtures.data("events/shell/\(path)")
                .split(separator: UInt8(ascii: "\n"), omittingEmptySubsequences: true)
            guard let first = lines.first else { throw FixtureError.malformed(file: path, reason: "empty script") }
            let decoder = PlumbCoding.makeDecoder()
            let snapshot = try decoder.decode(SubscribeResult.self, from: Data(first)).snapshot
            if scriptMatches(snapshot, topic) {
                return try (snapshot, lines.dropFirst().map { try decoder.decode(SubEventParams.self, from: Data($0)) })
            }
        }
        // No script fits these params: the snapshot is the matching read answer, with no events.
        switch topic {
        case let .reposSummary(scope):
            return try (.reposSummary(read(PlumbMethod.reposSummary, ReposSummaryParams(scope: scope))), [])
        case let .today(repoID):
            return try (.today(read(PlumbMethod.todayGet, TodayGetParams(repoID: repoID))), [])
        case let .documentsList(scope):
            return try await (.documentsList(documentsList(DocumentsListParams(scope: scope))), [])
        case let .repoChanges(scope):
            return try await (.repoChanges(timelineList(TimelineListParams(scope: scope))), [])
        default:
            throw FixtureError.noScript(topic: name)
        }
    }

    /// A script is for the repository (or everything) its snapshot shows.
    private func scriptMatches(_ snapshot: TopicSnapshot, _ topic: ShellTopic) -> Bool {
        switch (topic, snapshot) {
        case let (.today(repoID), .today(summary)): summary.repoID == repoID
        case (.indexProgress(nil), .indexProgress), (.agentsActivity(nil), .agentsActivity): true
        case (.repos, .repos), (.notifications, .notifications): true
        default: false
        }
    }
}

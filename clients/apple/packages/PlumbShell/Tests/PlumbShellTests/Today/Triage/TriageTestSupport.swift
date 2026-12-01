import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization

/// A thread-safe list a callback appends to.
final class Recorder<Element: Sendable>: Sendable {
    private let storage = Mutex<[Element]>([])

    var values: [Element] { storage.withLock { $0 } }
    var count: Int { storage.withLock { $0.count } }

    func append(_ value: Element) {
        storage.withLock { $0.append(value) }
    }
}

/// A clock the test moves by hand (the done line's seconds).
final class StepClock: PlumbClock {
    private let instant: Mutex<Date>

    init(_ start: Date = TodayFixtures.day) {
        instant = Mutex(start)
    }

    func now() -> Date {
        instant.withLock { $0 }
    }

    func advance(_ seconds: TimeInterval) {
        instant.withLock { $0 = $0.addingTimeInterval(seconds) }
    }
}

/// The triage controller's backend in tests: reads and writes go to `FixtureShellBackend` (its `writes` are the
/// recorded ops); `conflictsLeft` makes the next setState answers `conflict`, and `details` replaces findings.get
/// answers.
final class TriageTestBackend: ShellBackend, Sendable {
    private struct State {
        var conflictsLeft = 0
        var failuresLeft = 0
        var setStateAttempts: [FindingsSetStateParams] = []
        var details: [String: FindingDetail] = [:]
        var detailReads: [String] = []
    }

    let fixture: FixtureShellBackend
    private let state = Mutex(State())

    init() throws {
        fixture = try FixtureShellBackend(fixtures: DemoFixtures.locate())
        fixture.stubJudgment(JudgmentResult(judgmentID: "j_1", applied: []))
    }

    var writes: [RecordedWrite] { fixture.writes }
    var detailReads: [String] { state.withLock { $0.detailReads } }

    func failNextSetStateWithConflict(_ count: Int = 1) {
        state.withLock { $0.conflictsLeft = count }
    }

    /// The next `count` setState writes fail as if the helper did not answer (the daemon never got them).
    /// Every findings.setState the backend was asked for, including the ones that failed.
    var setStateAttempts: [FindingsSetStateParams] { state.withLock { $0.setStateAttempts } }

    func failNextSetState(_ count: Int = 1) {
        state.withLock { $0.failuresLeft = count }
    }

    func setDetail(_ detail: FindingDetail) {
        state.withLock { $0.details[detail.finding.findingID] = detail }
    }

    func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail {
        let override = state.withLock { state -> FindingDetail? in
            state.detailReads.append(params.findingID)
            return state.details[params.findingID]
        }
        if let override {
            return override
        }
        return try await fixture.findingsGet(params)
    }

    func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult {
        let conflict = state.withLock { state -> Bool in
            guard state.conflictsLeft > 0 else { return false }
            state.conflictsLeft -= 1
            return true
        }
        let failing = state.withLock { state -> Bool in
            state.setStateAttempts.append(params)
            guard state.failuresLeft > 0 else { return false }
            state.failuresLeft -= 1
            return true
        }
        if failing {
            throw ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true)
        }
        if conflict {
            throw ShellError(plumbCode: .conflict, messageKey: "error.conflict.evidence_changed", retryable: false)
        }
        return try await fixture.findingsSetState(params)
    }

    func reposList(_ params: ReposListParams) async throws -> ReposListResult {
        try await fixture.reposList(params)
    }

    func reposSummary(_ params: ReposSummaryParams) async throws -> ReposSummary {
        try await fixture.reposSummary(params)
    }

    func reposReconcile(_ params: ReposReconcileParams) async throws -> ReconcileResult {
        try await fixture.reposReconcile(params)
    }

    func reposSetWatching(_ params: ReposSetWatchingParams) async throws -> WatchingResult {
        try await fixture.reposSetWatching(params)
    }

    func scopesList(_ params: ScopesListParams) async throws -> ScopesListResult {
        try await fixture.scopesList(params)
    }

    func todayGet(_ params: TodayGetParams) async throws -> TodaySummary {
        try await fixture.todayGet(params)
    }

    func todayList(_ params: TodayListParams) async throws -> TodayListResult {
        try await fixture.todayList(params)
    }

    func todayAck(_ params: TodayAckParams) async throws -> JudgmentResult {
        try await fixture.todayAck(params)
    }

    func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult {
        try await fixture.findingsList(params)
    }

    func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult {
        try await fixture.judgmentsUndo(params)
    }

    func documentsAnnotate(_ params: DocumentsAnnotateParams) async throws -> JudgmentResult {
        try await fixture.documentsAnnotate(params)
    }

    func subscribe(_ topic: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
        fixture.subscribe(topic)
    }
}

/// Finding ids that have a `findings.get` fixture.
enum TriageFixtureIDs {
    static let findings = ["f_e65c4eeacad5", "f_fad7bd3ee770", "f_20311ddc2620", "f_5d14a5d5d01b", "f_174400b6e427"]
}

extension TodayFixtures {
    static let findingActions: [TodayAction] = [.confirm, .verifiedCorrect, .intentional, .dismiss, .historical, .suspected, .fixPrompt]

    /// A finding card with a subject document and evidence chips naming other documents.
    static func finding(
        _ id: String,
        findingID: String?,
        kind: TodayItemKind = .finding,
        doc: String = "d_subject",
        actions: [TodayAction] = findingActions
    ) -> TodayItem {
        var item = item(id, kind: kind, actions: actions)
        item.findingID = findingID
        item.subject = DocRef(docUID: doc, path: "docs/\(doc).md")
        item.strongestEvidence = EvidenceLine(
            basis: .observed, text: "line", evidence: [
                EvidenceRef(kind: .file, label: "docs/\(doc).md:14", basis: .observed, path: "docs/\(doc).md", lineStart: 14),
                EvidenceRef(kind: .document, label: "v2", basis: .observed, path: "docs/v2.md", docUID: "d_v2"),
            ]
        )
        return item
    }

    /// A non-finding card (new document, session receipt, change).
    static func doc(_ id: String, kind: TodayItemKind, actions: [TodayAction], doc: String = "d_new") -> TodayItem {
        var item = item(id, kind: kind, actions: actions)
        item.subject = DocRef(docUID: doc, path: "notes/\(doc).md")
        item.peeks = [PeekExcerpt(label: "successor", path: "docs/next.md", docUID: "d_next", startLine: 1, lines: ["x"])]
        return item
    }
}

/// A started TodayModel over scripted items and a TriageController whose writes go to the fixture backend.
@MainActor
struct TriageHarness {
    let today: ScriptedTodayBackend
    let backend: TriageTestBackend
    let model: TodayModel
    let controller: TriageController
    let clock: StepClock
    let copies: Recorder<String>
    let opened: Recorder<DocumentOpening.Request>
    let edited: Recorder<EditorOpening.Request>

    init(
        items: [TodayItem],
        accessibility: AccessibilityState = AccessibilityState(),
        withOpeners: Bool = true
    ) async throws {
        let today = ScriptedTodayBackend(summary: TodayFixtures.summary(needs: Int64(items.count)), needsYou: items)
        let backend = try TriageTestBackend()
        let clock = StepClock()
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        let model = TodayModel(repoID: "r_1", backend: today, clock: clock, defaults: defaults)
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC") ?? .current
        let counter = Recorder<Int>()
        let ids = WriteMetaFactory {
            counter.append(0)
            return "\(counter.count)"
        }
        let copySink = Recorder<String>()
        let openSink = Recorder<DocumentOpening.Request>()
        let editSink = Recorder<EditorOpening.Request>()
        copies = copySink
        opened = openSink
        edited = editSink
        controller = TriageController(
            model: model, backend: backend, clock: clock, writeMeta: ids,
            documentOpening: withOpeners ? DocumentOpening { request in openSink.append(request) } : nil,
            editorOpening: withOpeners ? EditorOpening { request in editSink.append(request) } : nil,
            accessibility: accessibility,
            pasteboard: TriagePasteboard { text in copySink.append(text) },
            calendar: calendar
        )
        self.today = today
        self.backend = backend
        self.model = model
        self.clock = clock
        model.start()
        _ = await eventually { model.phase == .ready && model.needsYou.count == items.count }
    }

    /// Presses keys in order, then waits for every write.
    @discardableResult
    func press(_ keys: TriageKeyPress...) async -> [Bool] {
        let handled = keys.map { controller.handle($0) }
        await controller.idle()
        return handled
    }

    var setStates: [FindingsSetStateParams] {
        backend.writes.compactMap {
            if case let .findingsSetState(params) = $0 {
                params
            } else {
                nil
            }
        }
    }

    var acks: [TodayAckParams] {
        backend.writes.compactMap {
            if case let .todayAck(params) = $0 {
                params
            } else {
                nil
            }
        }
    }

    var annotations: [DocumentsAnnotateParams] {
        backend.writes.compactMap {
            if case let .documentsAnnotate(params) = $0 {
                params
            } else {
                nil
            }
        }
    }

    /// Removes judged items as the daemon's `today.item.removed.v1` would.
    func removeFromToday(_ ids: [String]) async {
        for id in ids {
            today.event(.todayItemRemovedV1(TodayItemRemoved(itemID: id, reason: .judged)))
        }
        _ = await eventually { !model.needsYou.contains { ids.contains($0.itemID) } }
    }
}

/// Collects `TriageController.records` on the main actor.
@MainActor
final class RecordCollector {
    private(set) var records: [TriageRecord] = []
    private var task: Task<Void, Never>?

    init(_ controller: TriageController) {
        let stream = controller.records
        task = Task { [weak self] in
            for await record in stream {
                self?.records.append(record)
            }
        }
    }

    func cancel() {
        task?.cancel()
    }
}

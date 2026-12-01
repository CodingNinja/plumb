import Foundation
import Observation
import PlumbClient

/// The model of "Why did it say no?" (APP_DESIGN 4.5.11, b2-30): the pasted text with the agent and folder it applies
/// to, one `refusals.analyse` call, and the three fixes the report offers. Nothing is applied for the person: a fix
/// copies text, opens the source, or (after a reason is typed) records that a premise is not true, which can be undone.
@MainActor
@Observable
final class RefusalReportModel {
    /// The longest text the daemon takes (`refusals.analyse` `text`).
    static let maxLength = 20000

    enum Phase: Equatable {
        /// Nothing analysed yet: the empty state with an example to try.
        case idle
        case analysing
        case result(RefusalsAnalyseResult)
        /// Plumb's background service did not answer; the text is kept.
        case offline
        case failed(ShellError)
    }

    enum Recording: Equatable {
        case none
        /// The reason field is open.
        case asking
        case saving
        case recorded(judgmentID: String)
        case undone
        case failed
    }

    let repoID: String
    let scope: Scope
    var text: String
    /// nil is any agent.
    var agent: String?
    /// nil is anywhere in the repository.
    var path: String?
    var reason = ""
    private(set) var phase: Phase = .idle
    private(set) var recording: Recording = .none
    private(set) var copied = false
    /// The agents and folders the repository's instruction files name, for the two pickers.
    private(set) var agents: [String] = []
    private(set) var folders: [String] = []

    @ObservationIgnored private let backend: any ShellBackend
    @ObservationIgnored private let writeMeta: WriteMetaFactory
    @ObservationIgnored private let copy: @MainActor (String) -> Void
    @ObservationIgnored let documentOpening: DocumentOpening?
    @ObservationIgnored var undoManager: UndoManager?
    @ObservationIgnored private var analysis: Task<Void, Never>?
    @ObservationIgnored private var choices: Task<Void, Never>?

    init(
        scope: Scope, environment: ShellEnvironment, text: String = "", copy: @escaping @MainActor (String) -> Void = { TriagePasteboard.general.copy($0) }
    ) {
        self.scope = scope
        repoID = scope.repoID
        backend = environment.backend
        writeMeta = environment.writeMeta
        documentOpening = environment.documentOpening
        self.copy = copy
        self.text = text
    }

    func start() {
        guard choices == nil else { return }
        choices = Task { [weak self] in await self?.loadChoices() }
    }

    func stop() {
        analysis?.cancel()
        choices?.cancel()
        analysis = nil
        choices = nil
    }

    // MARK: Pickers

    private func loadChoices() async {
        guard let page = try? await backend.stacksList(StacksListParams(scope: scope, limit: KnowledgeFetch.designedPageLimit)) else { return }
        var agentNames: [String] = []
        var directories: Set<String> = []
        for stack in page.stacks {
            if !agentNames.contains(stack.agent) { agentNames.append(stack.agent) }
            if stack.directory != "", stack.directory != "." { directories.insert(stack.directory) }
        }
        agents = agentNames.sorted { AgentWords.agent($0).localizedStandardCompare(AgentWords.agent($1)) == .orderedAscending }
        folders = directories.sorted { $0.localizedStandardCompare($1) == .orderedAscending }
    }

    // MARK: Analyse

    var trimmed: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }
    var isTooLong: Bool { text.count > Self.maxLength }
    var canAnalyse: Bool { !trimmed.isEmpty && !isTooLong && phase != .analysing }

    func tryExample() {
        text = RefusalWords.string("refusal.example.text")
        analyse()
    }

    func analyse() {
        guard canAnalyse else { return }
        analysis?.cancel()
        resetFixes()
        phase = .analysing
        let params = RefusalsAnalyseParams(repoID: repoID, text: trimmed, agent: agent, path: path)
        analysis = Task { [weak self, backend] in
            do {
                let result = try await backend.refusalsAnalyse(params)
                guard !Task.isCancelled else { return }
                self?.phase = .result(result)
            } catch is CancellationError {
                return
            } catch {
                guard !Task.isCancelled else { return }
                let shell = error as? ShellError ?? .connectionLost
                self?.phase = shell.plumbCode == .unavailable ? .offline : .failed(shell)
            }
        }
    }

    /// Back to the empty state with the text kept for editing.
    func startOver() {
        analysis?.cancel()
        resetFixes()
        phase = .idle
    }

    private func resetFixes() {
        recording = .none
        reason = ""
        copied = false
    }

    // MARK: Reading the result

    var result: RefusalsAnalyseResult? {
        if case let .result(result) = phase { return result }
        return nil
    }

    /// The correction to paste back to the agent, when the report has one.
    var correction: String? { result?.fixes.first { $0.kind == "correct_agent" }?.text }

    /// The source to open to fix it, with the document the reader needs.
    var openTarget: (source: RefusalSource, request: DocumentOpening.Request)? {
        guard let fix = result?.fixes.first(where: { $0.kind == "open_source" }), let path = fix.path,
              let source = result?.sources.first(where: { $0.path == path && ($0.line == fix.line || fix.line == nil) }) ?? result?.sources.first(where: { $0.path == path }),
              let request = openRequest(source) else { return nil }
        return (source, request)
    }

    var refutation: RefutationPrefill? { result?.fixes.first { $0.kind == "record_refutation" }?.refutation }

    func openRequest(_ source: RefusalSource) -> DocumentOpening.Request? {
        knowledgeOpenRequest(repoID: repoID, docUID: source.docUID, path: source.path, line: source.line)
    }

    func open(_ source: RefusalSource) {
        guard let request = openRequest(source) else { return }
        documentOpening?(request)
    }

    /// True when there is a project source, or a premise to look for, so a missing source reads "no source found" rather
    /// than "this isn't from your project".
    var isOutsideProject: Bool {
        guard let result else { return false }
        return result.sources.isEmpty && (result.basis == "policy" || result.basis == "harness")
    }

    // MARK: Fixes

    func copyCorrection() {
        guard let correction else { return }
        copy(correction)
        copied = true
    }

    func askToRecord() { if refutation != nil { recording = .asking } }
    func cancelRecord() { recording = .none; reason = "" }

    var canRecord: Bool { !reason.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && reason.count <= 500 && recording == .asking }

    func record() {
        guard canRecord, let fact = refutation else { return }
        recording = .saving
        let params = RefutationsRecordParams(
            repoID: repoID, subject: fact.subject, predicate: fact.predicate, object: fact.object,
            reason: reason.trimmingCharacters(in: .whitespacesAndNewlines), meta: writeMeta.newWrite(repoID: repoID)
        )
        Task { [weak self, backend] in
            do {
                let judgment = try await backend.refutationsRecord(params)
                self?.recorded(judgment.judgmentID)
            } catch {
                self?.recording = .failed
            }
        }
    }

    private func recorded(_ id: String) {
        recording = .recorded(judgmentID: id)
        undoManager?.registerUndo(withTarget: self) { model in
            MainActor.assumeIsolated { model.undoRecording() }
        }
        undoManager?.setActionName(RefusalWords.string("refusal.fix.record"))
    }

    /// Undo of the refutation just recorded (⌘Z in the sheet, or the Undo button).
    func undoRecording() {
        guard case let .recorded(id) = recording else { return }
        recording = .undone
        Task { [weak self, backend, repoID, writeMeta] in
            do {
                _ = try await backend.judgmentsUndo(JudgmentsUndoParams(judgmentID: id, meta: writeMeta.newWrite(repoID: repoID)))
            } catch {
                self?.recording = .recorded(judgmentID: id)
            }
        }
    }
}

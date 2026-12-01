import Foundation
import Observation
import PlumbClient

/// Where a review comes from: a transcript Plumb already holds, or a session file the person chose.
enum SessionReviewSource: Equatable {
    case transcript(id: String, repoID: String)
    case file(path: String, repoID: String)

    var repoID: String {
        switch self {
        case let .transcript(_, repoID), let .file(_, repoID): repoID
        }
    }
}

/// The three-column Session review window's state (APP_DESIGN 4.5.22): the turns, which one is selected, the "why"
/// trace for it, and what each fix button did.
@MainActor
@Observable
final class SessionReviewModel {
    enum Phase: Equatable {
        /// Reading a session file the person chose.
        case importing
        case loading
        /// The running Plumb service does not know about Session review (an older one).
        case unavailable
        case failed(ShellError)
        /// The session was read but holds no turns.
        case empty
        case ready
    }

    enum Trace {
        case idle
        case tracing
        case failed(ShellError)
        case ready(SessionsWhyResult, turn: Int64)
    }

    enum FixState: Equatable {
        case idle
        case working
        case done
        case failed(ShellError)
    }

    private(set) var phase: Phase
    private(set) var header: TranscriptHeader?
    private(set) var turns: [TranscriptTurn] = []
    private(set) var contextAt: [TranscriptContextAt] = []
    private(set) var selected: Int64?
    private(set) var trace: Trace = .idle
    private(set) var fixStates: [Int: FixState] = [:]

    private let source: SessionReviewSource
    private let backend: (any SessionReviewBackend)?
    private var transcriptID: String?
    private var writeMeta: [Int: WriteMeta] = [:]

    init(source: SessionReviewSource, backend: Any) {
        self.source = source
        self.backend = backend as? any SessionReviewBackend
        if case let .transcript(id, _) = source { transcriptID = id }
        if case .file = source { phase = .importing } else { phase = .loading }
    }

    var repoID: String { source.repoID }

    func load() async {
        guard let backend else { phase = .unavailable; return }
        do {
            if transcriptID == nil, case let .file(path, repoID) = source {
                phase = .importing
                let meta = WriteMetaFactory().newWrite(repoID: repoID)
                transcriptID = try await backend.sessionsImport(SessionsImportParams(repoID: repoID, path: path, meta: meta)).transcriptID
            }
            guard let id = transcriptID else { return }
            phase = .loading
            let result = try await backend.sessionsReview(SessionsReviewParams(transcriptID: id))
            header = result.header
            turns = result.turns.sorted { $0.n < $1.n }
            contextAt = result.contextAt
            guard !turns.isEmpty else { phase = .empty; return }
            phase = .ready
            if selected == nil { selected = (turns.last { $0.role == "assistant" } ?? turns[0]).n }
        } catch is CancellationError {
            return
        } catch let error as ShellError {
            phase = .failed(error)
        } catch {
            phase = .failed(ShellError(client: error))
        }
    }

    // MARK: Turns

    var selectedTurn: TranscriptTurn? { turns.first { $0.n == selected } }
    private var selectedIndex: Int? { turns.firstIndex { $0.n == selected } }
    var canGoPrevious: Bool { (selectedIndex ?? 0) > 0 }
    var canGoNext: Bool { selectedIndex.map { $0 < turns.count - 1 } ?? false }

    func select(_ turn: Int64) {
        guard turn != selected, turns.contains(where: { $0.n == turn }) else { return }
        selected = turn
        trace = .idle
        fixStates = [:]
        writeMeta = [:]
    }

    func goPrevious() { if let i = selectedIndex, i > 0 { select(turns[i - 1].n) } }
    func goNext() { if let i = selectedIndex, i < turns.count - 1 { select(turns[i + 1].n) } }

    /// "Why did it decide this?" only makes sense for the agent's own replies.
    var canExplain: Bool { selectedTurn?.role == "assistant" }

    // MARK: What it had read

    /// Every document the agent had opened by the selected turn (including it), in order, with the revision it saw.
    var readsSoFar: [(turn: Int64, call: TranscriptToolCall)] {
        guard let selected else { return [] }
        return turns.filter { $0.n <= selected }.flatMap { t in
            t.tools.filter { $0.path != nil && $0.name.lowercased() == "read" }.map { (t.n, $0) }
        }
    }

    /// The count and size Plumb recorded at the selected turn (the latest entry at or before it).
    var contextHere: TranscriptContextAt? {
        guard let selected else { return nil }
        return contextAt.filter { $0.turn <= selected }.max { $0.turn < $1.turn }
    }

    // MARK: Why

    func explain() async {
        guard canExplain, let id = transcriptID, let turn = selected, let backend else { return }
        trace = .tracing
        do {
            let result = try await backend.sessionsWhy(SessionsWhyParams(transcriptID: id, turn: turn))
            guard selected == turn else { return }
            trace = .ready(result, turn: turn)
        } catch is CancellationError {
            return
        } catch let error as ShellError {
            if selected == turn { trace = .failed(error) }
        } catch {
            if selected == turn { trace = .failed(ShellError(client: error)) }
        }
    }

    // MARK: Fixes

    /// Fixes that write through an existing judgment op; the others are wording to copy.
    static func writes(_ fix: CorrectionFix) -> Bool {
        fix.action == .markOutOfDate || fix.action == .addKnownNonFact
    }

    /// Why a fix button can't run, in plain words; nil when it can.
    static func blocker(_ fix: CorrectionFix) -> String? {
        switch fix.action {
        case .markOutOfDate where fix.docUID == nil: SessionReviewText.cannotFindDocument
        case .addKnownNonFact where fix.refutation == nil: SessionReviewText.nothingToRecord
        default: nil
        }
    }

    func fixState(_ index: Int) -> FixState { fixStates[index] ?? .idle }

    /// The wording of a copy-only step went to the clipboard.
    func markCopied(_ index: Int) { fixStates[index] = .done }

    func apply(_ fix: CorrectionFix, at index: Int) async {
        guard let backend, Self.writes(fix), Self.blocker(fix) == nil else { return }
        if fixState(index) == .working || fixState(index) == .done { return }
        fixStates[index] = .working
        // One key per button press; a retry after a failure re-sends the same key, so it can't apply twice.
        let meta = writeMeta[index] ?? WriteMetaFactory().newWrite(repoID: repoID)
        writeMeta[index] = meta
        let reason = fix.why ?? fix.text
        do {
            if fix.action == .markOutOfDate, let uid = fix.docUID {
                _ = try await backend.documentsAnnotate(DocumentsAnnotateParams(
                    docUID: uid, action: .markLifecycle, lifecycle: .needsReview, reason: reason, meta: meta
                ))
            } else if let r = fix.refutation {
                _ = try await backend.refutationsRecord(RefutationsRecordParams(
                    repoID: repoID, subject: r.subject, predicate: r.predicate, object: r.object, reason: reason,
                    correctStatement: r.correctStatement, meta: meta
                ))
            }
            fixStates[index] = .done
        } catch is CancellationError {
            fixStates[index] = .idle
        } catch let error as ShellError {
            // Already recorded earlier: the person's goal is met, so say done rather than fail.
            fixStates[index] = error.messageKey == "error.refutation.exists" ? .done : .failed(error)
        } catch {
            fixStates[index] = .failed(ShellError(client: error))
        }
    }
}

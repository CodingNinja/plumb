import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport

/// A `ShellBackend` for the folder page and the file page (b2-40, b2-43, b2-48): the test hands in the answer to each
/// read the pages make, and anything it leaves out answers `unavailable` (as a daemon that predates the op would).
/// Every read is counted, so a test can say what the page asked for.
final class PageTestBackend: ShellBackend, @unchecked Sendable {
    typealias Handler<P, R> = @Sendable (P) async throws -> R

    var documents: Handler<DocumentsListParams, DocumentsListResult>?
    var folders: Handler<FoldersListParams, FoldersListResult>?
    var files: Handler<FilesPageParams, FilesPageResult>?
    var code: Handler<CodePeekParams, CodePeek>?
    var systems: Handler<SystemsListParams, SystemsListResult>?
    var decisions: Handler<DecisionsListParams, DecisionsListResult>?
    var ideas: Handler<IdeasListParams, IdeasListResult>?
    var findings: Handler<FindingsListParams, FindingsListResult>?
    var source: Handler<DocumentsSourceParams, SourcePage>?

    private let seen = CallLog()

    /// The names of the reads made so far, in order ("folders.list:src/trim", "files.page:src/a.swift").
    var calls: [String] { seen.all }

    init(_ configure: (PageTestBackend) -> Void = { _ in }) {
        configure(self)
    }

    static let unavailable = ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)

    func documentsList(_ params: DocumentsListParams) async throws -> DocumentsListResult {
        seen.add("documents.list")
        guard let documents else { throw Self.unavailable }
        return try await documents(params)
    }

    func foldersList(_ params: FoldersListParams) async throws -> FoldersListResult {
        seen.add("folders.list:\(params.path)")
        guard let folders else { throw Self.unavailable }
        return try await folders(params)
    }

    func filesPage(_ params: FilesPageParams) async throws -> FilesPageResult {
        seen.add("files.page:\(params.path)")
        guard let files else { throw Self.unavailable }
        return try await files(params)
    }

    func codePeek(_ params: CodePeekParams) async throws -> CodePeek {
        seen.add("code.peek:\(params.path ?? "")")
        guard let code else { throw Self.unavailable }
        return try await code(params)
    }

    func systemsList(_ params: SystemsListParams) async throws -> SystemsListResult {
        seen.add("systems.list")
        guard let systems else { throw Self.unavailable }
        return try await systems(params)
    }

    func decisionsList(_ params: DecisionsListParams) async throws -> DecisionsListResult {
        seen.add("decisions.list")
        guard let decisions else { throw Self.unavailable }
        return try await decisions(params)
    }

    func ideasList(_ params: IdeasListParams) async throws -> IdeasListResult {
        seen.add("ideas.list")
        guard let ideas else { throw Self.unavailable }
        return try await ideas(params)
    }

    func findingsPage(_ params: FindingsListParams) async throws -> FindingsListResult {
        seen.add("findings.page:\(params.path ?? "")")
        guard let findings else { throw Self.unavailable }
        return try await findings(params)
    }

    func documentsSource(_ params: DocumentsSourceParams) async throws -> SourcePage {
        seen.add("documents.source:\(params.docUID)")
        guard let source else { throw Self.unavailable }
        return try await source(params)
    }

    // Everything else is out of the pages' reach.
    func reposList(_: ReposListParams) async throws -> ReposListResult { throw Self.unavailable }
    func reposSummary(_: ReposSummaryParams) async throws -> ReposSummary { throw Self.unavailable }
    func reposReconcile(_: ReposReconcileParams) async throws -> ReconcileResult { throw Self.unavailable }
    func reposSetWatching(_: ReposSetWatchingParams) async throws -> WatchingResult { throw Self.unavailable }
    func scopesList(_: ScopesListParams) async throws -> ScopesListResult { throw Self.unavailable }
    func todayGet(_: TodayGetParams) async throws -> TodaySummary { throw Self.unavailable }
    func todayList(_: TodayListParams) async throws -> TodayListResult { throw Self.unavailable }
    func todayAck(_: TodayAckParams) async throws -> JudgmentResult { throw Self.unavailable }
    func findingsList(_: FindingsListParams) async throws -> FindingsListResult { throw Self.unavailable }
    func findingsGet(_: FindingsGetParams) async throws -> FindingDetail { throw Self.unavailable }
    func findingsSetState(_: FindingsSetStateParams) async throws -> JudgmentResult { throw Self.unavailable }
    func judgmentsUndo(_: JudgmentsUndoParams) async throws -> JudgmentResult { throw Self.unavailable }
    func documentsAnnotate(_: DocumentsAnnotateParams) async throws -> JudgmentResult { throw Self.unavailable }

    func subscribe(_: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
        AsyncThrowingStream { $0.finish() }
    }
}

/// Counts reads across threads.
final class CallLog: @unchecked Sendable {
    private let lock = NSLock()
    private var names: [String] = []

    func add(_ name: String) {
        lock.lock()
        names.append(name)
        lock.unlock()
    }

    var all: [String] {
        lock.lock()
        defer { lock.unlock() }
        return names
    }
}

/// Wire values for the two pages' tests. Each test uses its own repository id, because the folder tree is cached per scope
/// for a short while (`FolderTreeCache`).
enum PageFixtures {
    static let day = Date(timeIntervalSince1970: 1_800_000_000)
    static let meta = ResultMeta(snapshotID: "snap_1", generation: 1, indexedAt: day, stale: false)
    static func scope(_ id: String) -> Scope { Scope(repoID: id, kind: .default) }

    static func document(_ path: String, title: String? = nil, kind: String = "markdown", daysAgo: Double = 0) -> DocumentRow {
        DocumentRow(
            docUID: "d_\(path)", path: path, title: title ?? path, kind: kind, sizeBytes: 100,
            lastChangedAt: day.addingTimeInterval(-daysAgo * 86_400)
        )
    }

    static func documents(_ rows: [DocumentRow]) -> DocumentsListResult {
        DocumentsListResult(items: rows, meta: meta)
    }

    static func entry(_ path: String, folder: Bool = false, document: Bool = false, language: String? = nil) -> FolderEntry {
        FolderEntry(
            name: FolderPath.name(of: path), path: path, isFolder: folder, kind: folder ? "folder" : (document ? "markdown" : "code"),
            isDocument: document, docUID: document ? "d_\(path)" : nil, language: language
        )
    }

    static func listing(_ path: String, _ entries: [FolderEntry], known: Bool = true, next: String? = nil) -> FoldersListResult {
        FoldersListResult(path: path, known: known, entries: entries, nextCursor: next, meta: meta)
    }

    static func system(
        _ key: String, title: String? = nil, roots: [String], files: Int64 = 10, parent: String? = nil, openFindings: Int64? = nil
    ) -> SystemRow {
        SystemRow(
            key: key, title: title ?? key, titleBasis: "observed", kind: "module", status: "active", coverage: "full",
            rootPaths: roots, sourceFiles: files, sourceLines: files * 100, parentKey: parent, openFindings: openFindings
        )
    }

    static func systems(_ rows: [SystemRow]) -> SystemsListResult { SystemsListResult(systems: rows, meta: meta) }

    static func mention(_ path: String, kind: ConnectionKind = .link, sentence: String? = nil, line: Int64? = nil) -> FilePageDocument {
        FilePageDocument(
            doc: DocRef(docUID: "d_\(path)", path: path, title: nil), kind: kind, status: .ok, line: line, sentence: sentence
        )
    }

    static func page(_ path: String, known: Bool = true, language: String? = nil, _ mentions: [FilePageDocument] = [], next: String? = nil)
        -> FilesPageResult
    {
        FilesPageResult(path: path, known: known, language: language, isDocument: false, documents: mentions, nextCursor: next, meta: meta)
    }

    static func peek(_ path: String, _ lines: [String], language: String? = "swift") -> CodePeek {
        CodePeek(
            path: path, lines: CodeLines(path: path, startLine: 1, lines: lines, language: language), changedHunks: [], meta: meta
        )
    }

    static func findings(_ rows: [FindingRow], confirmed: Int64 = 0, suspected: Int64 = 0, stale: Bool = false) -> FindingsListResult {
        FindingsListResult(
            findings: rows,
            counts: FindingCounts(confirmed: confirmed, suspected: suspected, historical: 0, intentionalException: 0, dismissed: 0, verifiedCorrect: 0, resolved: 0, suppressed: 0),
            meta: ResultMeta(snapshotID: "snap_f", generation: 1, indexedAt: day, stale: stale)
        )
    }

    static func decision(_ key: String, title: String, source: String?, status: String = "decided") -> DecisionRow {
        DecisionRow(key: key, title: title, status: status, sourceKind: "adr", basis: .observed, sourcePath: source)
    }

    static func idea(_ key: String, title: String, source: String?, status: String = "open") -> IdeaRow {
        IdeaRow(key: key, title: title, status: status, basis: .observed, extractor: "idea", sourcePath: source)
    }
}

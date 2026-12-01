import Foundation
import Observation
import PlumbClient

/// How much of a file's code the page shows (design/ideas.file-page.md): a short preview for people who read, the
/// whole file (up to what the daemon returns) for developers.
public enum FileCodeView: String, CaseIterable, Sendable {
    case preview, expanded

    public var title: LocalizedStringResource {
        switch self {
        case .preview: FileText.string("file.code.preview")
        case .expanded: FileText.string("file.code.expanded")
        }
    }
}

public enum FilePage {
    /// The profile setting behind the Preview | Full code control: a developer opens on the full code, everyone else
    /// on a short preview. Settings › General lists it under "What this changes".
    public static let codeSetting = ProfileSetting<FileCodeView>(
        id: "file.code",
        title: FileText.string("file.setting.title"),
        valueTitle: { $0.title },
        defaultFor: { $0 == .developer ? .expanded : .preview }
    )

    /// Lines of the short preview, and the most lines the full view asks for (the protocol's `CodeLines` limit).
    static let previewLines = 14
    static let maxLines = 400
}

/// One document that links to or mentions the file, with what the document list knows of it.
struct FileMention: Identifiable, Equatable {
    let entry: FilePageDocument
    /// The document's row in the repository's list: its title, kind and last change; nil while the list is not known.
    let document: FolderDocument?

    var id: String { "\(entry.doc.docUID):\(entry.line ?? 0)" }
    var title: String { document?.title ?? entry.doc.title ?? FolderPath.name(of: entry.doc.path) }
    var isDecisionOrIdea: Bool {
        guard let kind = document?.kind else { return false }
        return kind == "decision" || kind.hasPrefix("idea")
    }
}

/// What a file page shows: the documents that name the file (`files.page`), the system it sits in (`systems.list`), the
/// findings about it (`findings.list` with a path) and its code (`code.peek`). The folder tree supplies document
/// titles, kinds and dates. No storage of its own (decisions/b2-43-file-page.md).
@MainActor
@Observable
final class FilePageModel {
    enum Phase: Equatable {
        case loading
        case failed(ShellError)
        case loaded

    }

    enum Code: Equatable {
        case loading
        case lines(start: Int, [String], language: String?)
        /// The file cannot be shown as text (binary, too large, not readable now): says why in words.
        case unavailable(LocalizedStringResource)
        case notIndexed

        static func == (lhs: Code, rhs: Code) -> Bool {
            switch (lhs, rhs) {
            case (.loading, .loading), (.notIndexed, .notIndexed): true
            case let (.lines(a, b, c), .lines(d, e, f)): a == d && b == e && c == f
            case let (.unavailable(a), .unavailable(b)): a.key == b.key
            default: false
            }
        }
    }

    let scope: Scope
    let path: String
    private let backend: any ShellBackend
    private(set) var phase: Phase = .loading
    private(set) var page: FilesPageResult?
    private(set) var mentions: [FileMention] = []
    private(set) var systems: [SystemRow] = [] {
        didSet { systemCards = SystemCardLink.cards(for: systems) }
    }
    /// Each system's card text, worked out once when the systems load (never while drawing), by system key.
    private(set) var systemCards: [String: SystemCardContent] = [:]

    /// Words the system cards again in the profile's wording now (the cards are worked out once, when the systems load, so a
    /// profile change would otherwise show the old words until the page reloaded).
    func rewordCards() { systemCards = SystemCardLink.cards(for: systems) }
    private(set) var findings: [FindingRow] = []
    /// The file's own row in the document list, when the file is a document (it opens in the reader).
    private(set) var ownDocument: FolderDocument?
    private(set) var code: Code = .loading
    @ObservationIgnored private var task: Task<Void, Never>?

    init(scope: Scope, path: String, backend: any ShellBackend) {
        self.scope = scope
        self.path = path
        self.backend = backend
    }

    var name: String { FolderPath.name(of: path) }
    var folder: String { FolderPath.parent(of: path) }
    var documentsAbout: [FileMention] { mentions.filter { !$0.isDecisionOrIdea } }
    var decisionsAndIdeas: [FileMention] { mentions.filter(\.isDecisionOrIdea) }
    /// More documents name the file than the one page the daemon sent.
    var hasMoreMentions: Bool { page?.nextCursor != nil }
    /// The index is still working, so an empty section may fill in.
    var stillReading: Bool { page.map { $0.meta.stale || $0.meta.indexing != nil } ?? false }
    var language: String? {
        if case let .lines(_, _, language) = code, let language, !language.isEmpty { return language }
        return page?.language.flatMap { $0.isEmpty ? nil : $0 }
    }

    /// The innermost system whose folder holds the file.
    var system: SystemRow? {
        systems
            .compactMap { row -> (SystemRow, Int)? in
                let root = row.rootPaths.filter { FolderPath.contains($0, path) }.max { $0.count < $1.count }
                return root.map { (row, $0.count) }
            }
            .max { $0.1 < $1.1 }?.0
    }

    /// Every system whose folder holds the file, the innermost first (a file in a sub-system belongs to both).
    var containingSystems: [SystemRow] {
        systems
            .compactMap { row -> (SystemRow, Int)? in
                let root = row.rootPaths.filter { FolderPath.contains($0, path) }.max { $0.count < $1.count }
                return root.map { (row, $0.count) }
            }
            .sorted { $0.1 > $1.1 }.map(\.0)
    }

    func start() {
        guard task == nil else { return }
        reload()
    }

    func reload() {
        task?.cancel()
        phase = .loading
        code = .loading
        task = Task { [weak self] in await self?.load() }
    }

    func stop() {
        task?.cancel()
        task = nil
    }

    private func load() async {
        let backend = backend
        let scope = scope
        let path = path
        do {
            let page = try await backend.filesPage(FilesPageParams(scope: scope, path: path, limit: 200))
            guard !Task.isCancelled else { return }
            self.page = page
            // The rest is extra: a failure leaves a section empty or says why, never fails the page.
            async let treeLoad = FolderTreeCache.shared.tree(scope: scope) { params in try await backend.documentsList(params) }
            async let systemsLoad = FolderPageModel.allSystems(scope: scope, backend: backend)
            async let findingsLoad = backend.findingsPage(FindingsListParams(scope: scope, path: path, limit: 20))
            let tree = try? await treeLoad
            systems = (try? await systemsLoad) ?? []
            findings = (try? await findingsLoad)?.findings ?? []
            ownDocument = tree?.document(path: path)
            mentions = Self.ordered(page.documents.map { FileMention(entry: $0, document: tree?.document(path: $0.doc.path)) })
            guard !Task.isCancelled else { return }
            phase = .loaded
            await loadCode(known: page.known)
        } catch is CancellationError {
        } catch {
            guard !Task.isCancelled else { return }
            phase = .failed(ShellError(client: error))
        }
    }

    private func loadCode(known: Bool) async {
        guard known else {
            code = .notIndexed
            return
        }
        do {
            let peek = try await backend.codePeek(CodePeekParams(scope: scope, path: path, lineRange: LineRange(start: 1, end: Int64(FilePage.maxLines))))
            guard !Task.isCancelled else { return }
            code = .lines(start: Int(peek.lines.startLine), peek.lines.lines, language: peek.lines.language)
        } catch {
            guard !Task.isCancelled else { return }
            code = .unavailable(FileText.string("file.code.unavailable"))
        }
    }

    /// Newest first (the document list's change date), documents with no date after, then by path.
    private static func ordered(_ mentions: [FileMention]) -> [FileMention] {
        mentions.sorted { a, b in
            switch (a.document?.lastChangedAt, b.document?.lastChangedAt) {
            case let (x?, y?) where x != y: x > y
            case (_?, nil): true
            case (nil, _?): false
            default: a.entry.doc.path < b.entry.doc.path
            }
        }
    }
}

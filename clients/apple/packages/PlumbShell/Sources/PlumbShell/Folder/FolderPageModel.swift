import Foundation
import Observation
import PlumbClient

/// The two ways a folder page shows (design/ideas.directory-links.md §6.1): Overview, a plain-language summary for
/// people who are not technical, and Files, the README and the contents for developers.
public enum FolderView: String, CaseIterable, Sendable {
    case overview, files

    public var title: LocalizedStringResource {
        switch self {
        case .overview: FolderText.string("folder.view.overview")
        case .files: FolderText.string("folder.view.files")
        }
    }

    public var symbolName: String {
        switch self {
        case .overview: "square.grid.2x2"
        case .files: "list.bullet.indent"
        }
    }
}

public enum FolderPage {
    /// The profile setting behind the Overview | Files control (b2-38's API): a developer opens on Files, everyone
    /// else on Overview. Settings › General lists it under "What this changes".
    public static let viewSetting = ProfileSetting<FolderView>(
        id: "folder.view",
        title: FolderText.string("folder.setting.title"),
        valueTitle: { $0.title },
        defaultFor: { $0 == .developer ? .files : .overview }
    )

    /// Registers the folder page's profile settings; call once at launch (registering again replaces).
    @MainActor public static func registerSettings() {
        ProfileRegistry.shared.register(viewSetting)
        ProfileRegistry.shared.register(FilePage.codeSetting)
    }
}

/// What a folder page shows: the folder tree of the repository's documents, the systems found in it and the
/// folder's README text. Built from existing reads only (documents.list with paths, documents.source for the README,
/// systems.list); no folder op of its own (decisions/b2-40-folder-page.md).
@MainActor
@Observable
final class FolderPageModel {
    enum Phase: Equatable {
        case loading
        case failed(ShellError)
        case loaded

    }

    enum ReadmeText: Equatable {
        case none
        case loading
        case lines([String])
        case unavailable
    }

    let scope: Scope
    let path: String
    private let backend: any ShellBackend
    private(set) var phase: Phase = .loading
    private(set) var tree: FolderTree = .empty
    private(set) var systems: [SystemRow] = [] {
        didSet { systemCards = SystemCardLink.cards(for: systems) }
    }
    /// Each system's card text, worked out once when the systems load (never while drawing), by system key.
    private(set) var systemCards: [String: SystemCardContent] = [:]

    /// Words the system cards again in the profile's wording now (the cards are worked out once, when the systems load, so a
    /// profile change would otherwise show the old words until the page reloaded).
    func rewordCards() { systemCards = SystemCardLink.cards(for: systems) }
    private(set) var readme: ReadmeText = .none
    /// The folder's direct children, every kind of file (folders.list); nil while loading or when the daemon has no
    /// folder listing (then the page falls back to the documents-only tree).
    private(set) var entries: [FolderEntry]?
    /// True when the listing stopped at its cap.
    private(set) var entriesPartial = false
    /// True once the snapshot is known to hold something under this folder, documents or not.
    private(set) var entriesKnown = false
    /// Decisions and ideas recorded in documents inside this folder.
    private(set) var concerning: [FolderConcern] = []
    /// What may need a look in this folder (findings about anything under it): the first page and the open total.
    private(set) var attention: [FindingRow] = []
    private(set) var attentionTotal = 0
    private(set) var attentionLoaded = false
    /// True while the index behind the findings is still being read, so "nothing here" may change.
    private(set) var stillReading = false
    /// What the contents outline knows of each subfolder the person has opened (the disclosure triangle), by path.
    private(set) var listings: [String: ChildListing] = [:]
    /// Documents that name this folder itself (link to it or mention it), and how the check went.
    private(set) var mentions: [FileMention] = []
    private(set) var mentionsState: MentionsState = .loading
    private(set) var mentionsMore = false
    @ObservationIgnored private var task: Task<Void, Never>?
    @ObservationIgnored private var listingTasks: [String: Task<Void, Never>] = [:]

    /// One opened subfolder's children: being read, read, or not readable (with a way to try again).
    enum ChildListing: Equatable {
        case loading
        case loaded(entries: [FolderEntry], partial: Bool)
        case failed
    }

    enum MentionsState: Equatable {
        case loading, loaded, unavailable
    }

    init(scope: Scope, path: String, backend: any ShellBackend) {
        self.scope = scope
        self.path = path
        self.backend = backend
    }

    /// The folder's node: from the documents tree, or an empty one for a folder the listing knows (code, assets).
    var node: FolderTree.Node? { tree.node(path) ?? (entriesKnown ? FolderTree.Node(path: path) : nil) }

    /// The documents that sit directly in this folder, in name order.
    var documentsHere: [FolderDocument] { node?.documents ?? [] }
    /// The subfolders, as paths in name order: all of them from the listing, else those that hold a document.
    var subfolders: [String] {
        guard let entries else { return node?.folders ?? [] }
        return entries.filter(\.isFolder).map(\.path).sorted { FolderPath.precedes(FolderPath.name(of: $0), FolderPath.name(of: $1)) }
    }

    /// How many direct children are files (anything but a folder), and how many are folders; nil without a listing.
    var fileCount: Int? { entries.map { $0.filter { !$0.isFolder }.count } }
    var folderCount: Int? { entries.map { $0.filter(\.isFolder).count } }
    var readmeDocument: FolderDocument? { node?.readme }

    /// Systems rooted in this folder or below it, biggest first (the main areas). At the root only the top-level
    /// systems, so a nested system does not crowd its parent out.
    var areas: [SystemRow] {
        let inside = systems.filter { row in
            row.rootPaths.contains { FolderPath.contains(path, $0) && $0 != path }
        }
        let shown = path.isEmpty ? inside.filter { $0.parentKey == nil } : inside
        return shown.sorted { $0.sourceFiles > $1.sourceFiles }
    }

    /// The system whose root this folder is (the page is that system's page in the spec; here it links to it).
    var ownSystem: SystemRow? { systems.first { $0.rootPaths.contains(path) && !path.isEmpty } }

    /// The innermost system this folder sits inside without being its root ("Part of Engine Trim").
    var enclosingSystem: SystemRow? {
        systems
            .compactMap { row -> (SystemRow, Int)? in
                let root = row.rootPaths.filter { !$0.isEmpty && $0 != path && FolderPath.contains($0, path) }.max { $0.count < $1.count }
                return root.map { (row, $0.count) }
            }
            .max { $0.1 < $1.1 }?.0
    }

    /// Things Plumb noticed may be out of date, across the systems in this folder.
    var openFindings: Int { areas.reduce(0) { $0 + Int(clamping: $1.openFindings ?? 0) } + Int(clamping: ownSystem?.openFindings ?? 0) }

    func start() {
        guard task == nil else { return }
        reload()
    }

    func reload() {
        task?.cancel()
        phase = .loading
        task = Task { [weak self] in await self?.load() }
    }

    func stop() {
        task?.cancel()
        task = nil
        for task in listingTasks.values { task.cancel() }
        listingTasks = [:]
    }

    /// Reads one subfolder's children when its disclosure triangle opens (no-op while reading or once read).
    /// `retry` reads again after a failure.
    func loadChildren(of folder: String, retry: Bool = false) {
        if let state = listings[folder], !(retry && state == .failed) { return }
        listings[folder] = .loading
        let backend = backend, scope = scope
        listingTasks[folder] = Task { [weak self] in
            var all: [FolderEntry] = []
            var cursor: String?
            do {
                repeat {
                    let page = try await backend.foldersList(FoldersListParams(scope: scope, path: folder, cursor: cursor, limit: 500))
                    all.append(contentsOf: page.entries)
                    cursor = page.nextCursor
                } while cursor != nil && all.count < Self.entryCap
                guard !Task.isCancelled else { return }
                self?.listings[folder] = .loaded(entries: all, partial: cursor != nil)
            } catch {
                guard !Task.isCancelled else { return }
                self?.listings[folder] = .failed
            }
        }
    }

    /// The rows under an opened subfolder: its children, or one status row saying what is happening.
    func children(of folder: String) -> [FolderItem] {
        switch listings[folder] {
        case nil, .loading?:
            return [FolderItem.status(.reading, in: folder)]
        case .failed?:
            return [FolderItem.status(.failed, in: folder)]
        case let .loaded(entries, partial)?:
            var rows = FolderItem.contents(entries: entries, children: { [self] in children(of: $0) })
            if rows.isEmpty { rows = [FolderItem.status(.empty, in: folder)] }
            if partial { rows.append(FolderItem.status(.partial, in: folder)) }
            return rows
        }
    }

    /// Documents that link to or mention this folder by its own path (`files.page` answers for any path; a document
    /// that names a file inside the folder is on that file's page, not here). Not asked for the repository root.
    private func loadMentions() async {
        guard !path.isEmpty else {
            mentionsState = .loaded
            return
        }
        do {
            let page = try await backend.filesPage(FilesPageParams(scope: scope, path: path, limit: 50))
            guard !Task.isCancelled else { return }
            let rows = page.documents.map { entry in
                FileMention(entry: entry, document: tree.document(path: entry.doc.path))
            }
            mentions = rows.sorted { a, b in
                switch (a.document?.lastChangedAt, b.document?.lastChangedAt) {
                case let (x?, y?) where x != y: x > y
                case (_?, nil): true
                case (nil, _?): false
                default: a.entry.doc.path < b.entry.doc.path
                }
            }
            mentionsMore = page.nextCursor != nil
            mentionsState = .loaded
        } catch {
            guard !Task.isCancelled else { return }
            mentionsState = .unavailable
        }
    }

    private func load() async {
        let backend = backend
        let scope = scope
        do {
            async let treeLoad = FolderTreeCache.shared.tree(scope: scope) { params in try await backend.documentsList(params) }
            async let systemsLoad = Self.allSystems(scope: scope, backend: backend)
            let tree = try await treeLoad
            // Systems are extra: a failure there leaves the areas out, never the page.
            let systems = (try? await systemsLoad) ?? []
            guard !Task.isCancelled else { return }
            self.tree = tree
            self.systems = systems
            await loadListing()
            guard !Task.isCancelled else { return }
            phase = .loaded
            async let extras: Void = loadExtras()
            async let mentionsLoad: Void = loadMentions()
            await loadReadme()
            await extras
            await mentionsLoad
        } catch is CancellationError {
        } catch {
            guard !Task.isCancelled else { return }
            phase = .failed(ShellError(client: error))
        }
    }

    /// The folder's children, every kind of file. A daemon without the op leaves `entries` nil and the page keeps
    /// the documents-only outline; the page never fails for it.
    private func loadListing() async {
        var all: [FolderEntry] = []
        var cursor: String?
        do {
            repeat {
                let page = try await backend.foldersList(FoldersListParams(scope: scope, path: path, cursor: cursor, limit: 500))
                entriesKnown = entriesKnown || page.known
                all.append(contentsOf: page.entries)
                cursor = page.nextCursor
            } while cursor != nil && all.count < Self.entryCap
            entries = all
            entriesPartial = cursor != nil
        } catch {
            entries = nil
        }
    }

    static let entryCap = 3000

    /// Decisions and ideas recorded in this folder's documents, and what needs a look here. Both are extras: a
    /// failure leaves the section out rather than the page.
    private func loadExtras() async {
        let backend = backend, scope = scope, path = path
        async let concern = Self.concerns(scope: scope, path: path, backend: backend)
        async let findings = try? backend.findingsPage(FindingsListParams(scope: scope, path: path.isEmpty ? nil : path + "/", limit: 10))
        let found = (try? await concern) ?? []
        let page = await findings
        guard !Task.isCancelled else { return }
        concerning = found
        attention = page?.findings ?? []
        attentionTotal = Int(clamping: page.map { $0.counts.confirmed + $0.counts.suspected } ?? 0)
        attentionLoaded = page != nil
        stillReading = page.map { $0.meta.stale || $0.meta.indexing != nil } ?? false
    }

    /// The decisions and ideas whose source document is inside `path` (the repository root: none, since all of them
    /// would be "about" it), newest first as the lists give them.
    static func concerns(scope: Scope, path: String, backend: any ShellBackend) async throws -> [FolderConcern] {
        guard !path.isEmpty else { return [] }
        var result: [FolderConcern] = []
        var cursor: String?
        repeat {
            let page = try await backend.decisionsList(DecisionsListParams(scope: scope, cursor: cursor, limit: 200))
            result += page.decisions.compactMap { row in
                row.sourcePath.flatMap { FolderPath.contains(path, $0) ? FolderConcern(kind: .decision, key: row.key, title: row.title, status: row.status, sourcePath: $0) : nil }
            }
            cursor = page.nextCursor
        } while cursor != nil && result.count < 50
        cursor = nil
        repeat {
            let page = try await backend.ideasList(IdeasListParams(scope: scope, cursor: cursor, limit: 200))
            result += page.ideas.compactMap { row in
                row.sourcePath.flatMap { FolderPath.contains(path, $0) ? FolderConcern(kind: .idea, key: row.key, title: row.title, status: row.status, sourcePath: $0) : nil }
            }
            cursor = page.nextCursor
        } while cursor != nil && result.count < 100
        return result
    }

    private func loadReadme() async {
        guard let document = readmeDocument else {
            readme = .none
            return
        }
        readme = .loading
        do {
            let page = try await backend.documentsSource(DocumentsSourceParams(scope: scope, docUID: document.docUID, limit: 600))
            guard !Task.isCancelled else { return }
            readme = .lines(page.lines.map(\.text))
        } catch {
            guard !Task.isCancelled else { return }
            readme = .unavailable
        }
    }

    static func allSystems(scope: Scope, backend: any ShellBackend) async throws -> [SystemRow] {
        var rows: [SystemRow] = []
        var cursor: String?
        repeat {
            let page = try await backend.systemsList(SystemsListParams(scope: scope, cursor: cursor))
            rows.append(contentsOf: page.systems)
            cursor = page.nextCursor
        } while cursor != nil && rows.count < 5000
        return rows
    }
}

/// One folder tree per scope for a short while, so walking up and down folders (⌘↑, the breadcrumb) does not list
/// the repository's documents again for every page.
@MainActor
final class FolderTreeCache {
    static let shared = FolderTreeCache()
    private var entries: [Scope: (tree: FolderTree, at: Date)] = [:]
    private static let lifetime: TimeInterval = 30

    func tree(scope: Scope, list: @escaping FolderTreeLoader.ListPage) async throws -> FolderTree {
        if let entry = entries[scope], Date().timeIntervalSince(entry.at) < Self.lifetime {
            return entry.tree
        }
        let tree = try await FolderTreeLoader.load(scope: scope, list: list)
        entries[scope] = (tree, Date())
        return tree
    }
}

/// A decision or an idea recorded in a document inside the folder (the folder page's "Decisions and ideas").
struct FolderConcern: Hashable, Identifiable {
    enum Kind: Hashable { case decision, idea }

    let kind: Kind
    let key: String
    let title: String
    let status: String
    let sourcePath: String

    var id: String { "\(kind)-\(key)" }
}

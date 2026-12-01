import Foundation
import PlumbClient

/// Repository-relative folder paths: "" is the repository's root folder, "src/trim" a folder in it (no leading or
/// trailing slash, as the wire gives paths).
public enum FolderPath {
    /// The folder that holds `path` (a file or a folder); "" for anything at the top level.
    public static func parent(of path: String) -> String {
        guard let slash = path.lastIndex(of: "/") else { return "" }
        return String(path[..<slash])
    }

    /// The last component ("trim" for "src/trim"); the path itself when it has no slash.
    public static func name(of path: String) -> String {
        guard let slash = path.lastIndex(of: "/") else { return path }
        return String(path[path.index(after: slash)...])
    }

    /// The folders from the top down to `folder`, without the root: "src/trim" gives ["src", "src/trim"].
    public static func ancestry(of folder: String) -> [String] {
        guard !folder.isEmpty else { return [] }
        var result: [String] = []
        var current = ""
        for part in folder.split(separator: "/") {
            current = current.isEmpty ? String(part) : current + "/" + part
            result.append(current)
        }
        return result
    }

    /// The direct child of `folder` that is `path` or holds it; nil when `path` is not inside `folder`.
    public static func child(of folder: String, holding path: String) -> String? {
        guard path != folder, contains(folder, path) else { return nil }
        let rest = folder.isEmpty ? Substring(path) : path.dropFirst(folder.count + 1)
        guard let first = rest.split(separator: "/").first else { return nil }
        return folder.isEmpty ? String(first) : folder + "/" + first
    }

    /// True when `path` is `folder` or inside it ("" holds everything).
    public static func contains(_ folder: String, _ path: String) -> Bool {
        folder.isEmpty || path == folder || path.hasPrefix(folder + "/")
    }

    /// Finder's name order: numbers in names compare as numbers, case and diacritics follow the locale.
    static func precedes(_ lhs: String, _ rhs: String) -> Bool {
        lhs.localizedStandardCompare(rhs) == .orderedAscending
    }
}

/// One document as the folder views show it: the wire's document row, kept small.
public struct FolderDocument: Hashable, Sendable, Identifiable {
    public let docUID: String
    public let path: String
    public let title: String
    public let kind: String
    public let summary: String?
    public let lastChangedAt: Date?

    public var id: String { docUID }
    public var fileName: String { FolderPath.name(of: path) }
    public var folder: String { FolderPath.parent(of: path) }

    /// A folder's README speaks for it (GitHub, Finder's Quick Look of a project): README, README.md, readme.markdown.
    public var isReadme: Bool {
        let base = fileName.split(separator: ".").first.map(String.init) ?? fileName
        return base.caseInsensitiveCompare("readme") == .orderedSame
    }

    public init(docUID: String, path: String, title: String, kind: String = "", summary: String? = nil, lastChangedAt: Date? = nil) {
        self.docUID = docUID
        self.path = path
        self.title = title
        self.kind = kind
        self.summary = summary
        self.lastChangedAt = lastChangedAt
    }

    init(_ row: DocumentRow) {
        self.init(docUID: row.docUID, path: row.path, title: row.title, kind: row.kind, summary: row.summary, lastChangedAt: row.lastChangedAt)
    }
}

/// The folders the indexed documents live in, built from one paged `documents.list` (no backend op of its own: a
/// folder Plumb knows is a folder that holds a document, at any depth). Folders sort before documents, each in
/// Finder's name order.
public struct FolderTree: Sendable {
    public struct Node: Sendable {
        public var path: String
        /// Direct subfolders, as paths, in name order.
        public var folders: [String] = []
        /// Direct documents, in file name order.
        public var documents: [FolderDocument] = []
        /// Documents at any depth below this folder.
        public var totalDocuments = 0
        /// The newest change of any document at any depth.
        public var lastChangedAt: Date?

        public var name: String { FolderPath.name(of: path) }
        public var readme: FolderDocument? { documents.first(where: \.isReadme) }
        public var isEmpty: Bool { folders.isEmpty && documents.isEmpty }
    }

    public private(set) var nodes: [String: Node] = ["": Node(path: "")]
    /// True when the listing stopped at its cap: the counts are "at least".
    public private(set) var isPartial = false

    public static let empty = FolderTree(documents: [])

    public init(documents: [FolderDocument], isPartial: Bool = false) {
        self.isPartial = isPartial
        for document in documents {
            let folder = document.folder
            nodes[folder, default: Node(path: folder)].documents.append(document)
            var child = folder
            // Register the chain up to the root, counting the document in every ancestor.
            while true {
                nodes[child, default: Node(path: child)].totalDocuments += 1
                if let date = document.lastChangedAt, date > (nodes[child]?.lastChangedAt ?? .distantPast) {
                    nodes[child]?.lastChangedAt = date
                }
                if child.isEmpty { break }
                let parent = FolderPath.parent(of: child)
                if nodes[parent]?.folders.contains(child) != true {
                    nodes[parent, default: Node(path: parent)].folders.append(child)
                }
                child = parent
            }
        }
        for key in nodes.keys {
            nodes[key]?.folders.sort { FolderPath.precedes(FolderPath.name(of: $0), FolderPath.name(of: $1)) }
            nodes[key]?.documents.sort { FolderPath.precedes($0.fileName, $1.fileName) }
        }
    }

    public func node(_ path: String) -> Node? { nodes[path] }

    public func document(path: String) -> FolderDocument? {
        nodes[FolderPath.parent(of: path)]?.documents.first { $0.path == path }
    }

    /// The document before (`offset` -1) or after (+1) `path` in its folder, in the order the folder lists them.
    public func neighbour(of path: String, offset: Int) -> FolderDocument? {
        guard let documents = nodes[FolderPath.parent(of: path)]?.documents,
              let index = documents.firstIndex(where: { $0.path == path }) else { return nil }
        let target = index + offset
        return documents.indices.contains(target) ? documents[target] : nil
    }
}

/// Loads a `FolderTree` through any `documents.list` (the shell's backend, or the reader's own client).
public enum FolderTreeLoader {
    public typealias ListPage = @Sendable (DocumentsListParams) async throws -> DocumentsListResult

    /// The most documents one tree holds. Docs only (never source files), so even kernel-size repositories stay in
    /// the low thousands; past this the tree says it is partial. Not measured on a large repository yet.
    public static let cap = 20000

    public static func load(scope: Scope, pathPrefix: String? = nil, list: ListPage) async throws -> FolderTree {
        var documents: [FolderDocument] = []
        var cursor: String?
        repeat {
            try Task.checkCancellation()
            let page = try await list(DocumentsListParams(scope: scope, pathPrefix: pathPrefix, cursor: cursor, limit: 200)) // documents.list allows at most 200 (S10)
            documents.append(contentsOf: page.items.map(FolderDocument.init))
            cursor = page.nextCursor
        } while cursor != nil && documents.count < cap
        return FolderTree(documents: documents, isPartial: cursor != nil)
    }
}

import Foundation
import PlumbClient

/// The document a session shows: the scope the user reads in and the stable doc uid.
public struct ReaderTarget: Hashable, Sendable {
    public var scope: Scope
    public var docUID: String

    public init(scope: Scope, docUID: String) {
        self.scope = scope
        self.docUID = docUID
    }
}

/// The last version plumbd indexed, shown when the file itself cannot be (deleted, unreadable). The text is the
/// session's `document` when its render arrived.
public struct LastIndexedVersion: Hashable, Sendable {
    public var commit: String?

    public init(commit: String?) {
        self.commit = commit
    }

    /// Seven characters, as everywhere in the UI.
    public var shortCommit: String? { commit.map { String($0.prefix(7)) } }
}

/// Which of the reader's states the session is in (APP_DESIGN 4.5.9 states table, 4.5.24 rules). The data belongs to
/// the session (`detail`, `document`, `overlays`), so appending a page does not change the state value and the
/// views observe each piece on its own.
public enum ReaderState: Hashable, Sendable {
    /// Nothing opened.
    case idle
    /// documents.get and the first render page are in flight. `document` shows as soon as its first page arrives.
    case loading
    /// The rendered document (more pages may still be arriving).
    case loaded
    /// An empty file, rendered honestly.
    case emptyFile
    /// Deleted since the index: the last version from git with the Deleted banner.
    case deletedSinceIndex(LastIndexedVersion)
    /// Over 2 MB: source mode only, progressive, with a note.
    case tooLarge
    /// One sentence and at most one action; the last indexed version when plumbd has one.
    case error(ReaderError, lastIndexed: LastIndexedVersion?)

    /// The Deleted banner shows.
    public var showsDeletedBanner: Bool {
        if case .deletedSinceIndex = self {
            true
        } else {
            false
        }
    }
}

/// The reader's three modes; the views are m6b-19's.
public enum ReaderMode: String, CaseIterable, Sendable, Hashable {
    case rendered
    case source
    case changesSinceVerified

    public var localizedName: String { ReaderCatalog.required("reader.mode.\(rawValue)") }
}

public extension RenderContext.Style {
    var localizedName: String { ReaderCatalog.required("reader.style.\(rawValue)") }
}

/// What a commit of staged updates changed, for the view to restore the reading position.
public struct ReaderCommit: Equatable, Sendable {
    /// The staged changes the commit applied.
    public struct Applied: OptionSet, Sendable {
        public let rawValue: Int
        public init(rawValue: Int) {
            self.rawValue = rawValue
        }

        public static let content = Applied(rawValue: 1)
        public static let overlays = Applied(rawValue: 2)
        public static let detail = Applied(rawValue: 4)
        public static let deleted = Applied(rawValue: 8)
    }

    public var applied: Applied
    /// Where the reading position now sits in the installed text (UTF-16), by source offset; nil when nothing
    /// changed or the position is not in the document.
    public var renderedOffset: Int?

    public static let nothing = ReaderCommit(applied: [], renderedOffset: nil)
}

extension DocumentDetail {
    /// This detail with the parts outside the reading surface (header, clocks, provenance, counts, size, meta) taken
    /// from a newer one; banners, content, empty, mode limit and read problem stay.
    func takingLiveFields(from latest: DocumentDetail) -> DocumentDetail {
        var merged = self
        merged.header = latest.header
        merged.clocks = latest.clocks
        merged.provenance = latest.provenance
        merged.tabCounts = latest.tabCounts
        merged.meta = latest.meta
        return merged
    }
}

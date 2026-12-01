import Foundation
import PlumbClient

/// Which sections the Thread lists (HIG: a sidebar lists everything and tracks the position; filtering is the user's
/// choice, not a side effect of scrolling). Persisted per user.
enum ThreadScope: String, CaseIterable, Sendable {
    case allSections
    case thisSection

    static let defaultsKey = "plumb.reader.thread.scope"

    static func stored(in defaults: UserDefaults) -> ThreadScope {
        defaults.string(forKey: defaultsKey).flatMap(ThreadScope.init(rawValue:)) ?? .allSections
    }

    var title: String {
        switch self {
        case .allSections: ThreadText.string("scope.all", "All sections")
        case .thisSection: ThreadText.string("scope.this", "This section")
        }
    }
}

/// The document's headings in reading order, and which heading each block falls under: what the Thread groups by.
/// Built from the blocks installed so far; the pane regroups as pages arrive.
struct ThreadOutline: Equatable, Sendable {
    /// The group for text above the first heading.
    static let startID = "thread.start"

    struct Entry: Equatable, Sendable {
        /// The heading block's id, or `startID`.
        var id: String
        var title: String
        var isStart: Bool { id == ThreadOutline.startID }
    }

    private(set) var entries: [Entry] = []
    private(set) var entryOfBlock: [String: Int] = [:]

    init(document: RenderDocument?) {
        guard let document else { return }
        var current: Int?
        for block in document.blocks {
            if block.kind == .heading {
                let title = String(block.text.characters).trimmingCharacters(in: .whitespacesAndNewlines)
                entries.append(Entry(id: block.id, title: title))
                current = entries.count - 1
            } else if current == nil {
                entries.append(Entry(id: Self.startID, title: ""))
                current = 0
            }
            entryOfBlock[block.id] = current
        }
    }

    /// The group the reading position falls in.
    func groupID(for section: ThreadSection) -> String {
        section.blockID ?? Self.startID
    }

    /// "Introduction" for the text above the first heading; "Whole document" when there is no heading at all.
    func title(of entry: Entry) -> String {
        if !entry.isStart {
            return entry.title.isEmpty ? ThreadText.string("group.untitled", "Untitled section") : entry.title
        }
        return entries.count > 1
            ? ThreadText.string("group.start", "Introduction")
            : ThreadText.string("pane.wholeDocument", "Whole document")
    }
}

/// One heading's worth of the Thread: the files and symbols its paragraphs name.
struct ThreadGroup: Identifiable, Equatable, Sendable {
    enum Kind: Sendable {
        /// A heading of the document.
        case section
        /// Code the document sits near but no paragraph names (the subsystem it lives in).
        case related
        /// Named only in paragraphs that have not arrived yet.
        case later
    }

    var id: String
    var kind: Kind
    var title: String
    var rows: [ThreadRowModel]

    static let relatedID = "thread.related"
    static let laterID = "thread.later"

    /// "3 items" for the header and VoiceOver.
    var countText: String {
        rows.count == 1
            ? ThreadText.string("group.count.one", "1 item")
            : ThreadText.format("group.count.other", "%d items", rows.count)
    }

    /// Files each group names a row in: a row several sections discuss is in each of them, in rank order. Rows with
    /// no paragraph go last under "Related code"; rows whose paragraphs are not installed yet go under "Further down"
    /// until they are. Sections with nothing to list are left out.
    static func groups(rows: [ThreadRowModel], outline: ThreadOutline, documentIsComplete: Bool) -> [ThreadGroup] {
        var perEntry = [[ThreadRowModel]](repeating: [], count: outline.entries.count)
        var related: [ThreadRowModel] = []
        var later: [ThreadRowModel] = []
        for row in rows {
            if row.blockIDs.isEmpty {
                related.append(row)
                continue
            }
            var placed: [Int: [String]] = [:]
            for block in row.blockIDs {
                if let entry = outline.entryOfBlock[block] {
                    placed[entry, default: []].append(block)
                }
            }
            if placed.isEmpty {
                if documentIsComplete { related.append(row) } else { later.append(row) }
                continue
            }
            for (entry, blocks) in placed {
                perEntry[entry].append(row.placed(in: outline.entries[entry].id, blocks: blocks))
            }
        }
        var groups: [ThreadGroup] = []
        for (index, entry) in outline.entries.enumerated() where !perEntry[index].isEmpty {
            groups.append(ThreadGroup(id: entry.id, kind: .section, title: outline.title(of: entry), rows: perEntry[index]))
        }
        if !later.isEmpty {
            groups.append(ThreadGroup(id: laterID, kind: .later, title: ThreadText.string("group.later", "Further down"), rows: later))
        }
        if !related.isEmpty {
            groups.append(ThreadGroup(id: relatedID, kind: .related, title: ThreadText.string("group.related", "Related code"), rows: related))
        }
        return groups
    }
}

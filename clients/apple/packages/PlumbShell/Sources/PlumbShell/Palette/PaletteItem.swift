import Foundation

/// What a palette row is. The raw order is the section order of the panel (APP_DESIGN 4.5.18: Systems, Documents,
/// Decisions, then Commands; Ideas follow the Decisions).
public enum PaletteKind: Int, Codable, CaseIterable, Hashable, Sendable {
    case system, document, decision, idea, command

    /// The SF Symbol of the row.
    var symbolName: String {
        switch self {
        case .system: "cube"
        case .document: "doc.text"
        case .decision: "signpost.right.and.left"
        case .idea: "lightbulb"
        case .command: "command"
        }
    }
}

/// What Return does with a row.
public enum PaletteTarget: Codable, Hashable, Sendable {
    case document(docUID: String, path: String, anchor: String?)
    case system(key: String)
    case decision(key: String)
    case idea(key: String)
    case command(id: String)
}

/// One row of the palette.
public struct PaletteItem: Identifiable, Codable, Hashable, Sendable {
    public var id: String
    public var kind: PaletteKind
    public var title: String
    /// Trailing words of the row: a path, a status, or the menu a command is in.
    public var detail: String?
    /// Matching text of a document section hit, untrusted repository content.
    public var snippet: String?
    /// The key chord of a command, as the Mac writes it (⇧⌘B).
    public var shortcut: String?
    /// The query words that matched (VoiceOver and the tooltip say why the row is here).
    public var matched: [String]
    /// Higher is better; only the order within a section matters.
    public var score: Double
    public var target: PaletteTarget
    /// The daemon's matched characters of `title` and `snippet` (code point offsets), when the row is a search hit;
    /// rows matched on this side highlight `matched` instead.
    public var titleRanges: [PaletteRange]?
    public var snippetRanges: [PaletteRange]?
    /// The search hit's id and kind, for `knowledge.recordPick` when the row is opened (search learning).
    public var pick: PalettePick?
    /// What the top row of an understood question says (statement, status, reason); nil for every other row.
    public var answer: PaletteAnswer?

    public init(
        id: String, kind: PaletteKind, title: String, detail: String? = nil, snippet: String? = nil, shortcut: String? = nil,
        matched: [String] = [], score: Double = 0, target: PaletteTarget,
        titleRanges: [PaletteRange]? = nil, snippetRanges: [PaletteRange]? = nil, pick: PalettePick? = nil, answer: PaletteAnswer? = nil
    ) {
        self.id = id
        self.kind = kind
        self.title = title
        self.detail = detail
        self.snippet = snippet
        self.shortcut = shortcut
        self.matched = matched
        self.score = score
        self.target = target
        self.titleRanges = titleRanges
        self.snippetRanges = snippetRanges
        self.pick = pick
        self.answer = answer
    }
}

/// Matched characters [start, end) of a text, in Unicode scalar (code point) offsets, as the daemon sends them.
public struct PaletteRange: Codable, Hashable, Sendable {
    public var start: Int
    public var end: Int

    public init(start: Int, end: Int) {
        self.start = start
        self.end = end
    }
}

/// What `knowledge.recordPick` is told when a row is opened: the hit's id and kind.
public struct PalettePick: Codable, Hashable, Sendable {
    public var id: String
    public var kind: String

    public init(id: String, kind: String) {
        self.id = id
        self.kind = kind
    }
}

/// One group of rows under a heading. `kind` is nil for the Recent group (rows of every kind).
public struct PaletteSection: Identifiable, Hashable, Sendable {
    public var kind: PaletteKind?
    public var items: [PaletteItem]
    /// The first row of an understood question: the answer itself, above the sections (Spotlight's top hit).
    public var isAnswer = false

    public var id: String { isAnswer ? "answer" : kind.map { "kind-\($0.rawValue)" } ?? "recent" }

    public init(kind: PaletteKind?, items: [PaletteItem], isAnswer: Bool = false) {
        self.kind = kind
        self.items = items
        self.isAnswer = isAnswer
    }
}

/// A leading character that narrows the search (APP_DESIGN 4.5.18). Only the prefixes whose data exists today:
/// `>` commands, `#` systems, `!d` decisions and `/` document paths. `?` (Ask) and the rest are plain text.
public enum PalettePrefix: Hashable, Sendable {
    case none, commands, systems, decisions, paths

    /// The prefix a query starts with, and the query without it.
    public static func parse(_ query: String) -> (prefix: PalettePrefix, rest: String) {
        let trimmed = query.drop(while: { $0 == " " })
        if trimmed.hasPrefix(">") { return (.commands, String(trimmed.dropFirst())) }
        if trimmed.hasPrefix("#") { return (.systems, String(trimmed.dropFirst())) }
        if trimmed.hasPrefix("/") { return (.paths, String(trimmed.dropFirst())) }
        if trimmed.hasPrefix("!d"), trimmed.count == 2 || trimmed.dropFirst(2).first == " " { return (.decisions, String(trimmed.dropFirst(2))) }
        return (.none, String(query))
    }

    /// The kinds this prefix searches; nil is all of them.
    var kinds: Set<PaletteKind>? {
        switch self {
        case .none: nil
        case .commands: [.command]
        case .systems: [.system]
        case .decisions: [.decision]
        case .paths: [.document]
        }
    }
}

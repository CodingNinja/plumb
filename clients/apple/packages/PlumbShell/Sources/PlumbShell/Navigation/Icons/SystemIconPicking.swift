import Foundation

/// What the matcher knows about one system when it picks an icon: the plain facts the Systems list already sends.
public struct SystemIconInput: Hashable, Sendable {
    /// The system's key in its repository (the same key the store files the icon under).
    public let key: String
    public let title: String
    /// The folders the system covers (repository-relative paths); only their names are used.
    public let folders: [String]
    /// The one-line summary; empty when there is none yet.
    public let summary: String
    /// The repository the system is in; the store fills it in. A model needs it to ask about the right repository.
    public var repoID: String

    public init(key: String, title: String, folders: [String] = [], summary: String = "", repoID: String = "") {
        self.repoID = repoID
        self.key = key
        self.title = title
        self.folders = folders
        self.summary = summary
    }
}

/// The seam for choosing a system's icon (design/ideas.drill-in-navigation.md §7). Version 1 is
/// `KeywordSymbolMatcher`. The on-device model (M9) will be another conformance, picking from the same list (follow-up
/// nav-ai-icon). The rules for any conformance:
/// - it only ever returns an id found in `symbols`, or nil for "no good match";
/// - nil makes `SystemIconStore` fall back to the keyword matcher, so a model that is unavailable changes nothing;
/// - it is never asked about a system that already has an icon (a stored or chosen pick is never overridden);
/// - the app never calls a pick made this way "AI" unless a model made it.
public protocol SystemIconPicking: Sendable {
    func pick(_ input: SystemIconInput, from symbols: [CuratedSymbol]) async -> CuratedSymbol.ID?
}

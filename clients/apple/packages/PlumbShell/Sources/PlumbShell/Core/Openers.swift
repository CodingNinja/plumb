import Foundation
import PlumbRender

/// Opens a document in the host's reader window. The host registers one only when it has a reader window
/// (m6b-27's DocumentRoute); without it `ShellEnvironment.documentOpening` is nil and every Open and doc-level
/// Verify action is absent, never disabled (never-break rule 7).
public struct DocumentOpening: Sendable {
    public enum Intent: String, Codable, Hashable, Sendable {
        /// Show the document.
        case open
        /// Show it and start the reader's Verify flow.
        case verify
        /// Show it with the reader's Implementation (Thread) pane open: the System page's Show Implementation (⌃⌘J).
        case showImplementation
    }

    public struct Request: Codable, Hashable, Sendable {
        public var repoID: String
        public var docUID: String
        /// Repository-relative path, as the wire gives it.
        public var path: String
        /// A heading anchor to scroll to.
        public var anchor: String?
        /// The lines of the document a finding points at: the reader scrolls to them and marks just that span
        /// (decisions/lead-71-evidence-highlight.md). Absent in requests saved before it existed.
        public var evidence: EvidenceTarget?
        public var intent: Intent

        public init(
            repoID: String,
            docUID: String,
            path: String,
            anchor: String? = nil,
            evidence: EvidenceTarget? = nil,
            intent: Intent = .open
        ) {
            self.repoID = repoID
            self.docUID = docUID
            self.path = path
            self.anchor = anchor
            self.evidence = evidence
            self.intent = intent
        }
    }

    /// Where a document opens: a window of the reader (the default), or a tab beside the current window's.
    public struct Placement: Hashable, Sendable {
        public var placement: LinkOpenPlacement
        /// A new tab behind the current one (⌘-click), not in front of it.
        public var inBackground: Bool

        public init(_ placement: LinkOpenPlacement, inBackground: Bool = false) {
            self.placement = placement
            self.inBackground = inBackground
        }

        /// The placement of a click or key press with `modifiers` under `preference`: the same rule as a link in a
        /// document (`LinkOpener`), so "Open links in" applies to every list and card too.
        public init(modifiers: LinkClickModifiers, preference: LinkOpenPreference) {
            let placement = LinkOpener.placement(modifiers: modifiers, preference: preference)
            self.init(placement, inBackground: placement == .newTab && LinkOpener.opensInBackground(modifiers: modifiers))
        }
    }

    private let action: @MainActor @Sendable (Request, Placement) -> Void
    private let preference: @Sendable () -> LinkOpenPreference

    /// A host that has one reader window per document: every placement opens it there.
    public init(_ action: @escaping @MainActor @Sendable (Request) -> Void) {
        self.init(placing: { request, _ in action(request) })
    }

    /// A host that also opens a tab.
    public init(
        placing action: @escaping @MainActor @Sendable (Request, Placement) -> Void,
        preference: @escaping @Sendable () -> LinkOpenPreference = { LinkOpenPreference.current() }
    ) {
        self.action = action
        self.preference = preference
    }

    /// Opens the document where the "Open links in" choice and the keys held now say: ⌘-click or ⌘↩ a tab, ⌥-click or
    /// ⌥↩ a window (see `Placement`).
    @MainActor
    public func callAsFunction(_ request: Request, modifiers: LinkClickModifiers = .current()) {
        action(request, Placement(modifiers: modifiers, preference: preference()))
    }

    /// Opens the document exactly there (a context menu's Open in New Tab, Open in New Window).
    @MainActor
    public func open(_ request: Request, at placement: Placement) {
        action(request, placement)
    }
}

/// Opens a repository file in the user's editor (Open in Editor). The host resolves the path against the
/// repository's `local_root` (only present with the `local_files` capability, S48) and only opens: nothing writes
/// the repository (never-break rule 5). Nil in `ShellEnvironment` when the host cannot open files.
public struct EditorOpening: Sendable {
    public struct Request: Codable, Hashable, Sendable {
        public var repoID: String
        /// Repository-relative path, as the wire gives it.
        public var path: String
        /// 1-based line to reveal.
        public var line: Int?

        public init(repoID: String, path: String, line: Int? = nil) {
            self.repoID = repoID
            self.path = path
            self.line = line
        }
    }

    private let action: @MainActor @Sendable (Request) -> Void

    public init(_ action: @escaping @MainActor @Sendable (Request) -> Void) {
        self.action = action
    }

    @MainActor
    public func callAsFunction(_ request: Request) {
        action(request)
    }
}

/// Shows plumbd's log in Finder (the offline state's Show Log). The reveal and the existence check are injected so a
/// test can run it without a window.
public struct LogOpening: Sendable {
    /// ~/Library/Logs/Plumb/plumbd.log, where the service writes.
    public static let defaultURL = URL(fileURLWithPath: NSHomeDirectory())
        .appending(path: "Library/Logs/Plumb/plumbd.log")

    public var url: URL
    public var exists: @Sendable (URL) -> Bool
    public var reveal: @MainActor @Sendable (URL) -> Void

    public init(
        url: URL = LogOpening.defaultURL,
        exists: @escaping @Sendable (URL) -> Bool = { FileManager.default.fileExists(atPath: $0.path) },
        reveal: @escaping @MainActor @Sendable (URL) -> Void
    ) {
        self.url = url
        self.exists = exists
        self.reveal = reveal
    }

    /// Reveals the log; false (and nothing opens) when the file does not exist yet.
    @MainActor
    @discardableResult
    public func show() -> Bool {
        guard exists(url) else { return false }
        reveal(url)
        return true
    }
}

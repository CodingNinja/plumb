import Foundation
import PlumbClient

/// What following a link, a code mention or a footnote marker in the reader does (APP_DESIGN 4.5.9, 10.5). A pure
/// function of the link's resolution and the open document, so the reader and the tests decide the same thing. The host
/// carries the action out (open a window, open the editor, open the browser); the text view only finds the link.
public enum ReaderLinkAction: Equatable, Sendable {
    /// A document of the repository, at `anchor` when the link has one.
    case openDocument(docUID: String, anchor: String?)
    /// A heading of the document that is open: the page scrolls there.
    case goToAnchor(String)
    /// A block of the document that is open (a footnote's text): the page scrolls there.
    case goToBlock(String)
    /// A source file, directory or symbol of the repository: the default editor, at `line` when known.
    case openSource(path: String, line: Int?, symbol: String?)
    /// An address on the web (or a mail address): the default browser or mail app.
    case openExternal(URL)
    /// A reference that does not resolve: nothing opens, and `reason` says why in one plain sentence.
    case unavailable(reason: String)
    /// Nothing to follow (an image, a mention with no target, an unchecked reference with no address).
    case none

    /// The schemes the reader hands to the system. Anything else (a custom scheme can launch another app) is not opened.
    static let externalSchemes: Set<String> = ["http", "https", "mailto"]

    /// The action for `link`, in the document `currentDocUID`.
    public static func resolve(_ link: LinkTarget, currentDocUID: String?) -> ReaderLinkAction {
        let resolution = link.resolution
        if link.kind == .image { return .none }
        // A footnote marker reads `[^label]` and carries the definition block as its anchor.
        if link.rawTarget.hasPrefix("[^"), link.rawTarget.hasSuffix("]") {
            return resolution.anchor.map(ReaderLinkAction.goToBlock) ?? .none
        }
        // A section that is gone still has its document: open it at the top (the tooltip says why).
        if resolution.status == .missingAnchor, let docUID = resolution.docUID, docUID != currentDocUID {
            return .openDocument(docUID: docUID, anchor: nil)
        }
        switch link.livingReference {
        case .broken:
            return .unavailable(reason: brokenReason(link))
        case .unchecked:
            if let url = externalURL(link) { return .openExternal(url) }
            if resolution.status == .outsideRepo { return .unavailable(reason: ReaderLinkText.string("link.outsideRepo")) }
            return .none
        case .resolved:
            if let docUID = resolution.docUID {
                if docUID == currentDocUID {
                    return resolution.anchor.map(ReaderLinkAction.goToAnchor) ?? .none
                }
                return .openDocument(docUID: docUID, anchor: resolution.anchor)
            }
            if let path = resolution.path, !path.isEmpty {
                return .openSource(path: path, line: resolution.line.map(Int.init), symbol: resolution.symbol)
            }
            if resolution.path == nil, resolution.symbol == nil, let anchor = resolution.anchor {
                // `#section` in the same document.
                return .goToAnchor(anchor)
            }
            return .none
        }
    }

    /// The address of an external link: the resolution's, else the written target when it is itself an address.
    static func externalURL(_ link: LinkTarget) -> URL? {
        for candidate in [link.resolution.url, link.rawTarget] {
            guard let candidate, let url = URL(string: candidate.trimmingCharacters(in: .whitespaces)),
                  let scheme = url.scheme?.lowercased(), externalSchemes.contains(scheme)
            else { continue }
            return url
        }
        return nil
    }

    /// Plain-language reason a reference does not open (design/copy/finding-cards.md wording: say what is missing).
    static func brokenReason(_ link: LinkTarget) -> String {
        let resolution = link.resolution
        let written = resolution.path ?? (link.rawTarget.isEmpty ? nil : link.rawTarget)
        func text(_ key: String, _ argument: String?) -> String {
            guard let argument, !argument.isEmpty else { return ReaderLinkText.string(key + ".plain") }
            return String(format: ReaderLinkText.string(key), argument)
        }
        switch resolution.status {
        case .missingFile: return text("link.missingFile", written)
        case .missingAnchor: return text("link.missingAnchor", resolution.anchor)
        case .missingSymbol: return text("link.missingSymbol", resolution.symbol ?? written)
        case .missingCommand: return text("link.missingCommand", written)
        case .renamed: return text("link.renamed", resolution.renamedTo)
        case .caseMismatch: return text("link.caseMismatch", resolution.path)
        case .ambiguous: return ReaderLinkText.string("link.ambiguous")
        default: return ReaderLinkText.string("link.broken")
        }
    }

    /// Whether following the link goes anywhere.
    public var navigates: Bool {
        switch self {
        case .unavailable, .none: false
        default: true
        }
    }

    /// Whether the link can also open in a window of its own (a document).
    public var canOpenInNewWindow: Bool {
        if case .openDocument = self { true } else { false }
    }

    /// The reason a broken reference does not open, for its tooltip and the notice a click shows.
    public var unavailableReason: String? {
        if case let .unavailable(reason) = self { reason } else { nil }
    }

    /// The text Copy Link puts on the pasteboard when the host has no better form (documents use a `plumb://` link):
    /// the web address, or the repository path with its line or section.
    public func copyText(for link: LinkTarget) -> String? {
        switch self {
        case let .openExternal(url): return url.absoluteString
        case let .openSource(path, line, _): return line.map { "\(path):\($0)" } ?? path
        case let .openDocument(_, anchor):
            guard let path = link.resolution.path else { return nil }
            return anchor.map { "\(path)#\($0)" } ?? path
        case let .goToAnchor(anchor): return "#" + anchor
        default: return link.rawTarget.isEmpty ? nil : link.rawTarget
        }
    }

    /// The tooltip of a link that opens: where it goes.
    public func destinationHint(for link: LinkTarget) -> String? {
        switch self {
        case let .openExternal(url): url.absoluteString
        case .openDocument where link.resolution.status == .missingAnchor:
            link.resolution.anchor.map { String(format: ReaderLinkText.string("link.missingAnchor.opensTop"), $0) }
        case .openDocument, .openSource: link.resolution.path
        default: nil
        }
    }
}

/// The reader's link wording (ReaderLinks.xcstrings); public so the host's link notices use the same table.
public enum ReaderLinkText {
    public static func string(_ key: String) -> String {
        Bundle.module.localizedString(forKey: key, value: nil, table: "ReaderLinks")
    }
}

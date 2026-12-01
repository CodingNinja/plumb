import AppKit
import Foundation
import PlumbRender

/// Where a followed link opens: the window's own tab (its back stack grows, so Back works), a new tab, or a pop-out window.
public enum LinkOpenPlacement: String, Codable, Hashable, Sendable {
    case sameTab
    case newTab
    case newWindow
}

/// The user's choice for a plain click on an in-app link (Settings > Reading > "Open links in"). b2-14 adds the
/// Settings control; the key and values live here so the control and the reader agree.
public enum LinkOpenPreference: String, CaseIterable, Codable, Hashable, Sendable {
    case sameTab
    case newTab
    case newWindow

    /// The `@AppStorage` key.
    public static let key = "reader.openLinksIn"
    public static let `default`: LinkOpenPreference = .sameTab

    /// The stored choice; an unknown or missing value is the default.
    public static func current(in defaults: UserDefaults = .standard) -> LinkOpenPreference {
        defaults.string(forKey: key).flatMap(LinkOpenPreference.init(rawValue:)) ?? .default
    }

    public var placement: LinkOpenPlacement {
        switch self {
        case .sameTab: .sameTab
        case .newTab: .newTab
        case .newWindow: .newWindow
        }
    }
}

/// The modifier keys held during a click on a link.
public struct LinkClickModifiers: OptionSet, Hashable, Sendable {
    public let rawValue: Int

    public init(rawValue: Int) {
        self.rawValue = rawValue
    }

    public static let command = LinkClickModifiers(rawValue: 1)
    public static let option = LinkClickModifiers(rawValue: 2)
    public static let shift = LinkClickModifiers(rawValue: 4)

    /// The modifier keys held right now (the click or key press being handled).
    @MainActor
    public static func current() -> LinkClickModifiers {
        let flags = NSEvent.modifierFlags
        var result: LinkClickModifiers = []
        if flags.contains(.command) { result.insert(.command) }
        if flags.contains(.option) { result.insert(.option) }
        if flags.contains(.shift) { result.insert(.shift) }
        return result
    }
}

/// What a link opens.
public enum LinkDestination: Hashable, Sendable {
    /// A document of the repository, at a heading when `anchor` is set.
    case document(docUID: String, anchor: String?)
    /// A source file, folder or symbol: the default editor.
    case source(path: String, line: Int?, symbol: String?)
    /// An address on the web or a mail address: the default browser or mail app, whatever the placement.
    case external(URL)

    /// The destination a reader link action leads to; nil for an action that opens nothing in another place (scrolling in
    /// the open document, a broken link).
    public init?(_ action: ReaderLinkAction) {
        switch action {
        case let .openDocument(docUID, anchor): self = .document(docUID: docUID, anchor: anchor)
        case let .openSource(path, line, symbol): self = .source(path: path, line: line, symbol: symbol)
        case let .openExternal(url): self = .external(url)
        case .goToAnchor, .goToBlock, .unavailable, .none: return nil
        }
    }
}

/// The ONE place every in-app link open goes through (reader links, code mentions, and any other screen that follows a
/// link). It decides the placement (the preference, then the Safari/Finder modifier conventions on top) and hands the
/// destination to the host's closure for that placement. The host owns the real windows, tabs and back stacks.
///
/// Plain click: the preference. Command-click: a new tab. Option-click and Option-Command-click: a pop-out window
/// (APP_DESIGN 4.2). Only documents have places; a source target always goes to the editor and an external address to
/// the browser, whatever the placement.
@MainActor
public struct LinkOpener {
    /// The placement for a click with `modifiers` under `preference`.
    public nonisolated static func placement(modifiers: LinkClickModifiers, preference: LinkOpenPreference) -> LinkOpenPlacement {
        if modifiers.contains(.option) { return .newWindow }
        if modifiers.contains(.command) { return .newTab }
        return preference.placement
    }

    /// A new tab opens behind the current one for ⌘-click and in front for ⌘⇧-click (Safari). A tab the preference asks
    /// for, with no modifier, opens in front: the user chose to go there.
    public nonisolated static func opensInBackground(modifiers: LinkClickModifiers) -> Bool {
        modifiers.contains(.command) && !modifiers.contains(.shift) && !modifiers.contains(.option)
    }

    /// What the host does for each placement of a document. `newTab` is nil until the host has native tabs; the opener
    /// then falls back to the same tab (b2-14 wires the real tab).
    public struct Host {
        public var sameTab: (_ docUID: String, _ anchor: String?) -> Void
        public var newTab: ((_ docUID: String, _ anchor: String?) -> Void)?
        /// A new tab that stays behind the current one (⌘-click); nil opens it in front with `newTab`.
        public var newBackgroundTab: ((_ docUID: String, _ anchor: String?) -> Void)?
        public var newWindow: (_ docUID: String, _ anchor: String?) -> Void
        public var source: (_ path: String, _ line: Int?, _ symbol: String?) -> Void
        public var external: (URL) -> Void

        public init(
            sameTab: @escaping (_ docUID: String, _ anchor: String?) -> Void,
            newTab: ((_ docUID: String, _ anchor: String?) -> Void)? = nil,
            newBackgroundTab: ((_ docUID: String, _ anchor: String?) -> Void)? = nil,
            newWindow: @escaping (_ docUID: String, _ anchor: String?) -> Void,
            source: @escaping (_ path: String, _ line: Int?, _ symbol: String?) -> Void,
            external: @escaping (URL) -> Void
        ) {
            self.sameTab = sameTab
            self.newTab = newTab
            self.newBackgroundTab = newBackgroundTab
            self.newWindow = newWindow
            self.source = source
            self.external = external
        }
    }

    private let host: Host
    private let preference: () -> LinkOpenPreference

    public init(host: Host, preference: @escaping () -> LinkOpenPreference = { LinkOpenPreference.current() }) {
        self.host = host
        self.preference = preference
    }

    /// Opens `target`; returns the placement a document opened with (nil for a source or external target).
    @discardableResult
    public func open(target: LinkDestination, modifiers: LinkClickModifiers = []) -> LinkOpenPlacement? {
        switch target {
        case let .external(url):
            host.external(url)
            return nil
        case let .source(path, line, symbol):
            host.source(path, line, symbol)
            return nil
        case let .document(docUID, anchor):
            let placement = Self.placement(modifiers: modifiers, preference: preference())
            switch placement {
            case .sameTab:
                host.sameTab(docUID, anchor)
                return .sameTab
            case .newTab:
                if Self.opensInBackground(modifiers: modifiers), let background = host.newBackgroundTab {
                    background(docUID, anchor)
                    return .newTab
                }
                if let newTab = host.newTab {
                    newTab(docUID, anchor)
                    return .newTab
                }
                host.sameTab(docUID, anchor)
                return .sameTab
            case .newWindow:
                host.newWindow(docUID, anchor)
                return .newWindow
            }
        }
    }
}

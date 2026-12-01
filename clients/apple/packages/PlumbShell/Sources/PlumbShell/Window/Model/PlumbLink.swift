import Foundation
import os

/// What a `plumb://` link points at (APP_DESIGN §4.9, URL scheme).
public enum PlumbLinkTarget: Hashable, Sendable {
    /// `plumb://repo/{repoID}`: the repository itself.
    case repository(repoID: String)
    /// `plumb://repo/{repoID}/doc/{docUID}#{anchor}`.
    case document(repoID: String, docUID: String, anchor: String?)
    /// `plumb://repo/{repoID}/system/{key}`.
    case system(repoID: String, key: String)
    /// `plumb://repo/{repoID}/decision/{key}`.
    case decision(repoID: String, key: String)
    /// `plumb://repo/{repoID}/finding/{fingerprint}`.
    case finding(repoID: String, fingerprint: String)
    /// `plumb://repo/{repoID}/folder/{path}?select={file}`: a folder page, "" being the repository's root folder
    /// (`plumb://repo/{repoID}/folder`); `select` names the file to show highlighted in it.
    case folder(repoID: String, path: String, select: String?)
    /// `plumb://proposal/{id}`: not tied to a repository in the link.
    case proposal(id: String)
}

/// A parsed `plumb://` link: the target plus the optional `?snapshot=` and `@{commit}` qualifiers. Used by Copy
/// Link, notification deep links and `--open-route`.
public struct PlumbLink: Hashable, Sendable {
    public static let scheme = "plumb"

    public var target: PlumbLinkTarget
    /// `?snapshot=` : the snapshot the link was copied from.
    public var snapshot: String?
    /// `@{commit}`: the commit the link pins the object to.
    public var commit: String?

    public init(target: PlumbLinkTarget, snapshot: String? = nil, commit: String? = nil) {
        self.target = target
        self.snapshot = snapshot
        self.commit = commit
    }

    /// The repository the link names; nil for a proposal.
    public var repoID: String? {
        switch target {
        case let .repository(repoID), let .document(repoID, _, _), let .system(repoID, _), let .decision(repoID, _),
             let .finding(repoID, _), let .folder(repoID, _, _):
            repoID
        case .proposal:
            nil
        }
    }

    /// The window route that shows the link's object: a pinned commit selects the commit scope; a proposal (no
    /// repository in the link) opens Today of All repositories.
    public var route: WindowRoute {
        guard let repoID else { return WindowRoute(repo: .all) }
        let scope: ScopeSelection = commit.map { .commit(id: $0, tag: nil) } ?? .defaultBranch
        var select: String?
        if case let .folder(_, _, file) = target { select = file }
        let destination: SidebarDestination = switch target {
        case .repository: .today
        case .document: .documents
        case .system: .systems
        case .decision: .decisions
        case .finding: .findings(nil)
        case let .folder(_, path, _): .folder(path: path)
        case .proposal: .today
        }
        return WindowRoute(repo: .repo(id: repoID), scope: scope, destination: destination, select: select)
    }

    // MARK: Formatting

    /// The link as a URL (Copy Link, notification payloads). Segments are percent-encoded, `@` and `/` included.
    public var url: URL {
        var components = URLComponents()
        components.scheme = Self.scheme
        var segments: [String]
        switch target {
        case let .repository(repoID):
            components.host = "repo"
            segments = [repoID]
        case let .document(repoID, docUID, anchor):
            components.host = "repo"
            segments = [repoID, "doc", docUID]
            if let anchor, !anchor.isEmpty {
                components.percentEncodedFragment = Self.encode(anchor)
            }
        case let .system(repoID, key):
            components.host = "repo"
            segments = [repoID, "system", key]
        case let .decision(repoID, key):
            components.host = "repo"
            segments = [repoID, "decision", key]
        case let .finding(repoID, fingerprint):
            components.host = "repo"
            segments = [repoID, "finding", fingerprint]
        case let .folder(repoID, path, _):
            components.host = "repo"
            // A folder path keeps its slashes: .../folder/src/trim (each part encoded), as the design's URL shows.
            segments = [repoID, "folder"] + path.split(separator: "/").map(String.init)
        case let .proposal(id):
            components.host = "proposal"
            segments = [id]
        }
        var path = "/" + segments.map(Self.encode).joined(separator: "/")
        if let commit, !commit.isEmpty {
            path += "@" + Self.encode(commit)
        }
        components.percentEncodedPath = path
        var query: [String] = []
        if let snapshot, !snapshot.isEmpty { query.append("snapshot=" + Self.encode(snapshot)) }
        if case let .folder(_, _, select?) = target, !select.isEmpty { query.append("select=" + Self.encode(select)) }
        if !query.isEmpty {
            components.percentEncodedQuery = query.joined(separator: "&")
        }
        // Components built from encoded parts always form a URL; the fallback keeps the type total.
        return components.url ?? URL(fileURLWithPath: "/")
    }

    // MARK: Parsing

    /// Parses a `plumb://` URL. Malformed links (wrong scheme or host, missing or empty parts, unknown kinds, extra
    /// segments) return nil and log one line.
    public init?(url: URL) {
        guard let link = Self.parse(url) else {
            Self.log.error("plumb link rejected: \(url.absoluteString, privacy: .public)")
            return nil
        }
        self = link
    }

    public init?(string: String) {
        guard let url = URL(string: string) else {
            Self.log.error("plumb link rejected: not a URL")
            return nil
        }
        self.init(url: url)
    }

    private static let log = Logger(subsystem: "app.plumb.shell", category: "link")

    private static let allowed: CharacterSet = {
        var set = CharacterSet.urlPathAllowed
        set.remove(charactersIn: "/@?#%&=+;")
        return set
    }()

    private static func encode(_ value: String) -> String {
        value.addingPercentEncoding(withAllowedCharacters: allowed) ?? value
    }

    private static func decode(_ value: some StringProtocol) -> String? {
        let decoded = String(value).removingPercentEncoding
        return decoded?.isEmpty == false ? decoded : nil
    }

    private static func parse(_ url: URL) -> PlumbLink? {
        guard let components = URLComponents(url: url, resolvingAgainstBaseURL: false),
              components.scheme?.lowercased() == scheme,
              let host = components.host?.lowercased(),
              components.user == nil, components.port == nil
        else { return nil }

        var rawSegments = components.percentEncodedPath.split(separator: "/", omittingEmptySubsequences: false)
        guard rawSegments.first == "" else { return nil }
        rawSegments.removeFirst()
        guard !rawSegments.isEmpty, let last = rawSegments.last else { return nil }

        // `@{commit}` rides on the last path segment; encoded values never contain a literal `@`.
        var commit: String?
        if let at = last.firstIndex(of: "@") {
            guard let value = decode(last[last.index(after: at)...]) else { return nil }
            commit = value
            rawSegments[rawSegments.count - 1] = last[..<at]
        }
        var segments: [String] = []
        for raw in rawSegments {
            guard let value = decode(raw) else { return nil }
            segments.append(value)
        }

        var snapshot: String?
        var select: String?
        if let query = components.percentEncodedQuery {
            for pair in query.split(separator: "&") {
                let parts = pair.split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
                guard parts.count == 2, let value = decode(parts[1]) else { return nil }
                switch parts[0] {
                case "snapshot": snapshot = value
                case "select": select = value
                default: return nil
                }
            }
        }
        let anchor = components.percentEncodedFragment.flatMap { decode($0) }
        if components.percentEncodedFragment != nil, anchor == nil {
            return nil
        }

        let target: PlumbLinkTarget
        switch (host, segments.count) {
        case ("repo", 1):
            target = .repository(repoID: segments[0])
        case ("repo", 2...) where segments[1] == "folder":
            // The path is the rest of the segments; the root folder has none.
            target = .folder(repoID: segments[0], path: segments.dropFirst(2).joined(separator: "/"), select: select)
        case ("repo", 3):
            let repoID = segments[0], value = segments[2]
            switch segments[1] {
            case "doc": target = .document(repoID: repoID, docUID: value, anchor: anchor)
            case "system": target = .system(repoID: repoID, key: value)
            case "decision": target = .decision(repoID: repoID, key: value)
            case "finding": target = .finding(repoID: repoID, fingerprint: value)
            default: return nil
            }
        case ("proposal", 1):
            target = .proposal(id: segments[0])
        default:
            return nil
        }
        // `select` only belongs to a folder link.
        if select != nil, case .folder = target {} else if select != nil {
            return nil
        }
        // An anchor only belongs to a document link.
        if anchor != nil, case .document = target {} else if anchor != nil {
            return nil
        }
        return PlumbLink(target: target, snapshot: snapshot, commit: commit)
    }
}

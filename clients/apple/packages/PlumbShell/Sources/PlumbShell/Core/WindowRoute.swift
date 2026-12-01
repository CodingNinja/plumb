import Foundation
import PlumbClient

/// Which repositories a window shows (APP_DESIGN §4.2): one repository, or "All repositories" (Today only in M7a;
/// Search arrives with M7c).
public enum RepoSelection: Codable, Hashable, Sendable {
    case all
    case repo(id: String)

    /// The repository id, or nil for "All repositories" (the shape the wire's optional `repo_id` takes).
    public var repoID: String? {
        switch self {
        case .all: nil
        case let .repo(id): id
        }
    }
}

/// Which reality of a repository a window shows (the Scope pill, APP_DESIGN §4.2). The shell's own value type, so
/// state restoration does not depend on the wire; `scope(repoID:)` builds the generated `Scope`.
public enum ScopeSelection: Codable, Hashable, Sendable {
    /// The repository's default branch at its tip.
    case defaultBranch
    /// The main checkout's working tree, with uncommitted changes.
    case workingTree
    /// A tracked branch at its tip.
    case branch(name: String)
    /// A linked worktree, with its uncommitted changes.
    case worktree(name: String)
    /// A fixed commit, or the commit a tag names (read-only past snapshot).
    case commit(id: String, tag: String?)

    /// The wire scope for one repository.
    public func scope(repoID: String) -> Scope {
        switch self {
        case .defaultBranch: Scope(repoID: repoID, kind: .default)
        case .workingTree: Scope(repoID: repoID, kind: .workingTree)
        case let .branch(name): Scope(repoID: repoID, kind: .branch, name: name)
        case let .worktree(name): Scope(repoID: repoID, kind: .worktree, name: name)
        case let .commit(id, tag): Scope(repoID: repoID, kind: .commit, name: tag, commit: id)
        }
    }

    /// The selection a wire scope names; nil for a kind this client does not know, or a scope missing the name or
    /// commit its kind needs.
    public init?(_ scope: Scope) {
        switch scope.kind {
        case .default: self = .defaultBranch
        case .workingTree: self = .workingTree
        case .branch:
            guard let name = scope.name else { return nil }
            self = .branch(name: name)
        case .worktree:
            guard let name = scope.name else { return nil }
            self = .worktree(name: name)
        case .commit:
            guard let id = scope.commit else { return nil }
            self = .commit(id: id, tag: scope.name)
        default:
            return nil
        }
    }

    /// Anything but the default branch tints the sidebar header and shows the branch glyph (APP_DESIGN §4.2).
    public var isDefault: Bool {
        self == .defaultBranch
    }
}

/// What one main window (or tab) shows: the value of `WindowGroup(for: WindowRoute.self)`, so it is also what
/// state restoration saves (APP_DESIGN §4.2). The rules (All repositories allows only Today, the scope per
/// repository, history) live in the window model (m7a-04); this is only the value.
public struct WindowRoute: Codable, Hashable, Sendable {
    public var repo: RepoSelection
    /// Meaningful for `.repo`; "All repositories" always reads the default branch.
    public var scope: ScopeSelection
    public var destination: SidebarDestination
    /// Tells two windows of the same place apart: `WindowGroup(for:)` focuses the window that already has an equal
    /// value, so New Tab and New Window give the new one its own instance (`inNewInstance()`). Only the scene value
    /// carries it: `WindowModel` drops it, so history and "same place" checks never see it.
    public var instance: UUID?
    /// A folder page opens with this file highlighted (Finder's Show in Enclosing Folder; going up from a document
    /// or a file). Part of how the page opens, not of where it is: two routes that differ only here are equal, so
    /// the window that already shows the folder is the one that is focused.
    public var select: String?
    /// A place inside the destination's page: the item that is open on a collection page (a system on Systems) and, one
    /// level deeper, a card opened from its page (design/ideas.drill-in-navigation.md section 5). Part of where the window
    /// is, so it is a step of the history: Back returns to the overview. Replaces sys-nav's `step: String?`; a window saved
    /// with the old key still opens (the string becomes the item).
    var drill: DrillPath?

    /// The public way in: a route with no drill. Routes with a drill are built inside the shell (`withDrill`).
    public init(
        repo: RepoSelection, scope: ScopeSelection = .defaultBranch, destination: SidebarDestination = .today,
        instance: UUID? = nil, select: String? = nil
    ) {
        self.repo = repo
        self.scope = scope
        self.destination = destination
        self.instance = instance
        self.select = select
    }

    /// The same route, drilled to `drill` (nil is the overview).
    func withDrill(_ drill: DrillPath?) -> WindowRoute {
        var route = self
        route.drill = drill
        return route
    }

    public static func == (lhs: WindowRoute, rhs: WindowRoute) -> Bool {
        lhs.repo == rhs.repo && lhs.scope == rhs.scope && lhs.destination == rhs.destination && lhs.instance == rhs.instance
            && lhs.drill == rhs.drill
    }

    public func hash(into hasher: inout Hasher) {
        hasher.combine(repo)
        hasher.combine(scope)
        hasher.combine(destination)
        hasher.combine(instance)
        hasher.combine(drill)
    }

    private enum CodingKeys: String, CodingKey {
        case repo, scope, destination, instance, select, drill
        /// Saved by sys-nav: the open system's key. Read, never written.
        case step
    }

    public init(from decoder: any Decoder) throws {
        let values = try decoder.container(keyedBy: CodingKeys.self)
        repo = try values.decode(RepoSelection.self, forKey: .repo)
        scope = try values.decode(ScopeSelection.self, forKey: .scope)
        destination = try values.decode(SidebarDestination.self, forKey: .destination)
        instance = try values.decodeIfPresent(UUID.self, forKey: .instance)
        select = try values.decodeIfPresent(String.self, forKey: .select)
        if let saved = try? values.decodeIfPresent(DrillPath.self, forKey: .drill) {
            drill = saved
        } else if let step = try? values.decodeIfPresent(String.self, forKey: .step) {
            drill = DrillPath(item: step)
        } else {
            drill = nil
        }
    }

    public func encode(to encoder: any Encoder) throws {
        var values = encoder.container(keyedBy: CodingKeys.self)
        try values.encode(repo, forKey: .repo)
        try values.encode(scope, forKey: .scope)
        try values.encode(destination, forKey: .destination)
        try values.encodeIfPresent(instance, forKey: .instance)
        try values.encodeIfPresent(select, forKey: .select)
        try values.encodeIfPresent(drill, forKey: .drill)
    }

    /// The same place as a window of its own (a new tab or window, never a focus of the one that has it).
    public func inNewInstance() -> WindowRoute {
        var route = self
        route.instance = UUID()
        return route
    }

    /// The wire scope of this route, or nil for "All repositories".
    public var wireScope: Scope? {
        repo.repoID.map { scope.scope(repoID: $0) }
    }
}

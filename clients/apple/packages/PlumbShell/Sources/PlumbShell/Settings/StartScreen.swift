import Foundation

/// The screen a new window opens on (Settings > General > "New windows open on"), like Finder's "New Finder windows
/// show". It is the spec's "default lens" in plain words; the lens (Build, Learn) has one shipped value, so the
/// setting that has choices today is the screen (decisions/b2-23-settings-general.md).
public enum StartScreen: String, CaseIterable, Identifiable, Sendable {
    case today, systems, decisions, ideas, documents, agentContext, timeline, agents, findings

    public static let key = "shell.newWindowsOpenOn"

    public var id: String { rawValue }

    public var destination: SidebarDestination {
        switch self {
        case .today: .today
        case .systems: .systems
        case .decisions: .decisions
        case .ideas: .ideas
        case .documents: .documents
        case .agentContext: .agentContext
        case .timeline: .timeline
        case .agents: .agents
        case .findings: .findings(nil)
        }
    }

    public static func stored(in defaults: UserDefaults = .standard) -> StartScreen {
        defaults.string(forKey: key).flatMap(StartScreen.init(rawValue:)) ?? .today
    }
}

public extension WindowRoute {
    /// The route of a window the user asks for (File > New Window, New Tab, a launch): the same repository and branch,
    /// on the screen Settings says. "All repositories" has Today only.
    func openingOnStartScreen(defaults: UserDefaults = .standard) -> WindowRoute {
        guard repo != .all else { return WindowRoute(repo: .all) }
        return WindowRoute(repo: repo, scope: scope, destination: StartScreen.stored(in: defaults).destination)
    }
}

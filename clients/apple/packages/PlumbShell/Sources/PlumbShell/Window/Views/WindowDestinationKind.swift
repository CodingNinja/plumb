import Foundation

/// Which screen a sidebar destination routes to in `ShellWindowRoot`, and what chrome that screen asks for. A pure
/// value so the routing is testable without a view.
public enum WindowDestinationKind: Equatable, Sendable {
    /// Today, through the `TodayDestination` hook.
    case today
    /// A destination whose screen a later milestone builds: the system empty state with the row's real count.
    case scaffold(ShellMilestone)
    /// A folder page (b2-40): its inspector holds the folder's facts.
    case folder
    /// A file page (b2-43): its inspector holds the file's facts.
    case file
    /// The Repository page: one page with three tabs, no inspector.
    case repository

    public init(_ destination: SidebarDestination) {
        if case .folder = destination {
            self = .folder
        } else if case .file = destination {
            self = .file
        } else if destination == .repository {
            self = .repository
        } else {
            destination == .today ? (self = .today) : (self = .scaffold(destination.screenMilestone))
        }
    }

    /// True when the screen supplies inspector content: Today shows the focused item's authority, evidence and
    /// history. The scaffold screens have none (the System page and Findings inspectors arrive with M7b), so the
    /// toolbar toggle stays hidden and the inspector stays closed for them.
    public var providesInspector: Bool {
        switch self {
        case .today, .folder, .file: true
        case .scaffold, .repository: false
        }
    }

    /// True when the screen has a list column beside its detail. Every screen so far is a single page, so the content
    /// column is collapsed and the window shows the sidebar and one detail pane.
    public var usesListColumn: Bool {
        switch self {
        case .today, .scaffold, .folder, .file, .repository: false
        }
    }

    /// The screen's single prominent toolbar action (APP_DESIGN 4.2). Today has none; no scaffold screen has one.
    public var hasProminentAction: Bool {
        switch self {
        case .today, .scaffold, .folder, .file, .repository: false
        }
    }
}

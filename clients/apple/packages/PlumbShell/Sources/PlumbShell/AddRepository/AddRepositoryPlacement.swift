import Foundation

/// Where a person asked to add a repository from.
public enum AddRepositoryOrigin: Equatable, Sendable {
    /// A window: the File menu, the sidebar's switcher or the welcome pane.
    case window
    /// No window of its own: the menu bar panel, the Dock menu, a folder dropped on the Dock icon.
    case outsideWindow
    /// Settings › Repositories: the new repository is selected in that list (as Mail's Accounts list selects a new
    /// account) and no main window opens.
    case settings
}

/// Which window shows the new repository.
public enum AddRepositoryPlacement: Equatable, Sendable {
    /// The window the person was in.
    case thisWindow
    /// A new window.
    case newWindow
    /// A window that has nothing in it yet: it is brought forward instead of opening a second one.
    case existingEmptyWindow
}

/// The Mac convention for where an added repository appears (qa-12b), as one rule: an empty window is reused (as
/// Finder and Mail reuse an untouched window), a window that already shows something is left alone, and one add
/// never makes two windows. "Empty" means Plumb knows no repository yet: the welcome pane, or All repositories with
/// nothing in it.
public enum AddRepositoryWindowRule {
    public static func placement(
        from origin: AddRepositoryOrigin, hasNoRepositories: Bool, windowIsOpen: Bool
    ) -> AddRepositoryPlacement {
        switch origin {
        case .window:
            return hasNoRepositories ? .thisWindow : .newWindow
        case .outsideWindow:
            return hasNoRepositories && windowIsOpen ? .existingEmptyWindow : .newWindow
        case .settings:
            return .thisWindow
        }
    }
}

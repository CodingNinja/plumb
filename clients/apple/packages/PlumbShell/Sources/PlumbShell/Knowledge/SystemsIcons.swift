import PlumbClient
import SwiftUI

/// The icons of the Systems screen (design/ideas.drill-in-navigation.md section 7): where the store lives, where the
/// Change Icon popover points, and the Edit menu item that opens it.
enum SystemsIcons {
    /// One store for the app: every window reads and writes the same file, so a change shows in all of them.
    @MainActor static let shared = SystemIconStore()

    /// What the keyword matcher reads of a system.
    static func input(_ row: SystemRow) -> SystemIconInput {
        SystemIconInput(key: row.key, title: row.title, folders: row.rootPaths, summary: row.summary ?? "")
    }
}

/// Which system's Change Icon popover is open, and which view it points at (a card, a row of the narrow column, or the
/// icon on the System page).
struct SystemIconRequest: Equatable {
    enum Anchor: Equatable { case card, row, page }
    let key: String
    let anchor: Anchor
}

/// The Systems screen in the key window, for Edit > Change Icon…: dimmed when no system is selected or open.
struct SystemIconTarget {
    let canChange: Bool
    let change: @MainActor () -> Void
}

extension FocusedValues {
    @Entry var systemIconTarget: SystemIconTarget?
}

/// Edit > Change Icon… for the system that is selected or open (the same words as the context menus). Add it to the
/// Edit menu beside Copy Link.
public struct ChangeIconMenuItem: View {
    @FocusedValue(\.systemIconTarget) private var target

    public init() {}

    public var body: some View {
        Button { target?.change() } label: { Text(SystemIconText.changeIconTitle) }
            .disabled(!(target?.canChange ?? false))
    }
}

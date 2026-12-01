import SwiftUI

/// How a knowledge page goes to another one (a decision to its system, an idea to its decision, a system to one of its
/// decisions): the window shows the destination and selects the row. Absent where the host has no window (previews,
/// renders), and then the rows are plain text, never dead links.
struct KnowledgeNavigation: Sendable {
    let show: @MainActor @Sendable (_ destination: SidebarDestination, _ key: String) -> Void

    @MainActor func callAsFunction(_ destination: SidebarDestination, _ key: String) {
        show(destination, key)
    }
}

private struct KnowledgeNavigationKey: EnvironmentKey {
    static let defaultValue: KnowledgeNavigation? = nil
}

extension EnvironmentValues {
    var knowledgeNavigation: KnowledgeNavigation? {
        get { self[KnowledgeNavigationKey.self] }
        set { self[KnowledgeNavigationKey.self] = newValue }
    }
}

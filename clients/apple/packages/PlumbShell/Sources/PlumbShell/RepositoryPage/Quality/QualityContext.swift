import PlumbClient
import SwiftUI

/// What the Quality tab needs from the window: the backend, the scope the person is looking at, and how to go to
/// another page. Absent where the host has no window (previews), and then the tab says it cannot measure.
struct RepositoryQualityContext: Sendable {
    let backend: any ShellBackend
    let scope: Scope
    let show: @MainActor @Sendable (SidebarDestination) -> Void
}

private struct RepositoryQualityContextKey: EnvironmentKey {
    static let defaultValue: RepositoryQualityContext? = nil
}

extension EnvironmentValues {
    var repositoryQualityContext: RepositoryQualityContext? {
        get { self[RepositoryQualityContextKey.self] }
        set { self[RepositoryQualityContextKey.self] = newValue }
    }
}

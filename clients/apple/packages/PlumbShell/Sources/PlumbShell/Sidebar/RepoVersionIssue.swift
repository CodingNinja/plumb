import PlumbClient

/// Why a repository's saved results can't be used as they are (ix-01). The daemon decides (one place); the app only
/// words it. Neither is a failure and neither says "up to date".
public enum RepoVersionIssue: Equatable, Sendable {
    /// Another version of Plumb read this project. What it saved stays readable but may be out of date; the person
    /// chooses when to rebuild it (Repository > Rebuild).
    case needsRebuild
    /// A newer version of Plumb read it. This version changes nothing and offers nothing but "update Plumb".
    case newerVersion

    public init?(_ state: RepoState) {
        switch state {
        case .needsUpgrade: self = .needsRebuild
        case .newerVersion: self = .newerVersion
        default: return nil
        }
    }
}

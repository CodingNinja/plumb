import Foundation

/// The repository ids plumbd last reported, kept on this device so a window that opens before plumbd answers (the
/// launch window, a Dock click with no window) can show the right place at once instead of a spinner (WIN-05). The
/// daemon's answer always wins: the window settles on it if it differs (`WindowModel.settle(on:)`).
public struct KnownRepositories: Sendable {
    public static let defaultsKey = "plumb.shell.knownRepositoryIDs"

    private let suiteName: String?

    /// `suiteName` nil is the standard defaults (tests pass their own suite).
    public init(suiteName: String? = nil) {
        self.suiteName = suiteName
    }

    private var defaults: UserDefaults {
        suiteName.flatMap { UserDefaults(suiteName: $0) } ?? .standard
    }

    /// The ids from the last answer, in its order; empty before the first one.
    public var ids: [String] {
        defaults.stringArray(forKey: Self.defaultsKey) ?? []
    }

    public func remember(_ ids: [String]) {
        guard ids != self.ids else { return }
        defaults.set(ids, forKey: Self.defaultsKey)
    }
}

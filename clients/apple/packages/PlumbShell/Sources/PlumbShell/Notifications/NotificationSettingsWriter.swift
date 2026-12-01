import Foundation
import PlumbClient

/// The two daemon settings the notification flow writes (decision 0002: the policy lives in the daemon).
@MainActor
public protocol NotificationSettingsWriting: AnyObject {
    /// Service-scope `notifications.enabled`: off until the day-2 offer is accepted.
    func setNotificationsEnabled(_ enabled: Bool) async throws
    /// Repo-scope `notifications.muted`: the daemon stops posting for this repository.
    func muteRepository(_ repoID: String) async throws
}

/// `NotificationSettingsWriting` over `settings.update`.
@MainActor
public final class BackendNotificationSettings: NotificationSettingsWriting {
    static let enabledKey = "notifications.enabled"
    static let mutedKey = "notifications.muted"

    private let backend: any ShellBackend
    private let meta = WriteMetaFactory()

    public init(backend: any ShellBackend) {
        self.backend = backend
    }

    public func setNotificationsEnabled(_ enabled: Bool) async throws {
        _ = try await backend.settingsUpdate(SettingsUpdateParams(
            scope: .service, changes: [Self.change(Self.enabledKey, enabled)], meta: meta.newWrite()
        ))
    }

    public func muteRepository(_ repoID: String) async throws {
        _ = try await backend.settingsUpdate(SettingsUpdateParams(
            scope: .repo, repoID: repoID, changes: [Self.change(Self.mutedKey, true)], meta: meta.newWrite(repoID: repoID)
        ))
    }

    static func change(_ key: String, _ value: Bool) -> SettingChange {
        SettingChange(key: key, value: SettingData(kind: .bool, bool: value))
    }
}

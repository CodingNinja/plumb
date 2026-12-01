import PlumbClient

/// Where a delivered notification goes. The daemon decided to post it (S49, AM1 §12); a sink only shows it. The
/// Mac's sink is `UserNotificationsSink`; tests record.
@MainActor
public protocol NotificationSink: AnyObject {
    /// Shows one notification. Throwing means the system refused it; the notification is not retried (Today still
    /// holds the item).
    func deliver(_ notification: NotificationPosted) async throws
}

/// Whether the system lets Plumb show notifications.
public enum NotificationAuthorization: Hashable, Sendable {
    /// The user was never asked.
    case notDetermined
    /// Notifications may be shown.
    case granted
    /// The user said no (or turned them off in System Settings).
    case denied
}

/// The permission side of the system's notification center.
@MainActor
public protocol NotificationAuthorizing: AnyObject {
    func authorization() async -> NotificationAuthorization
    /// Asks for `[.alert, .sound]`; true when granted.
    func requestAuthorization() async -> Bool
}

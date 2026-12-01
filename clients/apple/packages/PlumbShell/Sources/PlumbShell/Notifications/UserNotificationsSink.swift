import Foundation
import os
import PlumbClient
import UserNotifications

/// What a tap on a notification asks the app to do.
public enum NotificationResponse: Hashable, Sendable {
    /// The notification itself or [Review]: show this route.
    case openRoute(WindowRoute)
    /// [Open in Editor]: open this repository's document in the editor.
    case openInEditor(repoID: String, docUID: String)
}

/// `NotificationSink` and `NotificationAuthorizing` over `UNUserNotificationCenter`. Needs an app bundle, so
/// `swift test` never creates one; the mapping it relies on is `NotificationPresentation`.
///
/// - Categories: one per alert rule, plus an Open in Editor variant (a category's actions are fixed), registered by
///   `registerCategories()`; thread identifier = repository id; interruption level passive or active only.
/// - A response goes to `onResponse` on the main actor: the deep link goes through `NotificationRouting`.
@MainActor
public final class UserNotificationsSink: NSObject, NotificationSink, NotificationAuthorizing, @preconcurrency UNUserNotificationCenterDelegate {
    private let center: UNUserNotificationCenter
    private let canOpenInEditor: @MainActor (String) -> Bool
    private let onResponse: @MainActor (NotificationResponse) -> Void
    private let settings: (any NotificationSettingsWriting)?
    private static let log = Logger(subsystem: "app.plumb.shell", category: "notifications")

    /// - Parameters:
    ///   - canOpenInEditor: whether a repository has a `local_root` and the host can open an editor (S48).
    ///   - onResponse: where a tap goes (the host's route opener and editor opening).
    ///   - settings: where Mute This Repository writes; without it the action is not offered.
    public init(
        center: UNUserNotificationCenter = .current(),
        canOpenInEditor: @escaping @MainActor (String) -> Bool,
        onResponse: @escaping @MainActor (NotificationResponse) -> Void,
        settings: (any NotificationSettingsWriting)? = nil
    ) {
        self.settings = settings
        self.center = center
        self.canOpenInEditor = canOpenInEditor
        self.onResponse = onResponse
        super.init()
        center.delegate = self
        registerCategories()
    }

    /// Registers the categories: one per known rule, with and without Open in Editor.
    public func registerCategories() {
        let review = UNNotificationAction(
            identifier: NotificationPresentation.Action.review.rawValue,
            title: String(localized: ShellText.resource("notifications.action.review", table: ShellText.notificationsTable)),
            options: [.foreground]
        )
        let editor = UNNotificationAction(
            identifier: NotificationPresentation.Action.openInEditor.rawValue,
            title: String(localized: ShellText.resource("notifications.action.openInEditor", table: ShellText.notificationsTable)),
            options: [.foreground]
        )
        let mute = UNNotificationAction(
            identifier: NotificationPresentation.Action.muteRepository.rawValue,
            title: String(localized: ShellText.resource("notifications.action.muteRepository", table: ShellText.notificationsTable)),
            options: []
        )
        var categories: Set<UNNotificationCategory> = []
        for category in NotificationCategory.allKnown {
            for withEditor in [false, true] {
                categories.insert(UNNotificationCategory(
                    identifier: NotificationPresentation.categoryIdentifier(category, openInEditor: withEditor),
                    // The daily summary covers every repository, so there is no one repository to mute.
                    actions: (withEditor ? [review, editor] : [review]) + (settings != nil && category != .dailySummary ? [mute] : []),
                    intentIdentifiers: [],
                    options: []
                ))
            }
        }
        center.setNotificationCategories(categories)
    }

    // MARK: NotificationSink

    public func deliver(_ notification: NotificationPosted) async throws {
        let repoID = notification.target.repoID ?? notification.repoID
        let presentation = NotificationPresentation(notification, canOpenInEditor: repoID.map(canOpenInEditor) ?? false)
        let content = UNMutableNotificationContent()
        content.title = presentation.title
        content.body = presentation.body
        content.categoryIdentifier = presentation.categoryIdentifier
        content.threadIdentifier = presentation.threadIdentifier
        content.userInfo = presentation.userInfo
        switch presentation.level {
        case .passive: content.interruptionLevel = .passive
        case .active: content.interruptionLevel = .active
        }
        let request = UNNotificationRequest(identifier: notification.notificationID, content: content, trigger: nil)
        try await center.add(request)
    }

    // MARK: NotificationAuthorizing

    public func authorization() async -> NotificationAuthorization {
        let settings = await center.notificationSettings()
        switch settings.authorizationStatus {
        case .authorized, .provisional, .ephemeral: return .granted
        case .denied: return .denied
        case .notDetermined: return .notDetermined
        @unknown default: return .denied
        }
    }

    public func requestAuthorization() async -> Bool {
        do {
            return try await center.requestAuthorization(options: [.alert, .sound])
        } catch {
            Self.log.error("notification permission request failed: \(String(describing: error), privacy: .public)")
            return false
        }
    }

    // MARK: UNUserNotificationCenterDelegate

    /// A notification arriving while the app is frontmost is still shown; the system's Focus filtering applies.
    public func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification
    ) async -> UNNotificationPresentationOptions {
        [.banner, .list]
    }

    public func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse) async {
        let info = response.notification.request.content.userInfo
        guard let url = info[NotificationPresentation.linkKey] as? String else { return }
        let link = DeepLink(
            url: url,
            repoID: info[NotificationPresentation.repoKey] as? String,
            docUID: info[NotificationPresentation.docKey] as? String
        )
        if response.actionIdentifier == NotificationPresentation.Action.muteRepository.rawValue {
            guard let repoID = link.repoID else { return }
            do {
                try await settings?.muteRepository(repoID)
            } catch {
                Self.log.error("could not mute repository: \(String(describing: error), privacy: .public)")
            }
            return
        }
        if response.actionIdentifier == NotificationPresentation.Action.openInEditor.rawValue,
           let repoID = link.repoID, let docUID = link.docUID
        {
            onResponse(.openInEditor(repoID: repoID, docUID: docUID))
        } else {
            onResponse(.openRoute(NotificationRouting.route(for: link)))
        }
    }
}

extension ShellText {
    /// The table of `Resources/Notifications.xcstrings`.
    static let notificationsTable = "Notifications"
}

import Foundation

extension ShellText {
    /// The table of `Resources/NotificationsSettings.xcstrings` (Settings › Notifications, nt-04).
    static let notificationsSettingsTable = "NotificationsSettings"

    static func notificationsSettings(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: notificationsSettingsTable)
    }
}

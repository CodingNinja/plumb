import Foundation

extension ShellText {
    /// The table of `Resources/Settings.xcstrings`.
    static let settingsTable = "Settings"

    static func settings(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: settingsTable)
    }

    /// A string with a reader wording (`settings.plain.*`), chosen by the profile stored now (built when asked).
    static func settings(_ key: String.LocalizationValue, plain: String.LocalizationValue) -> LocalizedStringResource {
        resource(PageNames.currentRegister == .plain ? plain : key, table: settingsTable)
    }
}

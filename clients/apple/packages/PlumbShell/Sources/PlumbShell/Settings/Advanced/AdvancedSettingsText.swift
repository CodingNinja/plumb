import Foundation

extension ShellText {
    /// The table of `Resources/AdvancedSettings.xcstrings` (Settings › Advanced).
    static let advancedSettingsTable = "AdvancedSettings"

    static func advancedSettings(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: advancedSettingsTable)
    }
}

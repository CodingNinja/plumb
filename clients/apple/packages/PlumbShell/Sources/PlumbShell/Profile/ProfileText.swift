import Foundation

/// The table of `Resources/Profile.xcstrings`.
enum ProfileText {
    static let table = "Profile"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }
}

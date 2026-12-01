import Foundation

extension ShellText {
    /// The table of `Resources/Components.xcstrings` (CategoryBar and ListHeader, shared by the list screens).
    static let componentsTable = "Components"

    static func components(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: componentsTable)
    }
}

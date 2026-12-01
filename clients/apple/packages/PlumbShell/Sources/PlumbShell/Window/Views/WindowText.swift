import Foundation

extension ShellText {
    /// The table of `Resources/Window.xcstrings`.
    static let windowTable = "Window"

    static func window(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: windowTable)
    }
}

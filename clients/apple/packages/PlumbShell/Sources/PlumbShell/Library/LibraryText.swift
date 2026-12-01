import Foundation

extension ShellText {
    /// The table of `Resources/Library.xcstrings` (the thin Documents and Timeline screens, mp-17).
    static let libraryTable = "Library"

    static func library(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: libraryTable)
    }

    /// A string with a reader wording (`library.plain.*`), chosen by the profile stored now (built when asked).
    static func library(_ key: String.LocalizationValue, plain: String.LocalizationValue) -> LocalizedStringResource {
        resource(PageNames.currentRegister == .plain ? plain : key, table: libraryTable)
    }
}

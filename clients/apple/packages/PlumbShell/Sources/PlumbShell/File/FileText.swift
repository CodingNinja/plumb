import Foundation

/// The file page's strings: `Resources/File.xcstrings`.
enum FileText {
    static let table = "File"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func text(_ key: String.LocalizationValue) -> String {
        String(localized: string(key))
    }
}

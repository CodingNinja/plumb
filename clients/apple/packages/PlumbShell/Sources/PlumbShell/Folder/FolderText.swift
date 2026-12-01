import Foundation

/// The folder page's and the reader jump bar's strings: `Resources/Folder.xcstrings`.
enum FolderText {
    static let table = "Folder"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func text(_ key: String.LocalizationValue) -> String {
        String(localized: string(key))
    }
}

import Foundation

extension ShellText {
    /// The mark key's strings: `Resources/MarkKey.xcstrings`.
    static let markKeyTable = "MarkKey"

    static func markKey(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: markKeyTable)
    }

    static func markKeyString(_ key: String.LocalizationValue) -> String {
        String(localized: markKey(key))
    }
}

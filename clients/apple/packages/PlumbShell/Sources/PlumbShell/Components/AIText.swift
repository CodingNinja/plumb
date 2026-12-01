import Foundation

/// Strings of the AI reading surfaces (Resources/AI.xcstrings): plain words, "hypothesis" never "finding".
enum AIText {
    static let table = "AI"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func text(_ key: String.LocalizationValue) -> String {
        String(localized: string(key))
    }
}

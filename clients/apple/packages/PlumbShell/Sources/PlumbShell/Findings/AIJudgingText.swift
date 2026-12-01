import Foundation

/// Strings of the AI judging surfaces (Resources/AIJudging.xcstrings): plain words, "hypothesis" never "finding".
enum AIJudgingText {
    static let table = "AIJudging"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func text(_ key: String.LocalizationValue) -> String {
        String(localized: string(key))
    }
}

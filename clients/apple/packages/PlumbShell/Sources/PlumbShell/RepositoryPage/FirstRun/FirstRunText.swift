import Foundation

/// The first-run card's strings: `Resources/FirstRun.xcstrings`.
enum FirstRunText {
    static let table = "FirstRun"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    /// A plain string for a save panel or a Markdown file (never a SwiftUI view).
    static func plain(_ key: String.LocalizationValue) -> String {
        String(localized: string(key))
    }
}

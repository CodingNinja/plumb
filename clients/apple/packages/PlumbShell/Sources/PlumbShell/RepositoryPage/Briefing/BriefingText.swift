import Foundation

/// The Briefing tab's strings: `Resources/RepositoryBriefing.xcstrings`.
enum BriefingText {
    static let table = "RepositoryBriefing"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }
}

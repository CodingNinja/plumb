import Foundation

extension ShellText {
    /// The table of `Resources/TodayCard.xcstrings`.
    static let todayCardTable = "TodayCard"

    static func todayCard(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: todayCardTable)
    }
}

/// Strings of the Today detail card, resolved to `String` because the card mixes them with verbatim daemon text.
enum TodayCardText {
    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.todayCard(key))
    }

    /// A catalog string with `%@` placeholders filled in order.
    static func format(_ key: String.LocalizationValue, _ arguments: CVarArg...) -> String {
        String(format: string(key), arguments: arguments)
    }
}

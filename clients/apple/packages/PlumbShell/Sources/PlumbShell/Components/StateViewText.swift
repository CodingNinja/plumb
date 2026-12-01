import Foundation

extension ShellText {
    /// The table of `Resources/States.xcstrings`: the words of the one shared state view (loading, still reading,
    /// offline, failed, filtered to nothing). Pages add their own empty-state sentences in their own catalogs.
    static let statesTable = "States"

    static func states(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: statesTable)
    }
}

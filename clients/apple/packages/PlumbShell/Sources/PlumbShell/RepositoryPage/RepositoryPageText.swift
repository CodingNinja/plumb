import Foundation

/// The Repository page's strings: `Resources/RepositoryPage.xcstrings`.
enum RepositoryPageText {
    static let table = "RepositoryPage"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }
}

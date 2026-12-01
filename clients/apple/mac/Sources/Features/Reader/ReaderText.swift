import Foundation

/// The reader chrome's strings: Resources/Reader.xcstrings (table "Reader"), one key per user-facing string
/// (APP_DESIGN 8.10). A test keeps the table in step with the keys used here.
enum ReaderText {
    static let table = "Reader"

    static func string(_ key: String, bundle: Bundle = .main) -> String {
        bundle.localizedString(forKey: key, value: nil, table: table)
    }

    /// A string with arguments, through the catalog's own format (never concatenation).
    static func format(_ key: String, _ arguments: CVarArg..., bundle: Bundle = .main) -> String {
        String(format: string(key, bundle: bundle), locale: .current, arguments: arguments)
    }
}

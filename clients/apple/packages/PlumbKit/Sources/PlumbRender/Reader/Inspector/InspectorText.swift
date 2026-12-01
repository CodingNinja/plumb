import Foundation

/// The inspector's strings (table ReaderInspector). Each call carries the English text it falls back to; the catalog
/// `Resources/ReaderInspector.xcstrings` holds the same pairs (a test keeps the two in step).
enum InspectorText {
    static let table = "ReaderInspector"

    static func string(_ key: String, _ fallback: String) -> String {
        Bundle.module.localizedString(forKey: key, value: fallback, table: table)
    }

    static func format(_ key: String, _ fallback: String, _ arguments: CVarArg...) -> String {
        String(format: string(key, fallback), locale: Locale.current, arguments: arguments)
    }
}

import Foundation

/// Looks keys up in ReaderModes.xcstrings (the copy of the Source and Changes modes).
enum ModesCatalog {
    static let table = "ReaderModes"

    /// The string for a key the code owns: a missing entry shows the key (tests catch it).
    static func required(_ key: String) -> String {
        Bundle.module.localizedString(forKey: key, value: nil, table: table)
    }
}

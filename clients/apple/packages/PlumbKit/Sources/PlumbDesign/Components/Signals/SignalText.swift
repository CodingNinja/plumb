import Foundation

/// Localized words and spoken labels of the signal atoms (table `Signals`). Keys and English text are kept in step with
/// `Resources/Signals.xcstrings`; the English default also applies if the table cannot be loaded.
enum SignalText {
    static func sig(_ key: StaticString, _ english: String.LocalizationValue) -> String {
        String(localized: key, defaultValue: english, table: "Signals", bundle: .module)
    }

    /// "State. Number. Reason." with the empty parts left out: the shape of every spoken label.
    static func spoken(_ state: String, number: String? = nil, reason: String? = nil) -> String {
        [state, number, reason].compactMap { part in
            guard let part, !part.isEmpty else { return nil }
            return part
        }.joined(separator: ". ")
    }

    static func score(_ value: Int) -> String {
        String(format: sig("signal.score", "Score %lld of 100"), value)
    }

    static func more(_ count: Int) -> String {
        String(format: sig("signal.more", "+%lld"), count)
    }
}

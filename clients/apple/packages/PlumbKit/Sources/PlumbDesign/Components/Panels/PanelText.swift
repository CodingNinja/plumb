import Foundation

/// Localized words of the panels (table `Panels`). Keys and English text are kept in step with
/// `Resources/Panels.xcstrings`; the English default also applies if the table cannot be loaded.
enum PanelText {
    static func string(_ key: StaticString, _ english: String.LocalizationValue) -> String {
        String(localized: key, defaultValue: english, table: "Panels", bundle: .module)
    }

    /// Locale-independent, fixed-point amount with a true minus sign: "−22.0", "+1.5", "0.0".
    static func signed(_ value: Double) -> String {
        let rounded = (value * 10).rounded() / 10
        let digits = String(format: "%.1f", abs(rounded))
        if rounded < 0 {
            return "\u{2212}" + digits
        }
        if rounded > 0 {
            return "+" + digits
        }
        return digits
    }
}

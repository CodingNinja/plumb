import Foundation

/// Localized words of the row and card composites (table `Composites`). Keys and English text are kept in step with
/// `Resources/Composites.xcstrings`; the English default also applies if the table cannot be loaded.
enum CompositeText {
    static func string(_ key: StaticString, _ english: String.LocalizationValue) -> String {
        String(localized: key, defaultValue: english, table: "Composites", bundle: .module)
    }

    /// Joins the parts of a spoken sentence, leaving out the empty ones.
    static func sentence(_ parts: [String?]) -> String {
        parts.compactMap { part in
            guard let part, !part.isEmpty else { return nil }
            return part
        }.joined(separator: ", ")
    }
}

/// How long ago something happened, as the compact column text ("3w"), the spaced footer text ("2 h") and the spoken
/// text ("3 weeks ago", plural by the typed count). The clock is always injected: nothing here reads the current time.
enum DocumentAge: Equatable, Sendable {
    case now
    case ago(Int, Unit)

    enum Unit: CaseIterable, Sendable {
        case minute, hour, day, week, month, year
    }

    init(from date: Date, to now: Date) {
        let seconds = max(0, Int(now.timeIntervalSince(date)))
        let days = seconds / 86400
        switch seconds {
        case ..<60: self = .now
        case ..<3600: self = .ago(seconds / 60, .minute)
        case ..<86400: self = .ago(seconds / 3600, .hour)
        default:
            switch days {
            case ..<7: self = .ago(days, .day)
            case ..<30: self = .ago(days / 7, .week)
            case ..<365: self = .ago(days / 30, .month)
            default: self = .ago(days / 365, .year)
            }
        }
    }

    private static func short(_ unit: Unit) -> String {
        switch unit {
        case .minute: CompositeText.string("age.unit.minute", "m")
        case .hour: CompositeText.string("age.unit.hour", "h")
        case .day: CompositeText.string("age.unit.day", "d")
        case .week: CompositeText.string("age.unit.week", "w")
        case .month: CompositeText.string("age.unit.month", "mo")
        case .year: CompositeText.string("age.unit.year", "y")
        }
    }

    /// "3w": the age column.
    var compact: String {
        switch self {
        case .now: CompositeText.string("age.now", "now")
        case let .ago(count, unit): "\(count)\(Self.short(unit))"
        }
    }

    /// "2 h": the finding footer.
    var spaced: String {
        switch self {
        case .now: CompositeText.string("age.now", "now")
        case let .ago(count, unit): "\(count) \(Self.short(unit))"
        }
    }

    /// "yesterday", "3 days ago", "just now": the finding footer's "Found …" (design/copy/finding-cards.md says relative
    /// dates are written in words, never "1 d").
    var inWords: String {
        if case .ago(1, .day) = self { return CompositeText.string("age.yesterday", "yesterday") }
        return spoken
    }

    /// "3 weeks ago".
    var spoken: String {
        switch self {
        case .now: CompositeText.string("age.spoken.now", "just now")
        case let .ago(count, .minute): String(localized: "age.spoken.minute \(count)", table: "Composites", bundle: .module)
        case let .ago(count, .hour): String(localized: "age.spoken.hour \(count)", table: "Composites", bundle: .module)
        case let .ago(count, .day): String(localized: "age.spoken.day \(count)", table: "Composites", bundle: .module)
        case let .ago(count, .week): String(localized: "age.spoken.week \(count)", table: "Composites", bundle: .module)
        case let .ago(count, .month): String(localized: "age.spoken.month \(count)", table: "Composites", bundle: .module)
        case let .ago(count, .year): String(localized: "age.spoken.year \(count)", table: "Composites", bundle: .module)
        }
    }
}

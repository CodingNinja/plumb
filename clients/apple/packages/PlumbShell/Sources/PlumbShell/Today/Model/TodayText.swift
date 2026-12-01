import Foundation
import PlumbClient

extension ShellText {
    /// The table of `Resources/Today.xcstrings`.
    static let todayTable = "Today"

    /// The table of `Resources/TodayChecking.xcstrings` (the "still checking" state, b2-39).
    static func todayChecking(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: "TodayChecking")
    }

    /// The table of `Resources/TodayBriefing.xcstrings` (the briefing, the focused view and the ending, b2-47).
    static func briefing(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: "TodayBriefing")
    }

    static func today(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: todayTable)
    }
}

/// Renders the deterministic Today headline from its template and counts (APP_DESIGN 4.5.3, 8.10). The wire `text`
/// is only the English fallback for a template this client does not know. The menu bar (m7a-10) and the digest
/// reuse this type, so the same sentence reads the same everywhere.
public enum HeadlineFormatter {
    /// The headline sentence. `sinceAway` is the summary's catch-up: its day count wins over the counts.
    /// `checksIncomplete` names the snapshot of the `checks_incomplete` sentence; without it the wire text is used.
    public static func headline(
        _ headline: TodayHeadline,
        sinceAway: SinceAway? = nil,
        checksIncomplete: [ChecksIncomplete] = []
    ) -> LocalizedStringResource {
        let needsYou = Int(headline.counts["needs_you"] ?? 0)
        let drifting = Int(headline.counts["drifting"] ?? 0)
        switch headline.template {
        case .allQuiet:
            return ShellText.today("today.headline.all_quiet")
        case .mostlyInPlumb:
            return ShellText.today("today.headline.mostly_in_plumb \(needsYou)")
        case .drifting:
            return ShellText.today("today.headline.drifting \(drifting)")
        case .checksIncomplete:
            guard let first = checksIncomplete.first else {
                return ShellText.today("today.headline.fallback \(headline.text)")
            }
            return ShellText.today("today.headline.checks_incomplete \(first.snapshot)")
        case .sinceAway:
            let days = Int(sinceAway?.days ?? headline.counts["days"] ?? 0)
            return ShellText.today("today.headline.since_away \(days)")
        default:
            return ShellText.today("today.headline.fallback \(headline.text)")
        }
    }

    /// "9 resolved themselves overnight." when the counts carry `resolved_overnight`; a sentence of its own, shown
    /// next to the headline (never concatenated into it).
    public static func overnight(_ headline: TodayHeadline) -> LocalizedStringResource? {
        guard let count = headline.counts["resolved_overnight"], count > 0 else { return nil }
        return ShellText.today("today.headline.overnight \(Int(count))")
    }

    /// The headline as a plain string, for places that cannot show a resource (menu bar title, accessibility).
    public static func text(_ headline: TodayHeadline, sinceAway: SinceAway? = nil, locale: Locale = .current) -> String {
        var resource = Self.headline(headline, sinceAway: sinceAway)
        resource.locale = locale
        return String(localized: resource)
    }

    /// "Today · Fri 14 Nov": the date from the injected clock, formatted with `.formatted` (never a format string).
    public static func dateLine(
        now: Date,
        locale: Locale = .current,
        timeZone: TimeZone = .current
    ) -> LocalizedStringResource {
        var style = Date.FormatStyle(locale: locale, timeZone: timeZone).weekday(.abbreviated).day().month(.abbreviated)
        style.locale = locale
        var resource = ShellText.today("today.date_line \(now.formatted(style))")
        resource.locale = locale
        return resource
    }
}

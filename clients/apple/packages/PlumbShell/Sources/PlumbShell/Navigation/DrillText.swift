import Foundation

extension ShellText {
    /// The table of `Resources/Navigation.xcstrings` (the drill-in's column, states and announcements).
    static let navigationTable = "Navigation"

    static func navigation(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: navigationTable)
    }
}

/// Every string the drill shows or speaks. The collection's own words ("Systems", "systems", "system") come from the
/// page, so no sentence is built by joining pieces.
enum DrillText {
    static func columnLabel(_ c: DrillCollection, count: Int) -> LocalizedStringResource {
        ShellText.navigation("drill.column.a11y \(c.title) \(count)")
    }
    static func rowSpoken(title: String, health: String) -> LocalizedStringResource {
        ShellText.navigation("drill.row.spoken \(title) \(health)")
    }
    static func rowHelp(title: String, health: String, help: String) -> LocalizedStringResource {
        ShellText.navigation("drill.row.help \(title) \(health) \(help)")
    }
    static func rowHint(_ c: DrillCollection) -> LocalizedStringResource {
        ShellText.navigation("drill.row.hint \(c.singular)")
    }
    static func announceOpen(title: String, _ c: DrillCollection) -> LocalizedStringResource {
        ShellText.navigation("drill.announce.open \(title) \(c.title) \(c.plural)")
    }
    static func announceBack(_ c: DrillCollection) -> LocalizedStringResource {
        ShellText.navigation("drill.announce.back \(c.title)")
    }
    static func announceEmpty(_ c: DrillCollection) -> LocalizedStringResource {
        ShellText.navigation("drill.announce.empty \(c.plural)")
    }
    static func loading(_ c: DrillCollection) -> LocalizedStringResource { ShellText.navigation("drill.state.loading \(c.plural)") }
    static func reading(_ c: DrillCollection) -> LocalizedStringResource { ShellText.navigation("drill.state.reading \(c.plural)") }
    static let readingProgress = ShellText.navigation("drill.state.reading.progress")
    static func failed(_ c: DrillCollection) -> LocalizedStringResource { ShellText.navigation("drill.state.failed \(c.plural)") }
    static let retry = ShellText.navigation("drill.state.retry")
    static let retryHelp = ShellText.navigation("drill.state.retry.help")
    static let offline = ShellText.navigation("drill.state.offline")
    static let reconnect = ShellText.navigation("drill.state.reconnect")
    static let reconnectHelp = ShellText.navigation("drill.state.reconnect.help")
    static func filtered(shown: Int, total: Int) -> LocalizedStringResource {
        ShellText.navigation("drill.state.filtered \(shown) \(total)")
    }
    static let showAll = ShellText.navigation("drill.state.showAll")
    static func showAllHelp(_ c: DrillCollection) -> LocalizedStringResource { ShellText.navigation("drill.state.showAll.help \(c.plural)") }
    static func goneTitle(name: String) -> LocalizedStringResource { ShellText.navigation("drill.gone.title \(name)") }
    static func goneFallback(_ c: DrillCollection) -> LocalizedStringResource { ShellText.navigation("drill.gone.fallback \(c.singular)") }
    static let goneMessage = ShellText.navigation("drill.gone.message")
    static func goneBack(_ c: DrillCollection) -> LocalizedStringResource { ShellText.navigation("drill.gone.back \(c.title)") }
    static func goneBackHelp(_ c: DrillCollection) -> LocalizedStringResource { ShellText.navigation("drill.gone.back.help \(c.plural)") }
    static let dividerLabel = ShellText.navigation("drill.divider.a11y")
    static let dividerHint = ShellText.navigation("drill.divider.hint")
    static let dividerHelp = ShellText.navigation("drill.divider.help")
}

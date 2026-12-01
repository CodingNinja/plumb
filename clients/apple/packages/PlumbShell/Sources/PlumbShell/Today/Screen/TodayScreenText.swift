import Foundation
import PlumbDesign

extension ShellText {
    /// The table of `Resources/TodayScreen.xcstrings`.
    static let todayScreenTable = "TodayScreen"

    static func screen(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: todayScreenTable)
    }
}

/// Words of the Today screen that depend on a closed value (chips, source health, freshness bands).
enum TodayScreenText {
    static func string(_ resource: LocalizedStringResource) -> String {
        String(localized: resource)
    }

    /// The chip's word. The Findings and Conflicts chips name the pages they filter, so in the plain register they
    /// take the page's name from `PageNames` (the one table), never a copy.
    static func chipTitle(_ kind: TodayChipKind, register: WordRegister = PageNames.currentRegister) -> LocalizedStringResource {
        switch kind {
        case .sessions: ShellText.screen("screen.chip.sessions")
        case .findings: register == .plain ? PageNames.title(of: .findings(nil), register: register) : ShellText.screen("screen.chip.findings")
        case .newDocs: ShellText.screen("screen.chip.new_docs")
        case .proposals: ShellText.screen("screen.chip.proposals")
        case .conflicts: register == .plain ? PageNames.title(of: .findings(.conflicts), register: register) : ShellText.screen("screen.chip.conflicts")
        }
    }

    /// The shared health phrase of a source of truth; a competing or conflicting source adds its kind after the
    /// phrase ("Needs a look · Conflict"), never instead of it.
    static func healthWord(_ health: SourceHealthPresentation) -> LocalizedStringResource {
        let phrase = HealthWords.phrase(source: health)
        switch health {
        case .competing: return HealthWords.title(phrase, kind: ShellText.screen("screen.health.competing"))
        case .conflict: return HealthWords.title(phrase, kind: ShellText.screen("screen.health.conflict"))
        default: return phrase.title
        }
    }

    /// A glyph and a word carry the health, never colour alone.
    static func healthSymbol(_ health: SourceHealthPresentation) -> String {
        HealthWords.phrase(source: health).symbol
    }
}

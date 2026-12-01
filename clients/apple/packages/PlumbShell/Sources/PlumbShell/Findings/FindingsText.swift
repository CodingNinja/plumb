import Foundation
import PlumbClient
import PlumbDesign

extension ShellText {
    /// The table of `Resources/Findings.xcstrings` (the Findings and Safe to archive screens, b2-26).
    static let findingsTable = "Findings"

    static func findings(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: findingsTable)
    }

    /// A string with a reader wording (`findings.plain.*`), chosen by the profile stored now (built when asked).
    static func findings(_ key: String.LocalizationValue, plain: String.LocalizationValue) -> LocalizedStringResource {
        resource(PageNames.currentRegister == .plain ? plain : key, table: findingsTable)
    }
}

/// Plain words for the open strings and enums of a finding (design/copy/finding-cards.md is the voice model). Pure and
/// string-returning, so rows, menus and VoiceOver say the same thing.
enum FindingsWords {
    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.findings(key))
    }

    /// The same with a reader wording.
    static func string(_ key: String.LocalizationValue, plain: String.LocalizationValue) -> String {
        String(localized: ShellText.findings(key, plain: plain))
    }

    /// What a category heading says. A category this build does not know is shown as sent, in plain case (S53).
    static func category(_ category: FindingCategory) -> String {
        switch category {
        case .integrity: string("findings.category.integrity")
        case .staleness: string("findings.category.staleness")
        case .duplication: string("findings.category.duplication")
        case .orphan: string("findings.category.orphan")
        case .authority: string("findings.category.authority")
        case .lifecycle: string("findings.category.lifecycle")
        case .consistency: string("findings.category.consistency")
        case .coverage: string("findings.category.coverage")
        case .provenance: string("findings.category.provenance")
        case .agent: string("findings.category.agent")
        case .instructions: string("findings.category.instructions", plain: "findings.plain.category.instructions")
        default:
            switch category.rawValue {
            case "quality": string("findings.category.quality")
            case "classification": string("findings.category.classification")
            case "refusal": string("findings.category.refusal", plain: "findings.plain.category.refusal")
            default: KnowledgeText.words(category.rawValue)
            }
        }
    }

    /// Where a finding sits in the category order: what hurts readers first, unknown categories last.
    static let categoryOrder = [
        "integrity", "consistency", "instructions", "agent", "authority", "staleness", "duplication", "lifecycle", "provenance",
        "orphan", "coverage", "classification", "quality", "refusal",
    ]

    /// A state as the card words it ("Checked", "Possible"): the same words as the card and the Today list.
    static func state(_ state: FindingState) -> String {
        state == .suppressed ? string("findings.state.suppressed") : FindingCardState(state).word
    }

    /// The shared health words for a finding that is still open or that someone settled as right; nil for the states
    /// that are not a health claim (dismissed, history, an intentional exception, hidden), which keep their state word.
    static func health(_ state: FindingState) -> HealthPhrase? {
        switch state {
        case .confirmed: .needsALook
        // A guess is not "Needs a look": it keeps the state word "Possible", as its row does.
        case .suspected: nil
        case .verifiedCorrect, .resolved: .upToDate
        default: nil
        }
    }

    /// What a state word means, for tooltips.
    static func stateHelp(_ state: FindingState) -> String {
        state == .suppressed ? string("findings.state.suppressed.help") : FindingCardState(state).help
    }

    static func severity(_ severity: WireSeverity) -> String {
        (DSSeverity(rawValue: severity.rawValue) ?? .info).word
    }

    /// What the urgency word means ("How much this matters: ..."), for tooltips.
    static func severityHelp(_ severity: WireSeverity) -> String {
        (DSSeverity(rawValue: severity.rawValue) ?? .info).help
    }

    /// How a finding is known: the same grammar as the basis mark, in a menu's words.
    static func basis(_ basis: WireBasis) -> String {
        switch basis {
        case .observed: string("findings.basis.observed")
        case .inferred: string("findings.basis.inferred")
        case .hypothesis: string("findings.basis.hypothesis")
        case .judged: string("findings.basis.judged")
        case .attested: string("findings.basis.attested", plain: "findings.plain.basis.attested")
        default: string("findings.basis.unknown")
        }
    }

    /// `src/billing/invoice.md:14`, `SPEC.md`, or nothing.
    static func place(of row: FindingRow) -> String {
        KnowledgeText.place(path: row.subject?.path, line: row.line)
    }

    /// The row as VoiceOver reads it: what it is, where, how urgent and where it stands.
    static func spokenRow(_ row: FindingRow) -> String {
        var parts = [row.title]
        let place = place(of: row)
        if !place.isEmpty { parts.append(place) }
        parts.append(severity(row.severity))
        parts.append(state(row.state))
        return parts.joined(separator: ". ")
    }

    /// Open: what still needs a person. The other states are what the person already decided or Plumb noticed.
    static let openStates: Set<FindingState> = [.confirmed, .suspected]
}

/// The state filter's choices, in the order of the menu. `open` is the two states that need a look.
enum FindingsStateChoice: String, CaseIterable, Identifiable, Hashable, Sendable {
    case open, historical, intentional, dismissed, verified, resolved, suppressed

    var id: String { rawValue }

    var states: [FindingState] {
        switch self {
        case .open: [.confirmed, .suspected]
        case .historical: [.historical]
        case .intentional: [.intentionalException]
        case .dismissed: [.dismissed]
        case .verified: [.verifiedCorrect]
        case .resolved: [.resolved]
        case .suppressed: [.suppressed]
        }
    }

    var title: String {
        switch self {
        case .open: FindingsWords.string("findings.filter.state.open")
        case .historical: FindingsWords.string("findings.filter.state.historical")
        case .intentional: FindingsWords.string("findings.filter.state.intentional")
        case .dismissed: FindingsWords.string("findings.filter.state.dismissed")
        case .verified: FindingsWords.string("findings.filter.state.verified")
        case .resolved: FindingsWords.string("findings.filter.state.resolved")
        case .suppressed: FindingsWords.string("findings.filter.state.suppressed")
        }
    }

    /// The count as the filter menu shows it: "Open (3 need a look · 2 possible)"; the rest are a plain number.
    func countLabel(in counts: FindingCounts) -> String? {
        guard self == .open else { return count(in: counts).map { "\(title) (\($0.formatted()))" } }
        guard let split = FindingsLens.split(needsALook: Int(counts.confirmed), possible: Int(counts.suspected)) else { return "\(title) (0)" }
        return "\(title) (\(split))"
    }

    /// How many findings of the whole scope are in this choice, from `findings.list`'s counts; nil when not computed.
    func count(in counts: FindingCounts) -> Int64? {
        let notComputed = Set(counts.notComputed ?? [])
        switch self {
        case .open: return counts.confirmed + counts.suspected
        case .historical: return counts.historical
        case .intentional: return counts.intentionalException
        case .dismissed: return counts.dismissed
        case .verified: return counts.verifiedCorrect
        case .resolved: return notComputed.contains("resolved") ? nil : counts.resolved
        case .suppressed: return counts.suppressed
        }
    }
}

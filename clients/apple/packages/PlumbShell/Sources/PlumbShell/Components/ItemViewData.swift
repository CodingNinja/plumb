import Foundation
import PlumbClient
import PlumbDesign

/// The three plain choices of the one item view (Today's focused view, b2-47; Findings' detail pane, pp-04). Each is
/// carried out by the first action the item (or every item of a stack) offers from its list, so the person never sees
/// the daemon's action names.
enum ItemChoice: Int, CaseIterable, Sendable {
    case updateDoc = 1
    case stillTrue
    case notImportant

    /// ⌘1 to ⌘3.
    var shortcutDigit: Character { Character(String(rawValue)) }

    /// In preference order; the first one available on every target wins. Actions that open a prompt (intentional)
    /// are left out: a choice here is one key press.
    var preferred: [TodayAction] {
        switch self {
        case .updateDoc: [.confirm, .fixPrompt]
        case .stillTrue: [.verifiedCorrect, .keep, .done, .markSessionReviewed]
        case .notImportant: [.dismiss, .historical, .snooze]
        }
    }

    /// The action this choice carries out, from the actions an item allows; nil when none of its actions is there.
    func action(in available: [TodayAction]) -> TodayAction? {
        preferred.first(where: available.contains)
    }

    var title: LocalizedStringResource {
        switch self {
        case .updateDoc: ShellText.briefing("briefing.decision.update_doc")
        case .stillTrue: ShellText.briefing("briefing.decision.still_true")
        case .notImportant: ShellText.briefing("briefing.decision.not_important")
        }
    }

    /// The choices an item offers, from the actions it allows: ↩ is the first one that is there.
    static func decisions(available: [TodayAction]) -> [ItemDecisionData] {
        var decisions: [ItemDecisionData] = []
        for choice in allCases {
            guard let action = choice.action(in: available) else { continue }
            decisions.append(ItemDecisionData(decision: choice, title: choice.title, help: TriageActionText.help(action), isMain: decisions.isEmpty))
        }
        return decisions
    }
}

/// One of the three choices as the view draws it.
struct ItemDecisionData: Identifiable, Equatable {
    var decision: ItemChoice
    var title: LocalizedStringResource
    /// The tooltip: what it does to the item and to AI agents.
    var help: LocalizedStringResource?
    /// ↩ runs the main choice.
    var isMain: Bool

    var id: Int { decision.rawValue }
}

/// "Copy for an AI Agent": the one action that hands the item to a coding agent as written instructions.
enum ItemAgentCopy {
    /// The one copy command's name in the profile's words (`CommandText.copyForAI`).
    static func title(register: WordRegister) -> String { CommandText.copyForAI(register: register) }
    static func help(register: WordRegister) -> LocalizedStringResource {
        ShellText.briefing(register == .plain ? "item.plain.copyForAgent.help" : "item.copyForAgent.help")
    }
}

/// How Plumb knows what it says about the item: one line per fact, shown under "Why?".
struct ItemWhyData: Equatable {
    struct Line: Equatable {
        var label: LocalizedStringResource
        var value: String
    }

    var lines: [Line]
    var isExpanded: Bool
    /// The name of the check that raised the item; with it the "Why?" area offers "Show the check behind this".
    var checkRuleID: String?
}

/// What Plumb suggests doing, and how it knows.
struct ItemSuggestionData: Equatable {
    var basis: DSBasis
    var text: String
}

/// The one item view's content as plain values: the claim, what it rests on, and the three choices. Today fills it from a
/// briefing entry, Findings from one finding; the reader and place pages can fill it the same way (pp-10).
struct ItemViewData: Equatable {
    var id: String
    /// The claim; empty when a stack's line stands in for it.
    var title: String
    var severity: DSSeverity?
    /// "The same claim may be out of date in 12 documents"; nil for one item.
    var stackLine: LocalizedStringResource?
    /// A fuller sentence about the claim; nil when the title says it all.
    var summary: String?
    /// Where: the document, or the repository.
    var place: String
    var authority: DSAuthority?
    /// Where the same claim shows up, for a stack (a few paths, then "and N more").
    var places: [String] = []
    var morePlaces: LocalizedStringResource?
    /// The shared health words ("Needs a look"); nil when the item has no health claim (then `stateWord` may speak).
    var health: HealthPhrase?
    /// Where the item stands when that is not a health claim ("Dismissed").
    var stateWord: String?
    /// Developer register only: the finding kind and its state.
    var developerLine: String?
    var evidence: [EvidenceLineData] = []
    var peeks: [PeekData] = []
    var suggestion: ItemSuggestionData?
    var hypothesis: HypothesisData?
    var why: ItemWhyData?
    var decisions: [ItemDecisionData] = []
    /// Items with no plain decision offer their own actions.
    var otherActions: [TodayActionData] = []
    /// More ways to answer an item that has its three choices (Findings: "Mark intentional…"), in a "More" menu.
    var moreActions: [TodayActionData] = []
    /// True when the item can be handed to an agent as written instructions.
    var canCopyForAgent = false
    /// True when the item's document can be opened in the reader.
    var canShowDocument = false
    /// "Your choice applies to all 12."
    var appliesLine: LocalizedStringResource?
}

/// What the item view's controls do. Plain closures with no-op defaults.
struct ItemViewActions {
    var decide: (ItemChoice) -> Void = { _ in }
    /// An action of `otherActions` or `moreActions`.
    var perform: (TodayActionKind) -> Void = { _ in }
    var copyForAgent: () -> Void = {}
    var showDocument: () -> Void = {}
    var toggleWhy: () -> Void = {}
    /// Opens Settings on the check that raised the item (`ItemWhyData.checkRuleID`).
    var showCheck: () -> Void = {}
}

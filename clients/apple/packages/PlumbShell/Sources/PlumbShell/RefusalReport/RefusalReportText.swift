import Foundation
import PlumbClient

extension ShellText {
    /// The table of `Resources/RefusalReport.xcstrings` ("Why did it say no?", b2-30).
    static let refusalTable = "RefusalReport"

    /// A string with a reader wording (`refusal.plain.*`: "AI assistant" for "AI agent"), chosen by the profile stored now.
    static func refusal(_ key: String.LocalizationValue, plain: String.LocalizationValue) -> LocalizedStringResource {
        refusal(PageNames.currentRegister == .plain ? plain : key)
    }

    static func refusal(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: refusalTable)
    }
}

/// Plain words for the open strings of a refusal report. A value this build does not know is shown as no label at all,
/// never as the raw string (S53).
enum RefusalWords {
    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.refusal(key))
    }

    static func basis(_ raw: String) -> LocalizedStringResource {
        switch raw {
        case "directive": ShellText.refusal("refusal.basis.directive")
        case "premise": ShellText.refusal("refusal.basis.premise")
        case "policy": ShellText.refusal("refusal.basis.policy")
        case "harness": ShellText.refusal("refusal.basis.harness")
        case "session": ShellText.refusal("refusal.basis.session")
        default: ShellText.refusal("refusal.basis.unsourced")
        }
    }

    static func match(_ raw: String) -> LocalizedStringResource {
        switch raw {
        case "quote": ShellText.refusal("refusal.match.quote")
        case "close_wording": ShellText.refusal("refusal.match.close_wording")
        case "same_subject": ShellText.refusal("refusal.match.same_subject")
        default: ShellText.refusal("refusal.match.states_premise")
        }
    }

    static func currency(_ raw: String) -> LocalizedStringResource {
        switch raw {
        case "current": ShellText.refusal("refusal.currency.current")
        case "superseded": ShellText.refusal("refusal.currency.superseded")
        case "contradicted": ShellText.refusal("refusal.currency.contradicted")
        case "hedged": ShellText.refusal("refusal.currency.hedged")
        default: ShellText.refusal("refusal.currency.unknown")
        }
    }

    static func origin(_ raw: String?) -> LocalizedStringResource? {
        switch raw {
        case "agent": ShellText.refusal("refusal.origin.agent", plain: "refusal.plain.origin.agent")
        case "human": ShellText.refusal("refusal.origin.human")
        default: nil
        }
    }

    /// `path` or `path:line`.
    static func place(_ source: RefusalSource) -> String {
        KnowledgeText.place(path: source.path, line: source.line)
    }

    /// What reads as a problem with the source: it may no longer be true.
    static func isDoubtful(_ currency: String) -> Bool {
        ["superseded", "contradicted", "hedged"].contains(currency)
    }
}

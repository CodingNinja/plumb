import Foundation
import PlumbClient

/// The progressive-disclosure layer of a card (APP_DESIGN 4.5.3): 1 always, 2 with ?, 3 with ␣.
public enum TriageLayer: Int, Hashable, Sendable {
    case card = 1
    case why = 2
    case peek = 3
}

/// One write the controller sent, with the exact params (keys included).
public enum TriageOp: Hashable, Sendable {
    case setState(FindingsSetStateParams)
    case ack(TodayAckParams)
    case annotate(DocumentsAnnotateParams)

    /// The write's `_meta`.
    public var meta: WriteMeta {
        switch self {
        case let .setState(params): params.meta
        case let .ack(params): params.meta
        case let .annotate(params): params.meta
        }
    }
}

/// A judgment the daemon applied, with the op that produced it and the Today items it came from: what the undo
/// toast and ⌘Z (m7a-14) need.
public struct TriageRecord: Hashable, Sendable {
    public var op: TriageOp
    public var result: JudgmentResult
    public var itemIDs: [String]

    public init(op: TriageOp, result: JudgmentResult, itemIDs: [String]) {
        self.op = op
        self.result = result
        self.itemIDs = itemIDs
    }
}

/// A one-line message under the cards.
public enum TriageNotice: Hashable, Sendable {
    /// The evidence changed since the card was shown (a `conflict` answer): nothing changed; review again.
    case evidenceChanged(itemIDs: [String])
    /// P copied the fix prompt.
    case fixPromptCopied
    /// A write or read failed; nothing changed.
    case failed(ShellError)
    /// A decision could not be saved: its items are back where they were and Try Again sends the same answer again.
    case couldNotSave
    /// E's reason is longer than `ReasonPrompt.maxLength`; the field stays open.
    case reasonTooLong

    public var text: LocalizedStringResource {
        switch self {
        case .evidenceChanged: ShellText.triage("triage.notice.evidence_changed")
        case .fixPromptCopied: ShellText.triage("triage.notice.fix_prompt_copied", plain: "triage.plain.notice.fix_prompt_copied")
        case let .failed(error): error.copy
        case .couldNotSave: ShellText.screen("screen.judgment.could_not_save")
        case .reasonTooLong: ShellText.triage("triage.notice.reason_too_long \(ReasonPrompt.maxLength)")
        }
    }
}

/// A decision that could not be saved, kept so Try Again can send exactly the same answer.
struct FailedJudgment: Hashable {
    var action: TodayAction
    var itemIDs: [String]
    var extent: JudgmentExtent
    var reason: String?
}

/// The optional reason field of E (↩ saves, Escape cancels). While it is open the field has focus and the single
/// keys are inert.
public struct ReasonPrompt: Hashable, Sendable {
    public var itemIDs: [String]
    public var extent: JudgmentExtent
    /// Bound to the field by the view.
    public var reason: String = ""

    /// `findings.setState` rejects a longer reason (openrpc.json maxLength).
    public static let maxLength = 500

    /// The trimmed reason is within the daemon's limit.
    public var isWithinLimit: Bool {
        reason.trimmingCharacters(in: .whitespacesAndNewlines).unicodeScalars.count <= Self.maxLength
    }

    /// "Reason (optional)": the reason is optional at the Mac (APP_DESIGN 4.11.1).
    public static var placeholder: LocalizedStringResource {
        ShellText.triage("triage.reason.placeholder")
    }
}

/// "Mark the doc Historical" after H at the Mac (APP_DESIGN 4.11.1): a separate `doc_overrides` action.
public struct DocHistoricalOffer: Hashable, Sendable {
    public var repoID: String
    public var doc: DocRef

    public var text: LocalizedStringResource {
        ShellText.triage("triage.offer.mark_doc_historical \(doc.path)")
    }
}

/// A document the item names, offered as the successor for "Mark superseded by…".
public struct SupersedeCandidate: Identifiable, Hashable, Sendable {
    public var docUID: String
    /// Repository-relative path or chip label.
    public var label: String

    public var id: String { docUID }
}

/// The successor picker of "Mark superseded by…": only the documents the item names (a full picker needs Open
/// Quickly, M7c).
public struct SupersedePicker: Hashable, Sendable {
    public var itemID: String
    public var candidates: [SupersedeCandidate]
}

extension ShellText {
    /// The table of `Resources/Triage.xcstrings`.
    static let triageTable = "Triage"

    static func triage(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: triageTable)
    }

    /// Text already looked up (the one copy command's name, `CommandText`), as a resource that shows it as it is.
    static func verbatim(_ text: String) -> LocalizedStringResource {
        LocalizedStringResource("\(text)")
    }

    /// A triage string with a reader wording (`triage.plain.*`), chosen by the profile stored now: these are built when
    /// asked, so a view re-asks when the profile changes (the Today card memo keys on the register).
    static func triage(_ key: String.LocalizationValue, plain: String.LocalizationValue) -> LocalizedStringResource {
        resource(PageNames.currentRegister == .plain ? plain : key, table: triageTable)
    }
}

/// Names of the triage actions, for buttons, the Judge menu, accessibility actions and Voice Control.
public enum TriageActionText {
    /// The action's name ("Confirm problem", "Mark verified", …); nil for an action this client does not know.
    public static func title(_ action: TodayAction) -> LocalizedStringResource? {
        switch action {
        case .confirm: ShellText.triage("triage.action.confirm")
        case .verifiedCorrect: ShellText.triage("triage.action.verified_correct")
        case .historical: ShellText.triage("triage.action.historical")
        case .intentional: ShellText.triage("triage.action.intentional")
        case .dismiss: ShellText.triage("triage.action.dismiss")
        case .suspected: ShellText.triage("triage.action.suspected")
        case .fixPrompt: ShellText.verbatim(CommandText.copyForAI(register: PageNames.currentRegister))
        case .keep: ShellText.triage("triage.action.keep")
        case .markWorkingNotes: ShellText.triage("triage.action.mark_working_notes")
        case .markSupersededBy: ShellText.triage("triage.action.mark_superseded_by")
        case .archiveCandidate: ShellText.triage("triage.action.archive_candidate")
        case .markSessionReviewed: ShellText.triage("triage.action.mark_session_reviewed")
        case .markDocHistorical: ShellText.triage("triage.action.mark_doc_historical")
        case .findingOnly: ShellText.triage("triage.action.finding_only", plain: "triage.plain.action.finding_only")
        case .done: ShellText.triage("triage.action.done")
        case .snooze: ShellText.triage("triage.action.snooze")
        default: nil
        }
    }

    /// The name with an extent: "Mark intentional in this document", "Mark intentional in similar documents".
    public static func title(_ action: TodayAction, extent: JudgmentExtent) -> LocalizedStringResource? {
        guard action == .intentional else { return title(action) }
        switch extent {
        case .document: return ShellText.triage("triage.action.intentional_document")
        case .docsLikeThis: return ShellText.triage("triage.action.intentional_docs_like_this")
        default: return title(action)
        }
    }

    /// The tooltip of an action: what it does to the card and to AI agents (design/copy/finding-cards.md); nil for
    /// an action that has none.
    public static func help(_ action: TodayAction) -> LocalizedStringResource? {
        switch action {
        case .confirm: ShellText.triage("triage.help.confirm", plain: "triage.plain.help.confirm")
        case .verifiedCorrect: ShellText.triage("triage.help.verified_correct")
        case .historical: ShellText.triage("triage.help.historical", plain: "triage.plain.help.historical")
        case .intentional: ShellText.triage("triage.help.intentional", plain: "triage.plain.help.intentional")
        case .dismiss: ShellText.triage("triage.help.dismiss", plain: "triage.plain.help.dismiss")
        case .suspected: ShellText.triage("triage.help.suspected")
        case .fixPrompt: ShellText.triage("triage.help.fix_prompt", plain: "triage.plain.help.fix_prompt")
        case .markWorkingNotes: ShellText.triage("triage.help.mark_working_notes", plain: "triage.plain.help.mark_working_notes")
        case .markSupersededBy: ShellText.triage("triage.help.mark_superseded_by", plain: "triage.plain.help.mark_superseded_by")
        case .archiveCandidate: ShellText.triage("triage.help.archive_candidate")
        case .markDocHistorical: ShellText.triage("triage.help.mark_doc_historical", plain: "triage.plain.help.mark_doc_historical")
        default: nil
        }
    }

    /// The tooltip with an extent ("Mark intentional in this document").
    public static func help(_ action: TodayAction, extent: JudgmentExtent) -> LocalizedStringResource? {
        guard action == .intentional else { return help(action) }
        switch extent {
        case .document: return ShellText.triage("triage.help.intentional_document", plain: "triage.plain.help.intentional_document")
        case .docsLikeThis: return ShellText.triage("triage.help.intentional_docs_like_this", plain: "triage.plain.help.intentional_docs_like_this")
        default: return help(action)
        }
    }

    /// `accessibilityInputLabels` for Voice Control (APP_DESIGN 5.11): the spoken name first.
    public static func inputLabels(_ action: TodayAction) -> [LocalizedStringResource] {
        title(action).map { [$0] } ?? []
    }
}

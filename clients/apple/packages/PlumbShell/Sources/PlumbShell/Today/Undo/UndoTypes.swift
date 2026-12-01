import Foundation
import PlumbClient

extension ShellText {
    static let undoTable = "Undo"

    static func undo(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: undoTable)
    }
}

/// What a judgment did, in the words of the Edit menu's "Undo <verb>" and of the batch toast.
public enum UndoVerb: String, CaseIterable, Hashable, Sendable {
    case confirm, verifiedCorrect, historical, intentional, dismiss, suspected
    case done, sessionReviewed, snooze
    case keep, workingNotes, docHistorical, supersededBy, archiveCandidate
    /// A write whose kind this build does not know (a newer daemon's value).
    case other

    /// The verb of the op that produced a judgment.
    public init(op: TriageOp) {
        switch op {
        case let .setState(params):
            switch params.state {
            case .confirmed: self = .confirm
            case .verifiedCorrect: self = .verifiedCorrect
            case .historical: self = .historical
            case .intentionalException: self = .intentional
            case .dismissed: self = .dismiss
            case .suspected: self = .suspected
            default: self = .other
            }
        case let .ack(params):
            switch params.mode {
            case .done: self = .done
            case .sessionReviewed: self = .sessionReviewed
            case .snooze: self = .snooze
            default: self = .other
            }
        case let .annotate(params):
            switch params.action {
            case .keepClassification: self = .keep
            case .markAuthority: self = params.authority == .historical ? .docHistorical : .workingNotes
            case .markSupersededBy: self = .supersededBy
            case .archiveCandidate: self = .archiveCandidate
            default: self = .other
            }
        }
    }

    /// "Confirm": the name after "Undo " in the Edit menu.
    public var name: LocalizedStringResource {
        switch self {
        case .confirm: ShellText.undo("undo.name.confirm")
        case .verifiedCorrect: ShellText.undo("undo.name.verified_correct")
        case .historical: ShellText.undo("undo.name.historical")
        case .intentional: ShellText.undo("undo.name.intentional")
        case .dismiss: ShellText.undo("undo.name.dismiss")
        case .suspected: ShellText.undo("undo.name.suspected")
        case .done: ShellText.undo("undo.name.done")
        case .sessionReviewed: ShellText.undo("undo.name.session_reviewed")
        case .snooze: ShellText.undo("undo.name.snooze")
        case .keep: ShellText.undo("undo.name.keep")
        case .workingNotes: ShellText.undo("undo.name.working_notes")
        case .docHistorical: ShellText.undo("undo.name.doc_historical")
        case .supersededBy: ShellText.undo("undo.name.superseded_by")
        case .archiveCandidate: ShellText.undo("undo.name.archive_candidate")
        case .other: ShellText.undo("undo.name.other")
        }
    }

    /// "Dismiss 12 items": the name of a batch, with a typed plural.
    public func batchName(count: Int) -> LocalizedStringResource {
        switch self {
        case .confirm: ShellText.undo("undo.batch.confirm \(count)")
        case .verifiedCorrect: ShellText.undo("undo.batch.verified_correct \(count)")
        case .historical: ShellText.undo("undo.batch.historical \(count)")
        case .intentional: ShellText.undo("undo.batch.intentional \(count)")
        case .dismiss: ShellText.undo("undo.batch.dismiss \(count)")
        case .suspected: ShellText.undo("undo.batch.suspected \(count)")
        case .done: ShellText.undo("undo.batch.done \(count)")
        case .sessionReviewed: ShellText.undo("undo.batch.session_reviewed \(count)")
        case .snooze: ShellText.undo("undo.batch.snooze \(count)")
        case .keep: ShellText.undo("undo.batch.keep \(count)")
        case .workingNotes: ShellText.undo("undo.batch.working_notes \(count)")
        case .docHistorical: ShellText.undo("undo.batch.doc_historical \(count)")
        case .supersededBy: ShellText.undo("undo.batch.superseded_by \(count)")
        case .archiveCandidate: ShellText.undo("undo.batch.archive_candidate \(count)")
        case .other: ShellText.undo("undo.batch.other \(count)")
        }
    }

    /// The Edit menu name of a group of `count` items: the plain name for one item, the plural name for a batch.
    public func actionName(count: Int) -> LocalizedStringResource {
        count > 1 ? batchName(count: count) : name
    }
}

extension TriageOp {
    /// The same write with a new `_meta` (a redo is a new intent: a fresh idempotency key).
    func replacingMeta(_ meta: WriteMeta) -> TriageOp {
        switch self {
        case var .setState(params):
            params.meta = meta
            return .setState(params)
        case var .ack(params):
            params.meta = meta
            return .ack(params)
        case var .annotate(params):
            params.meta = meta
            return .annotate(params)
        }
    }
}

/// The 3-second toast after a batch judgment ("Dismiss 12 items" with an Undo button). Static: no countdown.
public struct UndoToast: Hashable, Sendable {
    /// How long it stays (by the injected clock).
    public static let lifetime: Duration = .seconds(3)

    public var verb: UndoVerb
    public var itemCount: Int

    /// "Dismiss 12 items".
    public var title: LocalizedStringResource { verb.batchName(count: itemCount) }

    /// The button's label.
    public static var undoLabel: LocalizedStringResource { ShellText.undo("undo.toast.undo") }
}

/// A one-line message about undo.
public enum UndoNotice: Hashable, Sendable {
    /// The judgment's `undo_until` passed (or the daemon refused): it can no longer be undone.
    case expired(UndoVerb)
    /// The undo or redo write failed; nothing changed.
    case failed(ShellError)

    public var text: LocalizedStringResource {
        switch self {
        case .expired: ShellText.undo("undo.notice.expired")
        case let .failed(error): error.copy
        }
    }
}

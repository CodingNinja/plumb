import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI

// Generated plumb.v1 values -> the closed presentation values the Today components take
// (decisions/m7a2-01-presentation.md). Basis, Severity, AuthorityLabel (+ contested), IntentFamily, Lifecycle,
// FreshnessBand and ValidityState reuse PlumbRender's public mapping (Core/Presentation+Generated.swift: `DSBasis(_:)`,
// `DSSeverity(_:)`, `DSAuthority(_: AuthorityInfo)`, ...), so there is one mapping point per wire enum. This file adds
// only the values PlumbRender does not map. Every switch names each catalogue value; a value a newer daemon adds maps
// to the honest neutral case named on each initialiser. Tests iterate `allKnown` so a catalogue change fails until the
// mapping handles it.

public extension FindingCardState {
    /// Unknown -> suspected: "might be a problem", drawn in the hypothesis grammar, never as an established finding.
    /// `suppressed` (held by a suppression rule) draws like dismissed: one muted line behind "Show n dismissed".
    init(_ state: FindingState) {
        switch state {
        case .confirmed: self = .confirmed
        case .suspected: self = .suspected
        case .historical: self = .historical
        case .intentionalException: self = .intentional
        case .dismissed, .suppressed: self = .dismissed
        case .verifiedCorrect: self = .verified
        case .resolved: self = .resolved
        default: self = .suspected
        }
    }
}

public extension DS.Symbol.Intent {
    /// One symbol per document intent. `generated_reference` and `lfs_pointer` have no symbol of their own and, like
    /// an unknown intent, use the plain document symbol.
    init(_ intent: Intent) {
        switch intent {
        case .readme: self = .readme
        case .architecture: self = .architecture
        case .designProposal: self = .designProposal
        case .decision: self = .decision
        case .specification: self = .specification
        case .apiReference: self = .apiReference
        case .guideSetup: self = .guideSetup
        case .plan: self = .plan
        case .todo: self = .todo
        case .investigation: self = .investigation
        case .sessionNotes: self = .sessionNotes
        case .agentInstructions: self = .agentInstructions
        case .changelog: self = .changelog
        case .meetingNotes: self = .meetingNotes
        case .testDocs: self = .testDocs
        case .research: self = .research
        case .policy: self = .policy
        case .generatedReference, .lfsPointer, .other: self = .other
        default: self = .other
        }
    }
}

/// A repository's state dot (APP_DESIGN 4.10 words). Colour is a second channel: the state word sits beside it.
public enum ShellRepoHealth: String, CaseIterable, Sendable, Hashable {
    case calm
    case needsYou
    case drifting
    case paused
    case lostAccess
    /// A value this build does not know: a neutral dot, never "All quiet".
    case unknown

    public init(_ health: RepoHealth) {
        switch health {
        case .calm: self = .calm
        case .needsYou: self = .needsYou
        case .drifting: self = .drifting
        case .paused: self = .paused
        case .lostAccess: self = .lostAccess
        default: self = .unknown
        }
    }

    public var tint: Color {
        switch self {
        case .calm: Color.ds.signalOk
        case .needsYou: Color.ds.signalAct
        case .drifting: Color.ds.signalWatch
        case .lostAccess: Color.ds.signalUrgent
        case .paused, .unknown: Color.ds.labelTertiary
        }
    }
}

/// The kind of a Today item (APP_DESIGN 4.5.3).
public enum TodayItemKindPresentation: String, CaseIterable, Sendable, Hashable {
    case sessionReceipt
    case newDocument
    case significantChange
    case finding
    case conflict
    case proposal
    case flaggedFromPhone
    case confirmFromPhone
    case dejaVu
    case instructionConflict
    case refutationRederived
    /// A kind this build does not know: drawn as a plain item with its title and the actions the daemon offers.
    case other

    public init(_ kind: TodayItemKind) {
        switch kind {
        case .sessionReceipt: self = .sessionReceipt
        case .newDocument: self = .newDocument
        case .significantChange: self = .significantChange
        case .finding: self = .finding
        case .conflict: self = .conflict
        case .proposal: self = .proposal
        case .flaggedFromPhone: self = .flaggedFromPhone
        case .confirmFromPhone: self = .confirmFromPhone
        case .dejaVu: self = .dejaVu
        case .instructionConflict: self = .instructionConflict
        case .refutationRederived: self = .refutationRederived
        default: self = .other
        }
    }

    /// Items that came from the phone wait for a key press at the Mac (never-break #10).
    public var isFromPhone: Bool {
        self == .flaggedFromPhone || self == .confirmFromPhone
    }
}

/// A triage action a card offers. Components take this closed value; the screen hands `wire` back to
/// `TriageController.perform(_:extent:)`.
public enum TodayActionKind: String, CaseIterable, Sendable, Hashable {
    case confirm
    case verifiedCorrect
    case historical
    case intentional
    case dismiss
    case suspected
    case fixPrompt
    case keep
    case markWorkingNotes
    case markSupersededBy
    case archiveCandidate
    case markSessionReviewed
    case markDocHistorical
    case findingOnly
    case done
    case snooze

    /// Nil for an action this build does not know: it is not offered (the client cannot carry it out).
    public init?(_ action: TodayAction) {
        switch action {
        case .confirm: self = .confirm
        case .verifiedCorrect: self = .verifiedCorrect
        case .historical: self = .historical
        case .intentional: self = .intentional
        case .dismiss: self = .dismiss
        case .suspected: self = .suspected
        case .fixPrompt: self = .fixPrompt
        case .keep: self = .keep
        case .markWorkingNotes: self = .markWorkingNotes
        case .markSupersededBy: self = .markSupersededBy
        case .archiveCandidate: self = .archiveCandidate
        case .markSessionReviewed: self = .markSessionReviewed
        case .markDocHistorical: self = .markDocHistorical
        case .findingOnly: self = .findingOnly
        case .done: self = .done
        case .snooze: self = .snooze
        default: return nil
        }
    }

    /// The wire value, for `TriageController.perform(_:extent:)`.
    public var wire: TodayAction {
        switch self {
        case .confirm: .confirm
        case .verifiedCorrect: .verifiedCorrect
        case .historical: .historical
        case .intentional: .intentional
        case .dismiss: .dismiss
        case .suspected: .suspected
        case .fixPrompt: .fixPrompt
        case .keep: .keep
        case .markWorkingNotes: .markWorkingNotes
        case .markSupersededBy: .markSupersededBy
        case .archiveCandidate: .archiveCandidate
        case .markSessionReviewed: .markSessionReviewed
        case .markDocHistorical: .markDocHistorical
        case .findingOnly: .findingOnly
        case .done: .done
        case .snooze: .snooze
        }
    }

    /// The single key that triggers it on a focused card (TriageKeyPress's map), drawn as a keycap; nil when the
    /// action has no key of its own.
    public var keycap: Character? {
        switch self {
        case .confirm: "C"
        case .verifiedCorrect: "V"
        case .historical: "H"
        case .intentional: "E"
        case .dismiss: "X"
        case .suspected: "S"
        case .fixPrompt: "P"
        case .keep, .markWorkingNotes, .markSupersededBy, .archiveCandidate, .markSessionReviewed, .markDocHistorical,
             .findingOnly, .done, .snooze: nil
        }
    }
}

/// A session receipt entry's change.
public enum ReceiptChangeKind: String, CaseIterable, Sendable, Hashable {
    case new
    case changed
    case deleted
    /// A value this build does not know: shown as a change, never as an addition or a deletion.
    case other

    public init(_ change: ReceiptChange) {
        switch change {
        case .new: self = .new
        case .changed: self = .changed
        case .deleted: self = .deleted
        default: self = .other
        }
    }
}

/// The result of a session's gate (tests or checks the agent ran).
public enum SessionGateOutcome: String, CaseIterable, Sendable, Hashable {
    case pass
    case warn
    case fail
    /// A value this build does not know: no pass or fail mark, only the daemon's summary text.
    case unknown

    public init(_ result: GateResult) {
        switch result {
        case .pass: self = .pass
        case .warn: self = .warn
        case .fail: self = .fail
        default: self = .unknown
        }
    }
}

/// The health of a source of truth in the overview modules.
public enum SourceHealthPresentation: String, CaseIterable, Sendable, Hashable {
    case ok
    case drifting
    case competing
    case conflict
    /// A value this build does not know: neither healthy nor broken.
    case unknown

    public init(_ health: SourceHealth) {
        switch health {
        case .ok: self = .ok
        case .drifting: self = .drifting
        case .competing: self = .competing
        case .conflict: self = .conflict
        default: self = .unknown
        }
    }
}

/// A Today filter chip.
public enum TodayChipKind: String, CaseIterable, Sendable, Hashable {
    case sessions
    case findings
    case newDocs
    case proposals
    case conflicts

    /// Nil for a chip this build does not know: it is not drawn (the client cannot count or filter by it).
    public init?(_ chip: TodayChip) {
        switch chip {
        case .sessions: self = .sessions
        case .findings: self = .findings
        case .newDocs: self = .newDocs
        case .proposals: self = .proposals
        case .conflicts: self = .conflicts
        default: return nil
        }
    }

    public var wire: TodayChip {
        switch self {
        case .sessions: .sessions
        case .findings: .findings
        case .newDocs: .newDocs
        case .proposals: .proposals
        case .conflicts: .conflicts
        }
    }
}

import Foundation
import PlumbDesign

// What the Today components draw (APP_DESIGN 4.5.3, 5.7.8, 5.7.9). Plain Sendable values: no generated plumb.v1
// type and no model appears here, so components can be snapshotted from fixtures and never reach the daemon.
// Built by the pure functions in TodayViewDataBuilder.swift.

/// One line of evidence, drawn through BasisMark.
public struct EvidenceLineData: Sendable, Hashable {
    public var basis: DSBasis
    public var text: String

    public init(basis: DSBasis, text: String) {
        self.basis = basis
        self.text = text
    }
}

/// The AI line of a card (layer 2), drawn with HypothesisMark; absent when AI is off or hypotheses are hidden.
public struct HypothesisData: Sendable, Hashable {
    public var text: String
    public var model: String
    public var promptVersion: String
    public var generatedAt: Date

    public init(text: String, model: String, promptVersion: String, generatedAt: Date) {
        self.text = text
        self.model = model
        self.promptVersion = promptVersion
        self.generatedAt = generatedAt
    }
}

/// A document an item is about.
public struct DocumentData: Sendable, Hashable {
    public var docUID: String
    public var path: String
    public var title: String?
    /// Nil when the daemon sent no authority or one this build cannot name (no badge).
    public var authority: DSAuthority?

    public init(docUID: String, path: String, title: String?, authority: DSAuthority?) {
        self.docUID = docUID
        self.path = path
        self.title = title
        self.authority = authority
    }
}

/// An action a card offers, in the daemon's key order.
public struct TodayActionData: Identifiable, Sendable, Equatable {
    public var kind: TodayActionKind
    public var title: LocalizedStringResource
    /// The key drawn as a keycap while the card has focus; nil for actions without one.
    public var keycap: Character?
    /// The tooltip: what the action does to the card and to AI agents (design/copy/finding-cards.md); nil when none.
    public var help: LocalizedStringResource?

    public var id: TodayActionKind { kind }

    public init(kind: TodayActionKind, title: LocalizedStringResource, keycap: Character?, help: LocalizedStringResource? = nil) {
        self.kind = kind
        self.title = title
        self.keycap = keycap
        self.help = help
    }
}

/// One TodayItem row (APP_DESIGN 5.7.9).
public struct TodayRowData: Identifiable, Sendable, Hashable {
    public enum Role: Sendable, Hashable {
        /// A session receipt heading its Morning Review group.
        case groupHeader(childCount: Int)
        /// An item of the receipt `headerID`.
        case groupChild(headerID: String)
        case ungrouped
    }

    public var id: String
    public var kind: TodayItemKindPresentation
    public var role: Role
    public var repoName: String
    public var title: String
    /// The subject line: the daemon's subject text, else the document path.
    public var subject: String?
    public var document: DocumentData?
    public var severity: DSSeverity?
    /// The daemon's state label ("Suspected"), shown verbatim.
    public var label: String?
    /// Layer 1: the single strongest line.
    public var strongestEvidence: EvidenceLineData?
    public var createdAt: Date
    public var isUnread: Bool
    /// Striking through and fading out after a judgment.
    public var isResolving: Bool
    /// "○ Thinking…": the AI line is still being written (only while hypotheses are visible).
    public var isThinking: Bool

    public init(
        id: String,
        kind: TodayItemKindPresentation,
        role: Role,
        repoName: String,
        title: String,
        subject: String?,
        document: DocumentData?,
        severity: DSSeverity?,
        label: String?,
        strongestEvidence: EvidenceLineData?,
        createdAt: Date,
        isUnread: Bool,
        isResolving: Bool,
        isThinking: Bool
    ) {
        self.id = id
        self.kind = kind
        self.role = role
        self.repoName = repoName
        self.title = title
        self.subject = subject
        self.document = document
        self.severity = severity
        self.label = label
        self.strongestEvidence = strongestEvidence
        self.createdAt = createdAt
        self.isUnread = isUnread
        self.isResolving = isResolving
        self.isThinking = isThinking
    }
}

/// A side-by-side excerpt (layer 3).
public struct PeekData: Sendable, Hashable {
    public var label: String
    public var path: String?
    public var startLine: Int
    public var lines: [String]
    /// Highlighted lines, 1-based and inclusive, in the file's numbering.
    public var highlight: ClosedRange<Int>?

    public init(label: String, path: String?, startLine: Int, lines: [String], highlight: ClosedRange<Int>?) {
        self.label = label
        self.path = path
        self.startLine = startLine
        self.lines = lines
        self.highlight = highlight
    }
}

/// The request a phone sent (flagged on, or confirm from, the companion).
public struct PhoneRequestData: Sendable, Hashable {
    public var device: String
    public var text: String

    public init(device: String, text: String) {
        self.device = device
        self.text = text
    }
}

/// The focused (or any) card with its three layers (APP_DESIGN 4.5.3): 1 always, 2 with ?, 3 with ␣.
public struct TodayCardData: Identifiable, Sendable, Equatable {
    public var row: TodayRowData
    public var layer: TriageLayer
    /// Layer 1: the suggestion line under the strongest evidence.
    public var suggestion: EvidenceLineData?
    public var phone: PhoneRequestData?
    /// Layer 2: the finding's description (from findings.get once loaded).
    public var detail: String?
    /// Layer 2: the finding's state, once findings.get answered.
    public var findingState: FindingCardState?
    /// Layer 2: every evidence line.
    public var evidence: [EvidenceLineData]
    /// Layer 2: the AI line, nil when AI is off or hypotheses are hidden.
    public var hypothesis: HypothesisData?
    /// Layer 3: excerpts.
    public var peeks: [PeekData]
    /// The actions this card offers and the client can carry out, in key order.
    public var actions: [TodayActionData]
    /// Keycaps show only on the focused card while single-key triage is live.
    public var showsKeycaps: Bool

    public var id: String { row.id }

    public init(
        row: TodayRowData,
        layer: TriageLayer,
        suggestion: EvidenceLineData?,
        phone: PhoneRequestData?,
        detail: String?,
        findingState: FindingCardState?,
        evidence: [EvidenceLineData],
        hypothesis: HypothesisData?,
        peeks: [PeekData],
        actions: [TodayActionData],
        showsKeycaps: Bool
    ) {
        self.row = row
        self.layer = layer
        self.suggestion = suggestion
        self.phone = phone
        self.detail = detail
        self.findingState = findingState
        self.evidence = evidence
        self.hypothesis = hypothesis
        self.peeks = peeks
        self.actions = actions
        self.showsKeycaps = showsKeycaps
    }
}

/// The quiet-start banner of one repository (days 1-6), or its one-time day-7 line.
/// "Some checks of main didn't run, so Today may be missing items. [Try Again] [Show Activity]" (b2-36): one per
/// repository whose latest check did not finish.
public struct ChecksIncompleteData: Identifiable, Sendable, Equatable {
    /// The repository id.
    public var id: String
    public var text: LocalizedStringResource
    /// Try Again was pressed and the request is on its way.
    public var isRetrying: Bool

    public init(id: String, text: LocalizedStringResource, isRetrying: Bool = false) {
        self.id = id
        self.text = text
        self.isRetrying = isRetrying
    }
}

public struct QuietStartBannerData: Identifiable, Sendable, Equatable {
    public var repoID: String
    public var repoName: String
    public var day: Int
    public var days: Int
    public var heldCount: Int
    /// True for the day-7 "Quiet start is over" line.
    public var isOver: Bool
    public var text: LocalizedStringResource

    public var id: String { repoID }

    public init(repoID: String, repoName: String, day: Int, days: Int, heldCount: Int, isOver: Bool, text: LocalizedStringResource) {
        self.repoID = repoID
        self.repoName = repoName
        self.day = day
        self.days = days
        self.heldCount = heldCount
        self.isOver = isOver
        self.text = text
    }
}

/// The overview modules that replace the detail card when NEEDS YOU is empty.
public struct OverviewData: Sendable, Hashable {
    public struct Source: Sendable, Hashable {
        public var area: String
        public var document: DocumentData?
        public var health: SourceHealthPresentation
        public var detail: String

        public init(area: String, document: DocumentData?, health: SourceHealthPresentation, detail: String) {
            self.area = area
            self.document = document
            self.health = health
            self.detail = detail
        }
    }

    public struct KnowledgeChange: Sendable, Hashable {
        public var at: Date
        public var document: DocumentData
        public var line: EvidenceLineData

        public init(at: Date, document: DocumentData, line: EvidenceLineData) {
            self.at = at
            self.document = document
            self.line = line
        }
    }

    public struct System: Sendable, Hashable {
        public var name: String
        /// 0...1 as the daemon sent it.
        public var coverage: Double
        public var freshness: DSFreshnessBand

        public init(name: String, coverage: Double, freshness: DSFreshnessBand) {
            self.name = name
            self.coverage = coverage
            self.freshness = freshness
        }
    }

    public var sourcesOfTruth: [Source]
    public var knowledgeChanges: [KnowledgeChange]
    public var systems: [System]

    public init(sourcesOfTruth: [Source], knowledgeChanges: [KnowledgeChange], systems: [System]) {
        self.sourcesOfTruth = sourcesOfTruth
        self.knowledgeChanges = knowledgeChanges
        self.systems = systems
    }
}

/// A filter chip with the daemon's count.
public struct TodayChipData: Identifiable, Sendable, Hashable {
    public var kind: TodayChipKind
    public var count: Int
    public var isSelected: Bool

    public var id: TodayChipKind { kind }

    public init(kind: TodayChipKind, count: Int, isSelected: Bool) {
        self.kind = kind
        self.count = count
        self.isSelected = isSelected
    }
}

/// The Today header: date line, deterministic headline, progress and chips.
public struct HeadlineData: Sendable, Equatable {
    public var dateLine: LocalizedStringResource
    public var headline: LocalizedStringResource?
    public var overnight: LocalizedStringResource?
    /// The catch-up paragraph after more than 3 days away, verbatim from the daemon.
    public var sinceAway: String?
    public var progressStart: Int
    public var progressRemaining: Int
    public var progressText: LocalizedStringResource
    public var chips: [TodayChipData]
    /// "AI hypotheses off: ..." when AI is unavailable (one footnote, never an error).
    public var aiFootnote: LocalizedStringResource?
    /// True from a stream reset until the next snapshot: what is shown may be behind.
    public var isStale: Bool
    /// The repository whose checks are still running (indexing): Today says so and does not claim all is quiet.
    public var checkingRepoName: String?

    public init(
        dateLine: LocalizedStringResource,
        headline: LocalizedStringResource?,
        overnight: LocalizedStringResource?,
        sinceAway: String?,
        progressStart: Int,
        progressRemaining: Int,
        progressText: LocalizedStringResource,
        chips: [TodayChipData],
        aiFootnote: LocalizedStringResource?,
        isStale: Bool,
        checkingRepoName: String? = nil
    ) {
        self.checkingRepoName = checkingRepoName
        self.dateLine = dateLine
        self.headline = headline
        self.overnight = overnight
        self.sinceAway = sinceAway
        self.progressStart = progressStart
        self.progressRemaining = progressRemaining
        self.progressText = progressText
        self.chips = chips
        self.aiFootnote = aiFootnote
        self.isStale = isStale
    }
}

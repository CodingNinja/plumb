import Foundation
import PlumbClient
import PlumbDesign

/// What the evidence card and the claim popover show for one claim (APP_DESIGN 4.5.9, 5.7.6, 10.9), built from
/// claims.get. Everything here is a decision about words and order; drawing lives in the views.
public struct EvidenceCardModel: Equatable, Sendable {
    /// One SUPPORTED BY chip.
    public struct Chip: Identifiable, Equatable, Sendable {
        public var id: Int
        public var kind: PlumbDesign.EvidenceKind
        public var text: String
        public var changedSinceVerified: Bool
        public var path: String?
        public var line: Int64?
    }

    /// One WHAT CHANGED entry: a heading and the lines that went and came.
    public struct Change: Identifiable, Equatable, Sendable {
        public var id: Int
        public var heading: String
        public var removed: [String]
        public var added: [String]
    }

    /// The AI READ line: always a hypothesis (APP_DESIGN 4.1.1), with the facts the mark's tooltip needs.
    public struct AIRead: Equatable, Sendable {
        public var text: String
        public var model: String
        public var promptVersion: Int
        public var date: Date
    }

    /// Why, by whom and when a claim was recorded as refuted.
    public struct Refutation: Equatable, Sendable {
        public var reason: String
        public var correctStatement: String?
        public var actor: String
        public var date: String
    }

    public struct Seal: Equatable, Sendable {
        public var commit: String
        public var date: String
        public var actor: String
    }

    public var claimID: String
    public var text: String
    public var state: DSClaimState
    /// "Asserted" or "Hedged: ‘nearest relative’".
    public var strength: String
    /// "Repo label: INFERRED → hedged", only when the repo uses its own vocabulary.
    public var repoLabel: String?
    public var chips: [Chip]
    public var seal: Seal?
    public var changes: [Change]
    public var aiRead: AIRead?
    public var refutation: Refutation?
    /// The answers this claim takes, in the order V, C, H.
    public var actions: [ReaderFindingAction]
    public var canCopyFixPrompt: Bool
    public var canRecordRefuted: Bool
    public var findingID: String?

    /// The lines of a mini-diff shown at most (a long hunk is a peek, not a diff viewer).
    static let hunkLineLimit = 6

    public init(_ claim: ClaimDetail, formatting: ReaderFormatting) {
        claimID = claim.claimID
        text = claim.text
        state = DSClaimState(claim.status)
        let isHedged = claim.strength == .hedged
        strength = if isHedged {
            claim.hedge.map { EvidenceText.hedged(cue: $0) } ?? EvidenceText.hedged
        } else {
            EvidenceText.asserted
        }
        repoLabel = claim.epistemicLabel.map {
            EvidenceText.repoLabel($0.repoLabel, mapsTo: Self.word(for: $0.mapsTo))
        }
        chips = claim.supportedBy.enumerated().map { index, ref in
            Chip(
                id: index, kind: Self.kind(of: ref), text: ref.label, changedSinceVerified: ref.changedSinceVerified ?? false,
                path: ref.path, line: ref.lineStart
            )
        }
        // A claim that has not been checked yet has no verification to show: "verified <commit>" beside "Not checked yet"
        // would contradict itself (the daemon already leaves it out; this keeps an older daemon consistent too).
        seal = claim.status == .aiUnchecked ? nil : claim.lastVerified.map {
            Seal(commit: String($0.commit.prefix(7)), date: formatting.shortDate($0.verifiedAt), actor: Self.actor($0.by))
        }
        changes = Self.changes(claim)
        aiRead = claim.aiRead.map {
            AIRead(text: $0.text, model: $0.model, promptVersion: Self.version($0.promptVersion), date: $0.generatedAt)
        }
        refutation = claim.refutation.map {
            Refutation(
                reason: $0.reason, correctStatement: $0.correctStatement, actor: Self.actor($0.by), date: formatting.shortDate($0.at)
            )
        }
        findingID = claim.findingID
        // Only the claim's own mapping decides which answers exist; a claim with no finding has nothing to judge.
        let offered = Set(claim.actions.compactMap { ReaderFindingAction($0.action) })
        actions = claim.findingID == nil ? [] : ReaderFindingAction.allCases.filter(offered.contains)
        canCopyFixPrompt = claim.findingID != nil && claim.status != .refuted
        canRecordRefuted = claim.status != .refuted
    }

    // MARK: Derived

    /// The first chip that points at a file: what Open code opens.
    public var codeChip: Chip? { chips.first { $0.path != nil } }

    public var spokenSummary: String {
        EvidenceText.summary(
            claim: text, state: state.word, strength: strength, evidence: chips.count, hasAIRead: aiRead != nil
        )
    }

    // MARK: Mapping

    /// The nearest presentation kind for a wire evidence kind: a literal found in a file reads as a file, a derived
    /// fact as an anchor, a session as a document and a judged verification as its commit.
    static func kind(of ref: EvidenceRef) -> PlumbDesign.EvidenceKind {
        switch ref.kind {
        case .file, .literal: .file
        case .symbol: .symbol
        case .commit, .verification: .commit
        case .document, .session: .document
        default: .anchor
        }
    }

    private static func word(for strength: AssertionStrength) -> String {
        strength == .hedged ? EvidenceText.hedged.lowercased() : EvidenceText.asserted.lowercased()
    }

    private static func actor(_ info: ActorInfo) -> String {
        info.isYou == true ? EvidenceText.t("claim.actor.you", "you") : info.name
    }

    /// "v3" and "3" are version 3; text with no digits is version 0 (shown as such, never invented).
    static func version(_ text: String) -> Int {
        Int(text.filter(\.isNumber)) ?? 0
    }

    private static func changes(_ claim: ClaimDetail) -> [Change] {
        let facts = claim.whatChanged.enumerated().map { index, fact in
            Change(
                id: index, heading: fact.text,
                removed: fact.was.map(lines) ?? [],
                added: fact.now.map(lines) ?? []
            )
        }
        let hasLines = facts.contains { !$0.removed.isEmpty || !$0.added.isEmpty }
        guard !hasLines, !claim.changedHunks.isEmpty else { return facts }
        // The daemon sent hunks but no was/now: the hunks are the mini-diff, under the first fact's heading.
        var removed: [String] = []
        var added: [String] = []
        for line in claim.changedHunks.flatMap(\.lines) where removed.count + added.count < hunkLineLimit {
            if line.op == .removed { removed.append(line.text) } else if line.op == .added { added.append(line.text) }
        }
        return [Change(id: 0, heading: facts.first?.heading ?? "", removed: removed, added: added)]
    }

    private static func lines(_ text: String) -> [String] {
        text.split(separator: "\n", omittingEmptySubsequences: true).map(String.init)
    }
}

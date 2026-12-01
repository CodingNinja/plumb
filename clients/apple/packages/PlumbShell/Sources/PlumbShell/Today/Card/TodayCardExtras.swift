import Foundation
import PlumbClient
import PlumbDesign

/// What a card shows beyond `TodayCardData`: the facts the wire item carries that the view data does not (APP_DESIGN
/// 4.5.3). Plain values; the daemon-facing builder below fills what the item has and callers fill the rest.
public struct TodayCardExtras: Sendable, Hashable {
    /// The classification of a new document, to confirm (IntentLabel; dashed when only the model suggests it).
    public struct Classification: Sendable, Hashable {
        public var family: DSIntentFamily
        public var symbol: DS.Symbol.Intent
        public var title: String
        public var hypothesisOnly: Bool

        public init(family: DSIntentFamily, symbol: DS.Symbol.Intent, title: String, hypothesisOnly: Bool) {
            self.family = family
            self.symbol = symbol
            self.title = title
            self.hypothesisOnly = hypothesisOnly
        }
    }

    /// The agent or person that created the subject ("Claude Code"), for the provenance line.
    public var actorName: String?
    public var branch: String?
    /// The second document an item names (a duplicate's original, a conflict's other side).
    public var pair: DocumentData?
    public var classification: Classification?
    /// A proposal's rationale, shown as "Agent says".
    public var rationale: String?
    /// Typed references for a finding's chips, when the caller has them; else they are read from the evidence lines.
    public var chipsOverride: [FindingEvidence]?

    public init(
        actorName: String? = nil,
        branch: String? = nil,
        pair: DocumentData? = nil,
        classification: Classification? = nil,
        rationale: String? = nil,
        chipsOverride: [FindingEvidence]? = nil
    ) {
        self.actorName = actorName
        self.branch = branch
        self.pair = pair
        self.classification = classification
        self.rationale = rationale
        self.chipsOverride = chipsOverride
    }

    public static let none = TodayCardExtras()

    /// The provenance line ("Created by Claude Code · branch agent/ledger"); nil without an actor.
    var provenanceText: String? {
        guard let actorName else { return nil }
        if let branch {
            return TodayCardText.format("card.provenance.actor_branch", actorName, branch)
        }
        return TodayCardText.format("card.provenance.actor", actorName)
    }

    /// What the wire item carries: the actor, and for a proposal its first attested line as the rationale.
    public init(item: TodayItem, branch: String? = nil) {
        self.init(
            actorName: item.actor?.name,
            branch: branch ?? item.receipt?.branch,
            pair: nil,
            classification: nil,
            rationale: item.kind == .proposal ? item.evidence.first(where: { $0.basis == .attested })?.text : nil
        )
    }
}

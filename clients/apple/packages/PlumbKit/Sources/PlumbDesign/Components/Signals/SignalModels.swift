import SwiftUI

/// The five freshness bands (APP_DESIGN §5.4.3). The band, never the number, is what the surface shows.
public extension DSFreshnessBand {

    /// Fresh from 70, Drifting 40 to 69, Stale below 40.
    init(score: Int) {
        self = score >= 70 ? .fresh : score >= 40 ? .drifting : .stale
    }

    /// The pp-01 health phrase (decisions/pp-01-health-words.md): Up to date, May be out of date, Needs a look, Not
    /// checked yet, Kept as a record. Never "Fresh", "Drifting" or "Stale".
    var word: String { phrase.title }

    /// A short word to show beside the glyph where the band needs a person's attention; nil where the glyph and its tooltip suffice.
    var attentionWord: String? {
        self == .stale ? phrase.title : nil
    }

    /// The tooltip: what the band means for a reader and what to do (CLAUDE.md: every mark explains itself).
    var help: String { phrase.help }

    /// "May be out of date. Score 42 of 100. 3 of 8 dependencies changed since verified."
    func spokenLabel(reason: String? = nil, score: Int? = nil) -> String {
        SignalText.spoken(word, number: score.map(SignalText.score), reason: reason)
    }

    internal var tone: SignalTone {
        switch self {
        case .fresh: .ok
        case .drifting: .watch
        case .stale: .act
        case .unknown: .tertiary
        case .exempt: .historical
        }
    }

    internal var symbol: DS.Symbol.Freshness {
        switch self {
        case .fresh: .fresh
        case .drifting: .drifting
        case .stale: .stale
        case .unknown: .unknown
        case .exempt: .exempt
        }
    }
}

/// Shape is severity (APP_DESIGN §5.4.4).
public extension DSSeverity {

    var word: String {
        switch self {
        case .critical: SignalText.sig("severity.critical", "Fix now")
        case .high: SignalText.sig("severity.high", "Fix soon")
        case .medium: SignalText.sig("severity.medium", "Worth fixing")
        case .low: SignalText.sig("severity.low", "Minor")
        case .info: SignalText.sig("severity.info", "Just noting")
        }
    }

    /// The tooltip of the word: severity is urgency, how much this matters (design/copy/finding-cards.md).
    var help: String { help(wording: .current()) }

    /// The same in a wording: the reader's says "AI assistants", the developer's "AI agents".
    func help(wording: DSWording) -> String {
        switch self {
        case .critical:
            wording == .plain
                ? SignalText.sig("severity.critical.help.plain", "How much this matters: urgent. People or AI assistants are being misled right now.")
                : SignalText.sig("severity.critical.help", "How much this matters: urgent. People or AI agents are being misled right now.")
        case .high:
            wording == .plain
                ? SignalText.sig("severity.high.help.plain", "How much this matters: important. People or AI assistants will be misled if it stays.")
                : SignalText.sig("severity.high.help", "How much this matters: important. People or AI agents will be misled if it stays.")
        case .medium: SignalText.sig("severity.medium.help", "How much this matters: worth fixing when you are next working in this area.")
        case .low: SignalText.sig("severity.low.help", "How much this matters: a small problem. Fix it if it is convenient.")
        case .info: SignalText.sig("severity.info.help", "How much this matters: not a problem yet. Plumb noticed something you may want to know.")
        }
    }

    func spokenLabel(reason: String? = nil) -> String {
        SignalText.spoken(word, reason: reason)
    }

    internal var tone: SignalTone {
        switch self {
        case .critical: .urgent
        case .high: .act
        case .medium: .watch
        case .low: .low
        case .info: .tertiary
        }
    }

    internal var symbol: DS.Symbol.Severity {
        switch self {
        case .critical: .critical
        case .high: .high
        case .medium: .medium
        case .low: .low
        case .info: .info
        }
    }
}

/// Verification state (APP_DESIGN §5.4.5).
public extension DSValidity {

    /// The pp-01 health phrase, the same words every page uses for "is this still true?".
    var word: String { phrase.title }

    /// The claim-level detail that may follow the phrase where it adds meaning ("Needs a look" then "Evidence broken").
    var shortWord: String {
        switch self {
        case .verifiedCurrent: SignalText.sig("validity.verified.short", "Verified")
        case .drifted: SignalText.sig("validity.drifted.short", "Changed since checked")
        case .evidenceBroken: SignalText.sig("validity.evidenceBroken.short", "Evidence broken")
        case .suspectedInaccurate: SignalText.sig("validity.suspected.short", "May be wrong")
        case .unknown: SignalText.sig("validity.unknown.short", "Not checked yet")
        }
    }

    /// The detail line for the two states where the phrase alone does not say why; nil elsewhere.
    var detail: String? {
        switch self {
        case .evidenceBroken, .suspectedInaccurate: shortWord
        case .verifiedCurrent, .drifted, .unknown: nil
        }
    }

    /// A short word to show beside the seal where it needs attention; nil elsewhere.
    var attentionWord: String? {
        switch self {
        case .evidenceBroken, .suspectedInaccurate: phrase.title
        case .verifiedCurrent, .drifted, .unknown: nil
        }
    }

    /// The tooltip: what the seal means and what to do.
    var help: String {
        switch self {
        case .verifiedCurrent: SignalText.sig("validity.verified.help", "Every claim in this document was checked against what it cites, and it still holds. Nothing to do.")
        case .drifted: SignalText.sig("validity.drifted.help", "Checked before, but things it cites have changed since. Click to see what changed.")
        case .evidenceBroken: SignalText.sig("validity.evidenceBroken.help", "Evidence broken: things this document cites no longer exist. Click to see them.")
        case .suspectedInaccurate: SignalText.sig("validity.suspected.help", "Something here may be wrong. Click to see what was flagged and why.")
        case .unknown: SignalText.sig("validity.unknown.help", "Plumb has not checked this document against what it cites yet. Nothing to do; Plumb will check it.")
        }
    }

    /// "Needs a look. Evidence broken. 2 symbols are missing."
    func spokenLabel(reason: String? = nil) -> String {
        SignalText.spoken(word, number: detail, reason: reason)
    }

    internal var tone: SignalTone {
        switch self {
        case .verifiedCurrent: .verified
        case .drifted, .suspectedInaccurate: .watch
        case .evidenceBroken: .act
        case .unknown: .tertiary
        }
    }

    internal var symbol: DS.Symbol.Validity? {
        switch self {
        case .verifiedCurrent: .verified
        case .drifted: .drifted
        case .evidenceBroken: .evidenceBroken
        case .suspectedInaccurate: .suspected
        case .unknown: nil
        }
    }
}

/// The seven states of a gutter claim marker (APP_DESIGN §5.7.6).
public extension DSClaimState {

    var word: String {
        switch self {
        case .supported: SignalText.sig("claim.supported", "Supported")
        case .evidenceChanged: SignalText.sig("claim.evidenceChanged", "Evidence changed")
        case .contradicted: SignalText.sig("claim.contradicted", "Contradicted")
        case .unsupported: SignalText.sig("claim.unsupported", "Unsupported")
        case .aiUnchecked: SignalText.sig("claim.aiUnchecked", "Not checked yet")
        case .certaintyEscalation: SignalText.sig("claim.certaintyEscalation", "Certainty escalated")
        case .refuted: SignalText.sig("claim.refuted", "Refuted")
        }
    }

    /// The tooltip: what this marker beside the sentence means and what to do.
    var help: String {
        switch self {
        case .supported: SignalText.sig("claim.supported.help", "This sentence is backed by what it cites.")
        case .evidenceChanged: SignalText.sig("claim.evidenceChanged.help", "What this sentence cites has changed since it was checked. Click to review it.")
        case .contradicted: SignalText.sig("claim.contradicted.help", "What this sentence cites says something different. Click to see the evidence.")
        case .unsupported: SignalText.sig("claim.unsupported.help", "This sentence cites nothing to back it up.")
        case .aiUnchecked: SignalText.sig("claim.aiUnchecked.help", "Written by an AI and not checked by anyone yet.")
        case .certaintyEscalation: SignalText.sig("claim.certaintyEscalation.help", "This sounds more certain than the evidence it cites. Click to review it.")
        case .refuted: SignalText.sig("claim.refuted.help", "This was shown to be wrong. It stays here as a record.")
        }
    }

    func spokenLabel(reason: String? = nil) -> String {
        SignalText.spoken(SignalText.sig("claim.prefix", "Claim") + ": " + word, reason: reason)
    }
}

/// What an evidence chip points at.
public enum EvidenceKind: String, CaseIterable, Sendable, Hashable {
    case file, symbol, commit, anchor, document

    public var word: String {
        switch self {
        case .file: SignalText.sig("evidence.file", "File")
        case .symbol: SignalText.sig("evidence.symbol", "Symbol")
        case .commit: SignalText.sig("evidence.commit", "Commit")
        case .anchor: SignalText.sig("evidence.anchor", "Anchor")
        case .document: SignalText.sig("evidence.document", "Document")
        }
    }

    internal var symbolName: String {
        switch self {
        case .file: DS.Symbol.Provenance.sourceFile.name
        case .symbol: DS.Symbol.Finding.missingSymbol.name
        case .commit: DS.Symbol.Provenance.commit.name
        case .anchor: DS.Symbol.Finding.brokenAnchor.name
        case .document: DS.Symbol.Intent.other.name
        }
    }
}

/// The colours the signal atoms draw with: tokens only, resolved for views and for TextKit images alike.
enum SignalTone: Sendable, Hashable {
    case ok, watch, act, urgent, low, tertiary, hypothesis, historical, verified

    var color: Color {
        switch self {
        case .ok: Color.ds.signalOk
        case .watch: Color.ds.signalWatch
        case .act: Color.ds.signalAct
        case .urgent: Color.ds.signalUrgent
        case .low: Color.ds.signalLow
        case .tertiary: Color.ds.labelTertiary
        case .hypothesis: Color.ds.hypothesis
        case .historical: Color.ds.temporalHistorical
        case .verified: Color.ds.validityVerified
        }
    }

    var platformColor: DSPlatformColor {
        let tokens = DSPlatformColor.ds
        return switch self {
        case .ok: tokens.signalOk
        case .watch: tokens.signalWatch
        case .act: tokens.signalAct
        case .urgent: tokens.signalUrgent
        case .low: tokens.signalLow
        case .tertiary: tokens.labelTertiary
        case .hypothesis: tokens.hypothesis
        case .historical: tokens.temporalHistorical
        case .verified: tokens.validityVerified
        }
    }
}

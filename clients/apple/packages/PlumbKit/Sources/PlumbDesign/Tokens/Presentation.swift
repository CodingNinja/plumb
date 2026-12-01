/// Presentation vocabulary that PlumbDesign components take (APP_DESIGN §5.4, §5.7). These enums are deliberately
/// dependency-free: PlumbDesign never imports PlumbClient. PlumbRender maps the generated plumb.v1 values onto them
/// (Core/Presentation+Generated.swift), so components never see a wire type and a newer daemon's unknown value
/// becomes the honest neutral case at one place (decisions/m6b-01-presentation-enums.md).

/// Where a fact comes from: the certainty grammar every derived item draws through BasisMark/BasisStroke.
public enum DSBasis: String, CaseIterable, Sendable, Hashable {
    /// Deterministic fact from files or git (solid).
    case observed
    /// Stated heuristic rule with a confidence.
    case inferred
    /// AI interpretation; always drawn with the hypothesis grammar.
    case hypothesis
    /// A human decision in the ledger.
    case judged
    /// Asserted by an agent and re-checked deterministically.
    case attested
}

/// Finding severity, most severe first.
public enum DSSeverity: String, CaseIterable, Sendable, Hashable {
    case critical
    case high
    case medium
    case low
    case info
}

/// Freshness band of a document's score.
public enum DSFreshnessBand: String, CaseIterable, Sendable, Hashable {
    case fresh
    case drifting
    case stale
    /// No dependencies to measure (also the neutral case for values this build does not know).
    case unknown
    /// Exempt from freshness (for example generated references).
    case exempt
}

/// Validity of a document's verification seal.
public enum DSValidity: String, CaseIterable, Sendable, Hashable {
    case verifiedCurrent
    case drifted
    case evidenceBroken
    case suspectedInaccurate
    /// Never verified (also the neutral case for values this build does not know).
    case unknown
}

/// The authority vocabulary (APP_DESIGN §4.1.3) plus Contested, which replaces the label when no clear source of
/// truth exists among the candidates.
public enum DSAuthority: String, CaseIterable, Sendable, Hashable {
    case sourceOfTruth
    case current
    case proposal
    case workingNotes
    case historical
    case superseded
    case contested
}

/// The seven claim marker states (APP_DESIGN §5.7.6).
public enum DSClaimState: String, CaseIterable, Sendable, Hashable {
    /// ● supported.
    case supported
    /// ◐ evidence changed.
    case evidenceChanged
    /// ○ contradicted.
    case contradicted
    /// ◌ unsupported (also the neutral case for values this build does not know: nothing established).
    case unsupported
    /// ✦ AI-extracted, unchecked.
    case aiUnchecked
    /// ↑ certainty escalation.
    case certaintyEscalation
    /// ✕ refuted.
    case refuted
}

/// Intent family: picks the intent tile colour and glyph.
public enum DSIntentFamily: String, CaseIterable, Sendable, Hashable {
    case reference
    case guide
    case decision
    case exploration
    case plan
    case record
    case agent
    /// Anything else (also the neutral case for values this build does not know).
    case other
}

/// Document lifecycle shown in the reader header and rows.
public enum DSLifecycle: String, CaseIterable, Sendable, Hashable {
    case draft
    case active
    case needsReview
    case completed
    case superseded
    case archived
    case historical
}

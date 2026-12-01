/// How a derived fact is known. Drawn through `BasisMark` in the UI (APP_DESIGN §5 basis grammar).
/// `judged` and `attested` appear only in L2/ledger data, never in L1 tables.
public enum Basis: String, Sendable, Codable, CaseIterable {
    case observed, inferred, hypothesis, judged, attested
}

/// Relationship tier (APP_DESIGN §9.2 `relationships.tier`).
public enum Tier: String, Sendable, Codable, CaseIterable {
    case direct, structural, semantic
}

public enum Intent: String, Sendable, Codable, CaseIterable {
    case readme, architecture
    case designProposal = "design_proposal"
    case decision, specification
    case apiReference = "api_reference"
    case guideSetup = "guide_setup"
    case plan, todo, investigation
    case sessionNotes = "session_notes"
    case agentInstructions = "agent_instructions"
    case changelog
    case meetingNotes = "meeting_notes"
    case testDocs = "test_docs"
    case research, policy
    case generatedReference = "generated_reference"
    case lfsPointer = "lfs_pointer"
    case other
}

/// `lifecycle_final` values; `lifecycle_base` and `lifecycle_judged` use the subset without `draft` and `needs_review`.
public enum Lifecycle: String, Sendable, Codable, CaseIterable {
    case draft, active
    case needsReview = "needs_review"
    case completed, superseded, archived, historical
}

/// Authority labels. "Contested" is a separate flag, not a label (APP_DESIGN §4.1.3).
public enum Authority: String, Sendable, Codable, CaseIterable {
    case sourceOfTruth = "source_of_truth"
    case current, proposal
    case workingNotes = "working_notes"
    case historical, superseded
}

public enum Severity: String, Sendable, Codable, CaseIterable, Comparable {
    case info, low, medium, high, critical

    public static func < (lhs: Severity, rhs: Severity) -> Bool {
        lhs.rank < rhs.rank
    }

    private var rank: Int {
        switch self {
        case .info: 0
        case .low: 1
        case .medium: 2
        case .high: 3
        case .critical: 4
        }
    }
}

public enum FindingState: String, Sendable, Codable, CaseIterable {
    case confirmed, suspected, historical
    case intentionalException = "intentional_exception"
    case dismissed
    case verifiedCorrect = "verified_correct"
}

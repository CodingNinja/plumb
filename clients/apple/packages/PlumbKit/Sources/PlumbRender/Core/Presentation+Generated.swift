import PlumbClient
import PlumbDesign

// Generated plumb.v1 values -> PlumbDesign's presentation enums (decisions/m6b-01-presentation-enums.md). Every value
// the catalogue defines has its own case; a value a newer daemon adds maps to the honest neutral case named on each
// initialiser (never to a stronger statement than the client can make). Tests iterate `allKnown` to keep this
// exhaustive when the catalogue grows.

public extension DSBasis {
    /// Unknown -> hypothesis: the weakest-certainty grammar, so an unknown basis is never drawn as fact.
    init(_ basis: Basis) {
        switch basis {
        case .observed: self = .observed
        case .inferred: self = .inferred
        case .hypothesis: self = .hypothesis
        case .judged: self = .judged
        case .attested: self = .attested
        default: self = .hypothesis
        }
    }
}

public extension DSSeverity {
    /// Unknown -> info: shown, never escalated.
    init(_ severity: Severity) {
        switch severity {
        case .critical: self = .critical
        case .high: self = .high
        case .medium: self = .medium
        case .low: self = .low
        case .info: self = .info
        default: self = .info
        }
    }
}

public extension DSFreshnessBand {
    /// Unknown -> unknown.
    init(_ band: FreshnessBand) {
        switch band {
        case .fresh: self = .fresh
        case .drifting: self = .drifting
        case .stale: self = .stale
        case .unknown: self = .unknown
        case .exempt: self = .exempt
        default: self = .unknown
        }
    }
}

public extension DSValidity {
    /// Unknown -> unknown (shown as never verified, not as verified).
    init(_ state: ValidityState) {
        switch state {
        case .verifiedCurrent: self = .verifiedCurrent
        case .drifted: self = .drifted
        case .evidenceBroken: self = .evidenceBroken
        case .suspectedInaccurate: self = .suspectedInaccurate
        case .unknown: self = .unknown
        default: self = .unknown
        }
    }
}

public extension DSAuthority {
    /// Unknown -> nil: no badge, rather than claiming an authority the client cannot name.
    init?(_ label: AuthorityLabel) {
        switch label {
        case .sourceOfTruth: self = .sourceOfTruth
        case .current: self = .current
        case .proposal: self = .proposal
        case .workingNotes: self = .workingNotes
        case .historical: self = .historical
        case .superseded: self = .superseded
        default: return nil
        }
    }

    /// Contested replaces the label when no clear source of truth exists among the candidates.
    init?(_ info: AuthorityInfo) {
        if info.contested {
            self = .contested
        } else {
            self.init(info.label)
        }
    }
}

public extension DSClaimState {
    /// Unknown -> unsupported (◌): nothing established, never a supported or refuted mark.
    init(_ status: ClaimStatus) {
        switch status {
        case .supported: self = .supported
        case .evidenceChanged: self = .evidenceChanged
        case .contradicted: self = .contradicted
        case .unsupported: self = .unsupported
        case .aiUnchecked: self = .aiUnchecked
        case .certaintyEscalation: self = .certaintyEscalation
        case .refuted: self = .refuted
        default: self = .unsupported
        }
    }
}

public extension DSIntentFamily {
    /// Unknown -> other.
    init(_ family: IntentFamily) {
        switch family {
        case .reference: self = .reference
        case .guide: self = .guide
        case .decision: self = .decision
        case .exploration: self = .exploration
        case .plan: self = .plan
        case .record: self = .record
        case .agent: self = .agent
        case .other: self = .other
        default: self = .other
        }
    }
}

public extension DSLifecycle {
    /// Unknown -> nil: no lifecycle pill.
    init?(_ lifecycle: Lifecycle) {
        switch lifecycle {
        case .draft: self = .draft
        case .active: self = .active
        case .needsReview: self = .needsReview
        case .completed: self = .completed
        case .superseded: self = .superseded
        case .archived: self = .archived
        case .historical: self = .historical
        default: return nil
        }
    }
}

public extension LivingReferenceState {
    /// ok and ok_not_checked_out resolve, and so does ignored_target (on disk); missing targets, renames, case-only
    /// matches and ambiguous wikilinks are broken (each is a finding); external URLs, targets outside the repository
    /// and unknown values are unchecked (no claim either way).
    init(_ status: LinkStatus) {
        switch status {
        case .ok, .okNotCheckedOut, .ignoredTarget: self = .resolved
        case .missingFile, .missingAnchor, .missingSymbol, .missingCommand, .renamed, .caseMismatch, .ambiguous: self = .broken
        case .externalUnchecked, .outsideRepo: self = .unchecked
        default: self = .unchecked
        }
    }
}

public extension RenderOverlay.DiffChange {
    /// Unknown -> changed.
    init(_ kind: SectionChangeKind) {
        switch kind {
        case .added: self = .added
        case .changed: self = .changed
        case .removed: self = .removed
        default: self = .changed
        }
    }
}

public extension RenderOverlay {
    /// A documents.overlays pin. Nil for an overlay kind this build does not know (it cannot be drawn honestly).
    init?(_ overlay: ReaderOverlay) {
        let state: State
        let id: String
        switch overlay.overlayKind {
        case .claim:
            state = .claim(overlay.claimStatus.map(DSClaimState.init) ?? .unsupported)
            id = overlay.claimID ?? "claim:\(overlay.blockID):\(overlay.range.startOffset)"
        case .finding:
            state = .finding(overlay.severity.map(DSSeverity.init) ?? .info)
            id = overlay.findingID ?? "finding:\(overlay.blockID):\(overlay.range.startOffset)"
        case .reference:
            // The daemon decides: resolved draws the dotted underline, not resolved the dashed one and a FindingDot.
            state = .reference(overlay.resolved ? .resolved : .broken)
            id = "reference:\(overlay.blockID):\(overlay.range.startOffset)"
        default:
            return nil
        }
        self.init(
            id: id,
            state: state,
            sourceRange: Int(overlay.range.startOffset) ..< Int(overlay.range.endOffset),
            blockID: overlay.blockID,
            basis: DSBasis(overlay.basis),
            label: overlay.label
        )
    }
}

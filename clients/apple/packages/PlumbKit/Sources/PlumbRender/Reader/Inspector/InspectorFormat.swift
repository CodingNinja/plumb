import Foundation
import PlumbClient
import PlumbDesign

/// How the inspector writes dates and short ids. Time, locale and time zone are injected, so a snapshot or a test
/// never depends on the machine or the day.
struct InspectorFormat: Sendable {
    var now: Date
    var locale: Locale
    var timeZone: TimeZone

    init(now: Date, locale: Locale = .current, timeZone: TimeZone = .current) {
        self.now = now
        self.locale = locale
        self.timeZone = timeZone
    }

    /// "3 weeks ago".
    func relative(_ date: Date) -> String {
        let formatter = RelativeDateTimeFormatter()
        formatter.locale = locale
        formatter.unitsStyle = .full
        return formatter.localizedString(for: date, relativeTo: now)
    }

    /// "13 Nov".
    func day(_ date: Date) -> String {
        let style = Date.FormatStyle(locale: locale, timeZone: timeZone).day().month(.abbreviated)
        return date.formatted(style)
    }

    /// Seven characters, as everywhere in the UI.
    static func short(_ commit: String) -> String {
        String(commit.prefix(7))
    }

    /// "3.1k" style is not needed: line counts are small. Signed with a true minus.
    static func signed(added: Int64, removed: Int64) -> (added: String, removed: String) {
        ("+\(added)", "\u{2212}\(removed)")
    }
}

// MARK: Words for wire values (the presentation enums carry the symbols; these carry the sentences)

enum InspectorWords {
    static func band(_ band: DSFreshnessBand) -> String {
        switch band {
        case .fresh: InspectorText.string("band.fresh", "Fresh")
        case .drifting: InspectorText.string("band.drifting", "Drifting")
        case .stale: InspectorText.string("band.stale", "Stale")
        case .unknown: InspectorText.string("band.unknown", "Not measured")
        case .exempt: InspectorText.string("band.exempt", "Exempt")
        }
    }

    static func validity(_ state: DSValidity) -> String {
        switch state {
        case .verifiedCurrent: InspectorText.string("validity.verified", "Verified")
        case .drifted: InspectorText.string("validity.drifted", "Drifted")
        case .evidenceBroken: InspectorText.string("validity.broken", "Evidence broken")
        case .suspectedInaccurate: InspectorText.string("validity.suspected", "Suspected inaccurate")
        case .unknown: InspectorText.string("validity.unknown", "Never verified")
        }
    }

    static func authority(_ authority: DSAuthority) -> String {
        switch authority {
        case .sourceOfTruth: InspectorText.string("authority.sourceOfTruth", "Source of truth")
        case .current: InspectorText.string("authority.current", "Current")
        case .proposal: InspectorText.string("authority.proposal", "Proposal")
        case .workingNotes: InspectorText.string("authority.workingNotes", "Working notes")
        case .historical: InspectorText.string("authority.historical", "Historical")
        case .superseded: InspectorText.string("authority.superseded", "Superseded")
        case .contested: InspectorText.string("authority.contested", "Contested")
        }
    }

    static func claim(_ state: DSClaimState) -> String {
        switch state {
        case .supported: InspectorText.string("claim.supported", "supported")
        case .evidenceChanged: InspectorText.string("claim.evidenceChanged", "evidence changed")
        case .contradicted: InspectorText.string("claim.contradicted", "contradicted")
        case .unsupported: InspectorText.string("claim.unsupported", "unsupported")
        case .aiUnchecked: InspectorText.string("claim.aiUnchecked", "not checked yet")
        case .certaintyEscalation: InspectorText.string("claim.certaintyEscalation", "stated more firmly than sources")
        case .refuted: InspectorText.string("claim.refuted", "refuted")
        }
    }

    static func severity(_ severity: DSSeverity) -> String {
        switch severity {
        case .critical: InspectorText.string("severity.critical", "critical")
        case .high: InspectorText.string("severity.high", "high")
        case .medium: InspectorText.string("severity.medium", "medium")
        case .low: InspectorText.string("severity.low", "low")
        case .info: InspectorText.string("severity.info", "info")
        }
    }

    static func basis(_ basis: DSBasis) -> String {
        switch basis {
        case .observed: InspectorText.string("basis.observed", "Observed")
        case .inferred: InspectorText.string("basis.inferred", "Inferred")
        case .hypothesis: InspectorText.string("basis.hypothesis", "Hypothesis")
        case .judged: InspectorText.string("basis.judged", "Judged by you")
        case .attested: ReaderWording.current().basisAttested
        }
    }

    static func kind(_ kind: ConnectionKind) -> String {
        switch kind {
        case .link: InspectorText.string("kind.link", "Links")
        case .mention: InspectorText.string("kind.mention", "Mentions")
        case .supersedes: InspectorText.string("kind.supersedes", "Supersedes")
        case .duplicate: InspectorText.string("kind.duplicate", "Duplicates")
        case .sameSubsystem: InspectorText.string("kind.sameSubsystem", "Same subsystem")
        case .implements: InspectorText.string("kind.implements", "Implements")
        case .decision: InspectorText.string("kind.decision", "Decisions")
        case .related: InspectorText.string("kind.related", "Related")
        default: InspectorText.string("kind.other", "Other links")
        }
    }

    static func direction(_ direction: EdgeDirection) -> String {
        direction == .in
            ? InspectorText.string("direction.in", "Linked from")
            : InspectorText.string("direction.out", "Links to")
    }

    static func tier(_ tier: RelationshipTier) -> String {
        switch tier {
        case .direct: InspectorText.string("tier.direct", "written in the text")
        case .structural: InspectorText.string("tier.structural", "from the project's layout")
        case .semantic: InspectorText.string("tier.semantic", "by similar meaning")
        default: InspectorText.string("tier.other", "other")
        }
    }

    static func dependency(_ kind: DependencyKind) -> String {
        switch kind {
        case .file: InspectorText.string("dependency.file", "file")
        case .symbol: InspectorText.string("dependency.symbol", "symbol")
        case .literal: InspectorText.string("dependency.literal", "literal")
        default: InspectorText.string("dependency.other", "dependency")
        }
    }

    static func change(_ change: CommitChange) -> String? {
        switch change {
        case .added: InspectorText.string("change.added", "Added")
        case .renamed: InspectorText.string("change.renamed", "Renamed")
        case .deleted: InspectorText.string("change.deleted", "Deleted")
        default: nil
        }
    }

    static func actor(_ actor: ActorInfo) -> String {
        if actor.isYou == true {
            return InspectorText.string("actor.you", "you")
        }
        return actor.name
    }
}

extension RelationshipTier {
    /// Tiers map 1:1 to bases (APP_DESIGN 4.1.1): direct is observed, structural inferred, semantic hypothesis.
    var presentationBasis: DSBasis {
        switch self {
        case .direct: .observed
        case .structural: .inferred
        case .semantic: .hypothesis
        default: .hypothesis
        }
    }
}

extension ActorInfo {
    /// Agents get the agent glyph, everything else the person glyph.
    var glyph: DS.Symbol.Provenance { kind == .agent ? .agent : .human }
    var glyphWord: String {
        kind == .agent ? ReaderWording.current().actorAgent : InspectorText.string("actor.human", "Person")
    }
}

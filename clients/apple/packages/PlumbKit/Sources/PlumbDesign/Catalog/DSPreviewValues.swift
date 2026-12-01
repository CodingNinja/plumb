import Foundation

/// The fixed values the catalog (and the panel snapshots) are fed from: one instant, so nothing depends on the day.
enum DSPreviewValues {
    /// 2026-10-23T09:00:00Z, fixtures-demo's `as_of`.
    static let now = Date(timeIntervalSince1970: 1_792_746_000)

    static let hypothesis = HypothesisSource(model: "apple-fm-3b", promptVersion: 2, date: now.addingTimeInterval(-86400))

    /// §5.7.4's mock: 100 − 22 − 15 − 3 − 2.5 − 0.9 = 56.6 → 57, with the unscored AI signal listed last.
    static let drifting = FreshnessPopoverModel(
        band: .drifting,
        explanation: "Freshness measures how much the code around this document moved since it was last verified or written.",
        ageText: "modified 3 weeks ago",
        validity: .evidenceBroken,
        validityText: "Evidence broken · 1 referenced symbol is missing (last verified a83f21d · 13 Nov)",
        contributions: [
            FreshnessContribution(id: "drift", kind: .drift, points: -22, text: "8 of 11 dependencies changed (weighted drift 0.55)"),
            FreshnessContribution(id: "symbol", kind: .missingSymbol, points: -15, text: "1 referenced symbol no longer exists"),
            FreshnessContribution(id: "link", kind: .brokenLink, points: -3, text: "1 broken internal link"),
            FreshnessContribution(id: "sections", kind: .changedSections, points: -2.5, text: "PROTOCOL_REFERENCE.md changed 40% of its sections"),
            FreshnessContribution(id: "age", kind: .age, points: -0.9, text: "21 days since last change (architecture, h = 180 d)"),
            FreshnessContribution(id: "ai", kind: .aiSignal, points: 0, text: "model suspects an outdated section"),
        ],
        monitoring: FreshnessMonitoring(text: "updated after 8 of 10 past changes to Engine Trim", band: .drifting),
        reportedScore: 57
    )

    static let fresh = FreshnessPopoverModel(
        band: .fresh,
        explanation: "Freshness measures how much the code around this document moved since it was last verified or written.",
        ageText: "modified 2 days ago",
        validity: .verifiedCurrent,
        validityText: "Verified 2 Nov · a83f21d",
        contributions: [
            FreshnessContribution(id: "drift", kind: .drift, points: -4, text: "1 of 11 dependencies changed (weighted drift 0.09)"),
            FreshnessContribution(id: "age", kind: .age, points: -0.2, text: "2 days since last change (architecture, h = 180 d)"),
        ],
        reportedScore: 96
    )

    static let neverVerified = FreshnessPopoverModel(
        band: .unknown,
        explanation: "Freshness measures how much the code around this document moved since it was last verified or written.",
        ageText: "modified 5 months ago",
        validity: .unknown,
        validityText: "No verification on record",
        contributions: [FreshnessContribution(id: "age", kind: .age, points: 0, text: "no dependencies to measure (guide, h = 90 d)")]
    )

    static let documentRows: [DocumentRowModel] = [
        DocumentRowModel(
            title: "Event ingestion architecture", path: "docs/architecture/ingestion.md", intentTitle: "Architecture", family: .reference,
            symbol: .architecture,
            authority: .sourceOfTruth, freshness: .drifting, findingCount: 2, topSeverity: .high, modified: now.addingTimeInterval(-21 * 86400)
        ),
        DocumentRowModel(
            title: "Release checklist", path: "docs/guides/release.md", intentTitle: "Guide", family: .guide, symbol: .guideSetup,
            authority: .current, authorityInferred: true, freshness: .fresh, modified: now.addingTimeInterval(-2 * 86400), isUncommitted: true, isUnread: true
        ),
        DocumentRowModel(
            title: "ADR-7 Per-document ordering", path: "docs/decisions/0007.md", intentTitle: "Decision", family: .decision, symbol: .decision,
            authority: .superseded, freshness: .exempt, modified: now.addingTimeInterval(-200 * 86400), otherBranch: "feature/ordering"
        ),
    ]

    static let knowledgeCard = KnowledgeCardModel(
        title: "Event ingestion architecture",
        summary: "How the daemon ingests repository events, orders them per document and fans them out to the reader, the map and the findings engine.",
        summarySource: hypothesis, intentTitle: "Architecture", family: .reference, symbol: .architecture,
        freshness: .drifting, validity: .evidenceBroken, authority: .sourceOfTruth,
        relationships: ["Implements 3", "Superseded by ADR-12"], meta: "Updated 3 w · 2 findings"
    )

    static func finding(
        severity: DSSeverity = .high,
        state: FindingCardState = .confirmed,
        hypothesis: HypothesisSource? = nil
    ) -> FindingCardModel {
        FindingCardModel(
            severity: severity, state: state,
            title: "Broken anchor in the ingestion guide",
            description: "The heading this link points at no longer exists.",
            evidence: [FindingEvidence(.file, "docs/guide.md:42"), FindingEvidence(.anchor, "#event-order", changedSinceVerification: true)],
            snippet: FindingSnippet(
                firstLineNumber: 41, lines: ["Events are ordered per document.", "See [ordering](#event-order) for the rules."],
                span: .init(line: 1, characters: 4 ..< 28)
            ),
            detectedAt: now.addingTimeInterval(-2 * 3600), hypothesis: hypothesis
        )
    }
}

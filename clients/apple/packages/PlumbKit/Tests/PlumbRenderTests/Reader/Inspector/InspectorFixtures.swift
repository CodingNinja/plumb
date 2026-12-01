import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport

/// Hand-built wire values for the inspector's tests and snapshots: fixed dates, fixed ids, nothing from the clock.
enum InspectorFixtures {
    static let now = DSSnapshotEnvironment.now
    static func ago(days: Double) -> Date {
        now.addingTimeInterval(-days * 86400)
    }

    static var format: InspectorFormat {
        InspectorFormat(now: now, locale: DSSnapshotEnvironment.locale, timeZone: DSSnapshotEnvironment.timeZone)
    }

    static let you = ActorInfo(kind: .human, name: "David", isYou: true)
    static let agent = ActorInfo(kind: .agent, name: "Claude Code")
    static let meta = ResultMeta(snapshotID: "s1", generation: 1, indexedAt: ago(days: 0.1), stale: false)

    static func ref(_ uid: String, _ path: String, title: String? = nil) -> DocRef {
        DocRef(docUID: uid, path: path, title: title)
    }

    static func evid(_ label: String, document: Bool = false, basis: Basis = .observed, changed: Bool? = nil) -> EvidenceRef {
        document
            ? EvidenceRef(kind: .document, label: label, basis: basis, changedSinceVerified: changed)
            : EvidenceRef(kind: .file, label: label, basis: basis, changedSinceVerified: changed)
    }

    /// A document with every About section: drifting, broken evidence, contested-free source of truth, 27 of 30 claims.
    static var richDetail: DocumentDetail {
        let freshness = FreshnessInfo(
            band: .drifting,
            topReason: "8 of 11 dependencies changed since 13 Nov",
            score: FreshnessScore(value: 57, raw: 56.6, rule: "freshness@1"),
            contributions: [
                FreshnessContribution(signal: .churn, points: -22, detail: "8 of 11 dependencies changed (weighted drift 0.55)", evidence: []),
                FreshnessContribution(signal: .missing, points: -15, detail: "1 referenced symbol no longer exists", evidence: []),
                FreshnessContribution(signal: .links, points: -3, detail: "1 broken internal link", evidence: []),
                FreshnessContribution(signal: .related, points: -2.5, detail: "PROTOCOL_REFERENCE.md changed 40% of its sections", evidence: []),
                FreshnessContribution(signal: .age, points: -0.9, detail: "21 days since last change (architecture, h = 180 d)", evidence: []),
            ],
            unscored: [UnscoredSignal(
                text: "model suspects an outdated section",
                hypothesis: HypothesisLine(
                    text: "Describes polling; code is event-driven", model: "apple-fm-3b", promptVersion: "2", inputHash: "ab12", generatedAt: ago(days: 1),
                    evidence: [evid("src/trim/trim_controller.cpp")]
                )
            )],
            notConsidered: [],
            monitoring: MonitoringLine(sentence: "updated after 8 of 10 past changes to Engine Trim", basis: .inferred)
        )
        let validity = ValidityInfo(
            state: .evidenceBroken, basis: .observed,
            verified: VerificationStamp(commit: "a83f21d9c0", verifiedAt: ago(days: 12), by: you),
            reason: "1 referenced symbol is missing", diverged: 2
        )
        let authority = AuthorityInfo(
            label: .sourceOfTruth, basis: .observed, contested: false,
            why: [
                EvidenceLine(basis: .observed, text: "declared in frontmatter", weight: 30, evidence: []),
                EvidenceLine(basis: .inferred, text: "linked from README.md and CLAUDE.md", weight: 15, evidence: []),
            ]
        )
        return DocumentDetail(
            docUID: "d_trim", path: "docs/engine/TRIM_CONTROL.md", scope: Scope(repoID: "r_1", kind: .default), contentOid: "oid1",
            header: DocumentHeader(
                title: "Trim Control",
                intent: IntentInfo(intent: .architecture, family: .reference, basis: .observed, source: .frontmatter, confidence: 1),
                authority: authority,
                lifecycle: LifecycleInfo(lifecycle: .active, basis: .observed),
                words: 3120, readingMinutes: 12, tags: ["trim", "can"], frontmatterCount: 6
            ),
            clocks: DocumentClocks(
                age: AgeClock(changedAt: ago(days: 21), changedCommit: "9f0e2b1aa7", createdAt: ago(days: 200)),
                freshness: freshness, validity: validity
            ),
            banners: [],
            provenance: DocumentProvenance(
                createdBy: agent, createdCommit: "4b1e0c2d77", createdAt: ago(days: 200),
                informedBy: [ref("d_cal", "docs/engine/TRIM_CAL.md", title: "Trim calibration"), ref("d_can", "docs/can/PROTOCOL.md", title: "CAN protocol")],
                recordsDecisions: [DecisionRef(decisionID: "dec_7", title: "ADR-7 Per-document ordering")],
                verified: VerificationStamp(commit: "a83f21d9c0", verifiedAt: ago(days: 12), by: you),
                supersedes: [ref("d_old", "docs/engine/TRIM_V1.md", title: "Trim control v1")],
                supersededBy: nil
            ),
            tabCounts: TabCounts(links: 14, history: 9, findings: 2, lock: 7, claims: 30, claimsSupported: 27, implementation: 5),
            sizeBytes: 12000, modeLimit: .full, empty: false, meta: meta
        )
    }

    /// A new, uncommitted note: nothing but a title and an authority-free header.
    static var bareDetail: DocumentDetail {
        var detail = richDetail
        detail.header.authority = AuthorityInfo(label: .current, basis: .inferred, contested: false, why: [])
        detail.clocks = DocumentClocks(
            age: AgeClock(),
            freshness: FreshnessInfo(band: .unknown, contributions: [], unscored: [], notConsidered: []),
            validity: ValidityInfo(state: .unknown, basis: .observed, diverged: 0)
        )
        detail.provenance = DocumentProvenance(informedBy: [], recordsDecisions: [], supersedes: [])
        detail.tabCounts = TabCounts(links: 0, history: 0, findings: 0, lock: 0, claims: 0, claimsSupported: 0, implementation: 0)
        return detail
    }

    static var overlays: [RenderOverlay] {
        var list: [RenderOverlay] = []
        let states: [(DSClaimState, Int)] = [(.supported, 24), (.evidenceChanged, 3), (.unsupported, 2), (.aiUnchecked, 1)]
        var offset = 0
        for (state, count) in states {
            for index in 0 ..< count {
                list.append(RenderOverlay(id: "c-\(state.rawValue)-\(index)", state: .claim(state), sourceRange: offset ..< offset + 4, basis: .observed))
                offset += 5
            }
        }
        list.append(RenderOverlay(id: "f-1", state: .finding(.high), sourceRange: 900 ..< 910, basis: .observed))
        list.append(RenderOverlay(id: "f-2", state: .finding(.low), sourceRange: 920 ..< 930, basis: .inferred))
        return list
    }

    static var connections: [Connection] {
        [
            Connection(
                direction: .out, kind: .link, tier: .direct, basis: .observed, targetKind: .document,
                doc: ref("d_cal", "docs/engine/TRIM_CAL.md", title: "Trim calibration"), status: .ok
            ),
            Connection(
                direction: .out, kind: .link, tier: .direct, basis: .observed, targetKind: .document,
                doc: ref("d_gone", "docs/engine/TRIM_GONE.md"), status: .missingFile
            ),
            Connection(direction: .out, kind: .implements, tier: .direct, basis: .observed, targetKind: .file, path: "src/trim/trim_controller.cpp"),
            Connection(
                direction: .out, kind: .implements, tier: .structural, basis: .inferred, targetKind: .symbol,
                path: "src/trim/trim_controller.cpp", symbol: "TrimController::tick"
            ),
            Connection(
                direction: .out, kind: .related, tier: .semantic, basis: .hypothesis, targetKind: .document,
                doc: ref("d_gw", "docs/engine/GATEWAY.md", title: "Gateway")
            ),
            Connection(
                direction: .out,
                kind: .mention,
                tier: .direct,
                basis: .observed,
                targetKind: .url,
                url: "https://example.com/can-spec",
                label: "CAN spec"
            ),
            Connection(
                direction: .in, kind: .link, tier: .direct, basis: .observed, targetKind: .document,
                doc: ref("d_readme", "README.md", title: "Plumb README"), status: .ok
            ),
            Connection(
                direction: .in, kind: .sameSubsystem, tier: .structural, basis: .inferred, targetKind: .document,
                doc: ref("d_hel", "docs/engine/HELM.md", title: "Helm view")
            ),
        ]
    }

    static func commits() -> [InspectorHistoryRow] {
        let list = [
            HistoryCommit(
                commit: "9f0e2b1aa7", short: "9f0e2b1", at: ago(days: 21), actor: agent, agent: "Claude Code",
                summary: "Make the broadcast rate configurable", change: .modified, linesAdded: 14, linesRemoved: 3
            ),
            HistoryCommit(
                commit: "a83f21d9c0", short: "a83f21d", at: ago(days: 40), actor: you, summary: "Describe the position frame",
                change: .modified, linesAdded: 42, linesRemoved: 9
            ),
            HistoryCommit(
                commit: "4b1e0c2d77", short: "4b1e0c2", at: ago(days: 200), actor: agent, agent: "Claude Code", summary: "Add trim control overview",
                change: .added, linesAdded: 310, linesRemoved: 0
            ),
        ]
        return list.map { InspectorHistoryRow($0, currentCommit: "9f0e2b1aa7", format: format) }
    }

    static func findingRow(
        _ id: String, _ title: String, severity: Severity = .high, state: FindingState = .confirmed, basis: Basis = .observed,
        evidence: [EvidenceRef]? = nil
    ) -> FindingRow {
        FindingRow(
            findingID: id, ruleID: "integrity.broken_anchor", ruleVersion: 1, category: .integrity, severity: severity, state: state,
            basis: basis, title: title,
            strongestEvidence: EvidenceLine(
                basis: basis, text: "The heading this link points at no longer exists.",
                evidence: evidence ?? [evid("docs/guide.md:42"), evid("#persist", document: true, changed: true)],
                derivation: basis == .hypothesis
                    ? Derivation(basis: .hypothesis, model: "apple-fm-3b", promptVersion: "2", generatedAt: ago(days: 1), inputs: [])
                    : nil
            ),
            detectedAt: ago(days: 0.1), evidenceChanged: false
        )
    }

    static var findings: [FindingRow] {
        [
            findingRow("f1", "Broken anchor in the calibration link", severity: .high),
            findingRow("f2", "Describes polling; code is event-driven", severity: .medium, state: .suspected, basis: .hypothesis),
            findingRow("f3", "Plan appears complete", severity: .low, state: .dismissed, basis: .inferred),
        ]
    }

    static var lockInfo: VerificationInfo {
        VerificationInfo(
            docUID: "d_trim",
            lockfile: Lockfile(
                commit: "a83f21d9c0", verifiedAt: ago(days: 12), by: you, note: "Checked against the bench capture",
                entries: [
                    LockEntry(
                        dependencyID: "l1",
                        kind: .file,
                        label: "src/trim/trim_controller.cpp",
                        path: "src/trim/trim_controller.cpp",
                        hash: "7f82a1c9e0",
                        tier: .direct,
                        diverged: false
                    ),
                    LockEntry(
                        dependencyID: "l2", kind: .symbol, label: "TrimController::tick()", path: "src/trim/trim_controller.cpp",
                        symbol: "TrimController::tick",
                        signatureHash: "2a90b4d1", bodyHash: "91de77aa", tier: .direct, diverged: true, currentHash: "c3a1f0e2"
                    ),
                    LockEntry(
                        dependencyID: "l3",
                        kind: .literal,
                        label: "\"0x1F201\" in src/trim/trim_broadcast.cpp",
                        literal: "0x1F201",
                        hash: "5d11e8b0",
                        tier: .direct,
                        diverged: false
                    ),
                    LockEntry(
                        dependencyID: "l4",
                        kind: .file,
                        label: "src/helm/helm_trim_view.swift",
                        path: "src/helm/helm_trim_view.swift",
                        hash: "09ab34cd",
                        tier: .structural,
                        diverged: false
                    ),
                ]
            ),
            proposal: VerifyProposal(headCommit: "9f0e2b1aa7", dependencies: [], warnings: []),
            validity: richDetail.clocks.validity,
            meta: meta
        )
    }
}

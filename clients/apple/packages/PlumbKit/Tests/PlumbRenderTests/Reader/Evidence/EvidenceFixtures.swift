import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport

/// Claims built by hand for the model and the snapshots, one per state, in the shapes claims.get sends.
enum EvidenceFixtures {
    static let formatting = ReaderFormatting(
        locale: DSSnapshotEnvironment.locale, timeZone: DSSnapshotEnvironment.timeZone, now: DSSnapshotEnvironment.now
    )
    static let range = SourceRange(startLine: 1, startColumn: 1, endLine: 1, endColumn: 1, startOffset: 0, endOffset: 0)
    static let meta = ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 1_792_746_000), stale: false)
    static let you = ActorInfo(kind: .human, name: "Mara", isYou: true)
    static let verifiedAt = Date(timeIntervalSince1970: 1_792_000_000)

    static let allActions = ClaimAction.allKnown.map { ClaimActionMapping(action: $0, sets: judgment($0)) }

    private static func judgment(_ action: ClaimAction) -> FindingJudgment {
        switch action {
        case .stillTrue: .verifiedCorrect
        case .wrongNow: .confirmed
        default: .historical
        }
    }

    static let chips = [
        EvidenceRef(kind: .file, label: "trim_broadcast.cpp:42", basis: .observed, path: "src/trim_broadcast.cpp", lineStart: 42, changedSinceVerified: true),
        EvidenceRef(kind: .document, label: "capture_20261110.md", basis: .observed, path: "docs/capture_20261110.md"),
    ]

    static let facts = [
        ChangeFact(
            text: "trim_broadcast.cpp in 9f0e2b1 (yesterday):", basis: .observed,
            was: "kBroadcastHz = 10;", now: "kBroadcastHz = config.trimHz;"
        ),
    ]

    static let aiRead = HypothesisLine(
        text: "Rate is now configurable; default in engine_config.yaml is 20.", model: "plumb-local-1", promptVersion: "3",
        inputHash: "abc", generatedAt: Date(timeIntervalSince1970: 1_792_500_000), onDevice: true, evidence: []
    )

    static func claim(_ status: ClaimStatus, ai: Bool = false, hedge: String? = nil, label: EpistemicLabel? = nil) -> ClaimDetail {
        let refuted = status == .refuted
        let supported = status == .supported
        return ClaimDetail(
            claimID: "c_\(status.rawValue)", docUID: "d1", blockID: "b1", range: range,
            text: "Trim position broadcasts at 10 Hz on 0x1F201",
            status: status, strength: hedge == nil ? .asserted : .hedged, hedge: hedge,
            supportedBy: status == .unsupported || status == .aiUnchecked ? [] : chips,
            whatChanged: status == .evidenceChanged || status == .contradicted ? facts : [],
            changedHunks: [], aiRead: ai ? aiRead : nil,
            findingID: refuted || supported ? (supported ? "f1" : nil) : "f1",
            actions: refuted ? [] : allActions,
            refutationPrefill: RefutationPrefill(subject: "our trim", predicate: "broadcasts at", object: "10 hz"),
            refutation: refuted ? RefutationInfo(
                reason: "The loop runs at 20 Hz since the config change.", correctStatement: "Trim broadcasts at 20 Hz.",
                by: you, at: Date(timeIntervalSince1970: 1_792_600_000)
            ) : nil,
            epistemicLabel: label,
            lastVerified: status == .unsupported || status == .aiUnchecked ? nil : VerificationStamp(
                commit: "a83f21d9c0e4b7561234567890abcdef12345678", verifiedAt: verifiedAt, by: you
            ),
            meta: meta
        )
    }

    static let states: [ClaimStatus] = ClaimStatus.allKnown
}

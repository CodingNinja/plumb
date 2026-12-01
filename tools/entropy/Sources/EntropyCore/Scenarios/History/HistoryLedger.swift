import Foundation

enum HistoryError: Error, CustomStringConvertible {
    case missing(String)
    case notInBoundary(path: String, commit: String)

    var description: String {
        switch self {
        case let .missing(what): "history scenarios: \(what)"
        case let .notInBoundary(path, commit): "\(path) does not exist in the boundary commit \(commit)"
        }
    }
}

/// Builds the ledger seed of a rewrite scenario: exactly 20 judgments on one document, keyed to its pre-rewrite id.
enum HistoryLedger {
    static let judgmentCount = 20

    /// 18 finding states + 1 verification + 1 override.
    static let findingCount = judgmentCount - 2

    static let rules = [
        DocsCommon.Rule.brokenLink, DocsCommon.Rule.brokenAnchor, DocsCommon.Rule.caseMismatch,
        DocsCommon.Rule.linkToRenamed, DocsCommon.Rule.missingReference, DocsCommon.Rule.commandMismatch,
        DocsCommon.Rule.toolchainMismatch, DocsCommon.Rule.exactDuplicate, DocsCommon.Rule.nearDuplicate,
        DocsCommon.Rule.orphanNoInbound, DocsCommon.Rule.orphanUnreachable, DocsCommon.Rule.orphanIsland,
        DocsCommon.Rule.planProbablyCompleted, DocsCommon.Rule.neverFinalised, DocsCommon.Rule.competing,
        HistoryScenarios.Rule.docDivergence, "freshness.claim_age@1", "ownership.no_owner@1",
    ]

    struct Subject {
        var scenario: String
        /// Folder of the repository the ledger rows belong to.
        var repo: String
        var docID: String
        var path: String
        /// The document as judged, oldest first; later judgments use later versions, so the latest anchor is the last.
        var versions: [Data]
        var format: ObjectFormat
        /// The commit the verification was made at (on the pre-rewrite lineage).
        var verifiedCommit: String
        /// Unix seconds of the first judgment; the others follow one minute apart.
        var firstAt: Int64
    }

    static func seed(_ subject: Subject, seed: UInt64) throws -> LedgerSeed {
        guard !subject.versions.isEmpty else { throw HistoryError.missing("no document versions for \(subject.scenario)") }
        var result = LedgerSeed(scenario: subject.scenario, repo: subject.repo, seed: seed)
        let repoID = result.repository.id
        let states = FindingState.allCases

        func content(_ index: Int) -> Data {
            subject.versions[index * subject.versions.count / judgmentCount]
        }
        func at(_ index: Int) -> Int64 { subject.firstAt + Int64(index) * 60 }

        for index in 0 ..< judgmentCount {
            result.docAnchors.append(DocAnchorRow(repoID: repoID, docID: subject.docID, path: subject.path,
                                                  content: content(index), format: subject.format,
                                                  capturedAt: at(index)))
        }
        for index in 0 ..< findingCount {
            let rule = rules[index % rules.count]
            let state = states[index % states.count]
            let fingerprint = FindingStateRow.fingerprint(ruleID: rule, subjectKey: subject.docID,
                                                          evidenceKey: "\(subject.path)#\(index)")
            result.findingStates.append(FindingStateRow(
                repoID: repoID, fingerprint: fingerprint, docID: subject.docID, state: state,
                evidenceHash: Digest.sha256Hex("\(rule)|\(subject.path)|\(index)"), at: at(index),
                actorKind: .human, actorID: "mara", reason: "Reviewed \(rule) finding \(index + 1) on \(subject.path)",
                reopenOnChange: state != .intentionalException))
        }
        let latest = content(judgmentCount - 1)
        result.verifications.append(VerificationRow(
            id: DerivedUUID.make(seed: seed, label: "verification:" + subject.scenario), repoID: repoID,
            docID: subject.docID, verifiedCommitOID: subject.verifiedCommit,
            docContentOID: GitObject.blobOID(latest, format: subject.format), at: at(findingCount),
            note: "Read through against the code", actorID: "mara"))
        result.docOverrides.append(DocOverrideRow(
            repoID: repoID, docID: subject.docID, at: at(findingCount + 1), intent: "design_proposal",
            lifecycle: "active", authorityPin: "working_notes", note: "Working notes, not a reference",
            actorID: "mara"))
        precondition(result.judgmentCount == judgmentCount)
        return result
    }

    /// Writes the seed and records the matching `expected_aliases` row.
    static func finish(_ env: AssemblyEnvironment, subject: Subject, reason: AliasReason, aliasRepo: String,
                       details: [String: JSONValue]) throws {
        let seed = try seed(subject, seed: env.seed)
        try env.writeLedgerSeed(seed)
        let alias = ExpectedAlias(scenario: subject.scenario, repo: aliasRepo, fromId: subject.docID, reason: reason,
                                  method: .exact, judgments: judgmentCount,
                                  details: details.merging(["path": .string(subject.path),
                                                            "seed_repo": .string(subject.repo)]) { current, _ in current })
        env.record { $0.expectedAliases = ($0.expectedAliases ?? []) + [alias] }
    }
}

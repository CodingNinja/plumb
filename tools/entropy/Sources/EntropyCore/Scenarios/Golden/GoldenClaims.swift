import Foundation

/// Two docs give different rates for one CAN id; a ledger verification of one of them rests on a literal that a later
/// commit removes from the source.
enum ClaimValues {
    static let canID = "0x1F201"
    static let source = "Sources/CanDecoder/EngineSpeedFrame.swift"
    static let verifiedDoc = "docs/can/rates.md"
    static let otherDoc = "docs/bench/gateway-sampling.md"
    static let verifiedSentence = "The gateway samples CAN id 0x1F201 at 10 Hz."
    static let otherSentence = "The gateway samples CAN id 0x1F201 at 20 Hz."
    /// Masked normalised sentence the claim key is derived from (§9.1.1, §10.9): the hex literal becomes <hex>, the
    /// number of a number + unit becomes <num>, lower-cased, the closing full stop dropped (markdown/claims.maskSentence).
    static let maskedClaim = "the gateway samples can id <hex> at <num> hz"

    /// `claim_key = sha256(doc_uid + masked_normalised_text)` (§9.1.1), exactly as markdown/claims.Key computes it.
    static func claimKey(docID: String) -> String { Digest.sha256Hex(docID + maskedClaim) }

    static let sourceWithLiteral = """
    /// The frame that carries engine speed on the vehicle bus.
    enum EngineSpeedFrame {
        static let frameID: UInt32 = 0x1F201

        /// Whether a decoded frame carries engine speed.
        static func matches(_ id: UInt32) -> Bool { id == frameID }
    }

    """

    static let sourceWithoutLiteral = """
    /// The frame that carries engine speed on the vehicle bus.
    enum EngineSpeedFrame {
        static let frameID: UInt32 = FrameCatalog.engineSpeed

        /// Whether a decoded frame carries engine speed.
        static func matches(_ id: UInt32) -> Bool { id == frameID }
    }

    """

    static let verifiedDocText = """
    # CAN rates

    Reference rates for the frames the gateway forwards.

    ## Engine speed

    \(verifiedSentence)
    The decoder keeps the newest sample and drops the rest.

    """

    static let otherDocText = """
    # Gateway sampling notes

    Notes from the bench about the sampling schedule.

    ## Engine speed

    \(otherSentence)
    The bench rig replays the same frames from a capture.

    """
}

extension GoldenScenarios {
    static func claimValues(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        repo.commit(at: .slot(Golden.Slot.claims), Golden.meta(Golden.author, "Document the engine speed frame rate"))
        repo.write(ClaimValues.source, ClaimValues.sourceWithLiteral, at: .slot(Golden.Slot.claims))
        repo.write(ClaimValues.verifiedDoc, ClaimValues.verifiedDocText, at: .slot(Golden.Slot.claims))
        repo.write(ClaimValues.otherDoc, ClaimValues.otherDocText, at: .slot(Golden.Slot.claims))
        repo.commit(at: .slot(Golden.Slot.literalRemoved), Golden.meta(Golden.second, "Look up frame ids in the catalog"))
        repo.write(ClaimValues.source, ClaimValues.sourceWithoutLiteral, at: .slot(Golden.Slot.literalRemoved))

        repo.fragment(file: "README.md", key: "61-can-rates", order: 61, text: """
        ## CAN rates

        - [CAN rates](docs/can/rates.md)
        - [Gateway sampling notes](docs/bench/gateway-sampling.md)

        """, from: .slot(Golden.Slot.claims))
        for (path, text, sentence, value) in [
            (ClaimValues.verifiedDoc, ClaimValues.verifiedDocText, ClaimValues.verifiedSentence, "10 Hz"),
            (ClaimValues.otherDoc, ClaimValues.otherDocText, ClaimValues.otherSentence, "20 Hz"),
        ] {
            let other = path == ClaimValues.verifiedDoc ? ClaimValues.otherDoc : ClaimValues.verifiedDoc
            _ = try Golden.line(of: sentence, in: text, path: path)
            try context.expect(
                rule: Golden.Rule.claimValueConflict, path: path, line: .needle(sentence),
                severity: .medium, basis: .observed,
                details: Golden.object(["can_id": .string(ClaimValues.canID), "value": .string(value),
                                        "conflicts_with": .string(other)]))
        }
        try context.expect(
            rule: Golden.Rule.claimLostEvidence, path: ClaimValues.verifiedDoc,
            line: .needle(ClaimValues.verifiedSentence), severity: .high, basis: .observed,
            details: Golden.object([
                "literal": .string(ClaimValues.canID), "lost_in": .string(ClaimValues.source),
                "ledger_seed": .string("ledger-seed/claimValues.json"), "state_before": .string("verified"),
                "state_after": .string("contradicted"),
            ]))

        context.afterImport { env in
            let assembly = try env.primaryRepo()
            let repoID = env.repositoryID(assembly.name)
            let docCommit = try assembly.oid(at: .slot(Golden.Slot.claims))
            let verifiedCommit = try assembly.oid(at: .slot(Golden.Slot.verification))
            let verifiedAt = try assembly.date(at: .slot(Golden.Slot.verification)) + 600
            let docID = DocID.committed(originCommitOID: docCommit, originPath: ClaimValues.verifiedDoc)
            let docData = Data(ClaimValues.verifiedDocText.utf8)
            let sourceData = Data(ClaimValues.sourceWithLiteral.utf8)
            var ledger = LedgerSeed(scenario: "claimValues", repo: assembly.name, seed: env.seed)
            ledger.docAnchors.append(DocAnchorRow(repoID: repoID, docID: docID, path: ClaimValues.verifiedDoc,
                                                  content: docData, format: assembly.objectFormat, capturedAt: verifiedAt))
            let verificationID = DerivedUUID.make(seed: env.seed, label: "verification:can-rates")
            ledger.verifications.append(VerificationRow(
                id: verificationID, repoID: repoID, docID: docID, verifiedCommitOID: verifiedCommit,
                docContentOID: GitObject.blobOID(docData, format: assembly.objectFormat), at: verifiedAt,
                claimKey: ClaimValues.claimKey(docID: docID),
                note: "Checked the rate against the decoder source."))
            ledger.verificationDependencies.append(VerificationDependencyRow(
                verificationID: verificationID, ordinal: 0, depKind: "literal", tier: "direct",
                path: ClaimValues.source, literal: ClaimValues.canID,
                contentOID: GitObject.blobOID(sourceData, format: assembly.objectFormat)))
            try env.writeLedgerSeed(ledger)
        }
    }
}

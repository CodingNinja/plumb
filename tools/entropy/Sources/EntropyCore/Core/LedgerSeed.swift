import Foundation

/// Document ids exactly as PlumbCore.DocUID computes them (APP_DESIGN §9.1.1).
public enum DocID {
    /// `d_` + base32(sha256(origin_commit_oid ":" origin_path))[0..<20], origin on main's first-parent history.
    public static func committed(originCommitOID: String, originPath: String) -> String {
        "d_" + digest("\(originCommitOID):\(originPath)")
    }

    /// `b_` for a doc present only on a non-default snapshot: hash(repo_id, path, first commit on that branch).
    public static func branchOnly(repoID: String, path: String, firstCommitOID: String) -> String {
        "b_" + digest("\(repoID):\(path):\(firstCommitOID)")
    }

    /// `p_` for an uncommitted doc: hash(repo_id, path, first_seen in Unix milliseconds).
    public static func provisional(repoID: String, path: String, firstSeenMillis: Int64) -> String {
        "p_" + digest("\(repoID):\(path):\(firstSeenMillis)")
    }

    private static func digest(_ text: String) -> String {
        String(Base32.encode(Digest.sha256(Data(text.utf8))).prefix(20))
    }
}

/// Deterministic UUID-shaped ids (RFC 9562 version 8 layout) derived from the seed and a label.
public enum DerivedUUID {
    public static func make(seed: UInt64, label: String) -> String {
        var bytes = [UInt8](Digest.sha256(Data("entropy:\(seed):\(label)".utf8)).prefix(16))
        bytes[6] = (bytes[6] & 0x0F) | 0x80
        bytes[8] = (bytes[8] & 0x3F) | 0x80
        let hex = Digest.hex(bytes)
        let parts = [0 ..< 8, 8 ..< 12, 12 ..< 16, 16 ..< 20, 20 ..< 32].map { range in
            String(hex.dropFirst(range.lowerBound).prefix(range.count))
        }
        return parts.joined(separator: "-")
    }

    /// The ledger `repositories.id` of a generated repository.
    public static func repository(seed: UInt64, repo: String) -> String {
        make(seed: seed, label: "repository:" + repo)
    }
}

/// Text normalisation and similarity signatures used by ledger anchors (§9.1.2, §10.8 duplicates row).
/// The exact mixer choice is recorded in decisions/m1-01-minhash-mixers.md.
public enum DocSignature {
    /// Body minus a leading YAML frontmatter block, whitespace runs collapsed to one space, trimmed.
    public static func normalizedText(_ text: String) -> String {
        var body = text
        if body.hasPrefix("---\n") || body.hasPrefix("---\r\n") {
            let lines = body.components(separatedBy: "\n")
            if let end = lines.dropFirst().firstIndex(where: { $0.trimmingCharacters(in: .whitespaces) == "---" }) {
                body = lines[(end + 1)...].joined(separator: "\n")
            }
        }
        return body.split(whereSeparator: { $0.isWhitespace }).joined(separator: " ")
    }

    public static func normalizedSHA256(_ data: Data) -> String {
        Digest.sha256Hex(normalizedText(String(decoding: data, as: UTF8.self)))
    }

    /// 5-word shingles: lowercased, punctuation stripped (letters and digits kept). Fewer than 5 words → one shingle.
    public static func shingles(_ text: String, width: Int = 5) -> [String] {
        let words = text.lowercased().unicodeScalars
            .map { CharacterSet.alphanumerics.contains($0) ? Character($0) : " " }
            .split(separator: " ").map { String($0) }
        if words.isEmpty { return [] }
        if words.count < width { return [words.joined(separator: " ")] }
        return (0 ... words.count - width).map { words[$0 ..< $0 + width].joined(separator: " ") }
    }

    /// Exact Jaccard and containment (|A∩B| / |A|) over shingle sets.
    public static func jaccard(_ a: String, _ b: String) -> (jaccard: Double, containmentOfA: Double) {
        let left = Set(shingles(a))
        let right = Set(shingles(b))
        let intersection = Double(left.intersection(right).count)
        let union = Double(left.union(right).count)
        return (union == 0 ? 0 : intersection / union, left.isEmpty ? 0 : intersection / Double(left.count))
    }

    /// MinHash-128: base hash FNV-1a 64 of the shingle; mixer i = SplitMix64.mix(base ^ key_i), keys from a
    /// SplitMix64 stream seeded with 0x504C_554D_4248 ("PLUMBH").
    public static func minHash(_ text: String, count: Int = 128) -> [UInt64] {
        var keyStream = SplitMix64(seed: 0x504C_554D_4248)
        let keys = (0 ..< count).map { _ in keyStream.next() }
        var signature = [UInt64](repeating: .max, count: count)
        for shingle in shingles(text) {
            let base = FNV1a.hash64(shingle)
            for index in 0 ..< count {
                signature[index] = min(signature[index], SplitMix64.mix(base ^ keys[index]))
            }
        }
        return signature
    }

    /// The ledger's 16 × UInt32 prefix: the high 32 bits of the first 16 MinHash values.
    public static func anchorSignature(_ text: String) -> [UInt32] {
        minHash(text, count: 16).map { UInt32($0 >> 32) }
    }
}

public enum ActorKind: String, Sendable, Codable {
    case human, companion, agent
}

/// `ledger.doc_anchors` (§9.4).
public struct DocAnchorRow: Codable, Sendable, Equatable {
    public var repoId: String
    public var docId: String
    public var path: String
    public var contentOid: String
    public var normalizedSha256: String
    public var minhashSig: [UInt32]
    public var capturedAt: Int64

    public init(repoID: String, docID: String, path: String, content: Data, format: ObjectFormat, capturedAt: Int64) {
        repoId = repoID
        docId = docID
        self.path = path
        contentOid = GitObject.blobOID(content, format: format)
        normalizedSha256 = DocSignature.normalizedSHA256(content)
        minhashSig = DocSignature.anchorSignature(DocSignature.normalizedText(String(decoding: content, as: UTF8.self)))
        self.capturedAt = capturedAt
    }
}

/// `ledger.doc_overrides`.
public struct DocOverrideRow: Codable, Sendable, Equatable {
    public var repoId: String
    public var docId: String
    public var intent: String?
    public var lifecycle: String?
    public var authorityPin: String?
    public var supersedesDocId: String?
    public var supersededByDocId: String?
    public var note: String?
    public var actorKind: ActorKind = .human
    public var actorId: String?
    public var at: Int64

    public init(repoID: String, docID: String, at: Int64, intent: String? = nil, lifecycle: String? = nil,
                authorityPin: String? = nil, note: String? = nil, actorID: String? = nil) {
        repoId = repoID
        docId = docID
        self.at = at
        self.intent = intent
        self.lifecycle = lifecycle
        self.authorityPin = authorityPin
        self.note = note
        actorId = actorID
    }
}

/// `ledger.finding_states`, plus `doc_id`: the anchored document the finding's subject is in.
public struct FindingStateRow: Codable, Sendable, Equatable {
    public var repoId: String
    public var fingerprint: String
    public var docId: String
    public var actorKind: ActorKind
    public var actorId: String?
    public var state: FindingState
    public var reason: String?
    public var evidenceHash: String
    public var reopenOnChange: Int
    public var attested: Int
    public var at: Int64

    public init(repoID: String, fingerprint: String, docID: String, state: FindingState, evidenceHash: String,
                at: Int64, actorKind: ActorKind = .human, actorID: String? = nil, reason: String? = nil,
                reopenOnChange: Bool = true) {
        repoId = repoID
        self.fingerprint = fingerprint
        docId = docID
        self.actorKind = actorKind
        actorId = actorID
        self.state = state
        self.reason = reason
        self.evidenceHash = evidenceHash
        self.reopenOnChange = reopenOnChange ? 1 : 0
        attested = actorKind == .agent ? 1 : 0
        self.at = at
    }

    /// `fingerprint = sha256(rule_id + subject_key + evidence_key)` (§9.1.1), hex.
    public static func fingerprint(ruleID: String, subjectKey: String, evidenceKey: String) -> String {
        Digest.sha256Hex(ruleID + subjectKey + evidenceKey)
    }
}

/// `ledger.verifications`.
public struct VerificationRow: Codable, Sendable, Equatable {
    public var id: String
    public var repoId: String
    public var docId: String
    public var claimKey: String?
    public var sectionAnchor: String?
    public var verifiedCommitOid: String
    public var docContentOid: String
    public var worktreeDirty: Int
    public var method: String
    public var basis: String
    public var actorKind: ActorKind
    public var actorId: String?
    public var note: String?
    public var at: Int64
    public var supersededBy: String?
    public var promotedFrom: String?

    /// A human review (`method human_review`, `basis judged`).
    public init(id: String, repoID: String, docID: String, verifiedCommitOID: String, docContentOID: String,
                at: Int64, claimKey: String? = nil, sectionAnchor: String? = nil, note: String? = nil,
                actorID: String? = nil) {
        self.id = id
        repoId = repoID
        docId = docID
        self.claimKey = claimKey
        self.sectionAnchor = sectionAnchor
        verifiedCommitOid = verifiedCommitOID
        docContentOid = docContentOID
        worktreeDirty = 0
        method = "human_review"
        basis = "judged"
        actorKind = .human
        actorId = actorID
        self.note = note
        self.at = at
    }
}

/// `ledger.verification_dependencies`.
public struct VerificationDependencyRow: Codable, Sendable, Equatable {
    public var verificationId: String
    public var ordinal: Int
    public var depKind: String
    public var path: String?
    public var symbolKey: String?
    public var literal: String?
    public var factKey: String?
    public var contentOid: String?
    public var symbolSignatureHash: String?
    public var symbolBodyHash: String?
    public var factValue: String?
    public var tier: String

    public init(verificationID: String, ordinal: Int, depKind: String, tier: String, path: String? = nil,
                literal: String? = nil, contentOID: String? = nil) {
        verificationId = verificationID
        self.ordinal = ordinal
        self.depKind = depKind
        self.tier = tier
        self.path = path
        self.literal = literal
        contentOid = contentOID
    }
}

/// `ledger.refutations`.
public struct RefutationRow: Codable, Sendable, Equatable {
    public var id: String
    public var repoId: String
    public var subjectText: String
    public var predicateText: String
    public var objectText: String
    public var patternKey: String
    public var subjectKey: String
    public var reason: String
    public var correctStatement: String?
    public var sourceClaimKey: String?
    public var sourceDocId: String?
    public var origin: String
    public var actorKind: ActorKind = .human
    public var actorId: String?
    public var at: Int64
    public var revokedAt: Int64?

    /// `normSubject`/`normPredicate`/`normObject` must already be normalised per §10.19.
    public init(id: String, repoID: String, subject: String, predicate: String, object: String,
                normSubject: String, normPredicate: String, normObject: String, reason: String, origin: String,
                at: Int64, correctStatement: String? = nil, sourceDocID: String? = nil) {
        self.id = id
        repoId = repoID
        subjectText = subject
        predicateText = predicate
        objectText = object
        patternKey = Self.patternKey(normSubject, normPredicate, normObject)
        subjectKey = Digest.sha256Hex(normSubject)
        self.reason = reason
        self.origin = origin
        self.at = at
        self.correctStatement = correctStatement
        sourceDocId = sourceDocID
    }

    /// `sha256(norm(subject) ‖ 0x1F ‖ norm(predicate) ‖ 0x1F ‖ norm(object))` (§9.1.1), hex.
    public static func patternKey(_ subject: String, _ predicate: String, _ object: String) -> String {
        Digest.sha256Hex(subject + "\u{1F}" + predicate + "\u{1F}" + object)
    }
}

public struct LedgerRepository: Codable, Sendable, Equatable {
    public var id: String
    public var displayName: String
}

/// `<out>/ledger-seed/<scenario>.json`: rows a test inserts into a fresh ledger before indexing.
public struct LedgerSeed: Codable, Sendable, Equatable {
    public var generatorVersion = Generator.version
    public var scenario: String
    /// Folder under <out> of the repository the rows belong to.
    public var repo: String
    public var repository: LedgerRepository
    public var docAnchors: [DocAnchorRow] = []
    public var docOverrides: [DocOverrideRow] = []
    public var findingStates: [FindingStateRow] = []
    public var verifications: [VerificationRow] = []
    public var verificationDependencies: [VerificationDependencyRow] = []
    public var refutations: [RefutationRow] = []

    public init(scenario: String, repo: String, seed: UInt64, displayName: String? = nil) {
        self.scenario = scenario
        self.repo = repo
        repository = LedgerRepository(id: DerivedUUID.repository(seed: seed, repo: repo),
                                      displayName: displayName ?? repo)
    }

    /// Judgments = finding states + verifications + overrides + refutations.
    public var judgmentCount: Int {
        findingStates.count + verifications.count + docOverrides.count + refutations.count
    }
}

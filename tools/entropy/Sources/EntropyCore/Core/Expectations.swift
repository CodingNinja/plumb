import Foundation

public enum Severity: String, Sendable, Codable, CaseIterable {
    case info, low, medium, high, critical
}

/// Mirrors PlumbCore.Basis (APP_DESIGN §9.2).
public enum Basis: String, Sendable, Codable, CaseIterable {
    case observed, inferred, hypothesis, judged, attested
}

public enum FindingState: String, Sendable, Codable, CaseIterable {
    case confirmed, suspected, historical
    case intentionalException = "intentional_exception"
    case dismissed
    case verifiedCorrect = "verified_correct"

    /// §10.12: confirmed for observed findings, suspected otherwise.
    public static func defaultState(for basis: Basis) -> FindingState {
        basis == .observed ? .confirmed : .suspected
    }
}

/// Which view of a repository an expectation is about. Encoded as nil (HEAD of the default branch),
/// "branch:<name>", "worktree:<folder>" or "disk" (the bytes on disk under <out>/<repo>).
public enum Snapshot: Sendable, Equatable {
    case head
    case branch(String)
    case worktree(String)
    case disk

    var encoded: String? {
        switch self {
        case .head: nil
        case let .branch(name): "branch:" + name
        case let .worktree(folder): "worktree:" + folder
        case .disk: "disk"
        }
    }
}

/// How an expectation's line is found. Lines are always resolved from the assembled files, never hand-counted.
public enum LineTarget: Sendable {
    /// The 1-based line of the only line containing this text.
    case needle(String)
    /// The only occurrence of these raw bytes: also records `byte_offset` (edge encodings).
    case bytes(Data)
    /// A finding about the whole document: line 0 (decisions/m1-01-document-level-line.md).
    case document
}

public struct ExpectedFinding: Codable, Sendable, Equatable {
    public var scenario: String
    public var rule: String
    /// Folder under <out> holding the repository.
    public var repo: String
    public var path: String
    public var line: Int
    public var severity: Severity
    public var basis: Basis
    public var defaultState: FindingState
    public var snapshot: String?
    /// The text the line was resolved from (audited by m1-09: the line must contain it).
    public var needle: String?
    public var byteOffset: Int?
    public var details: [String: JSONValue]?
}

public struct ExpectedCluster: Codable, Sendable, Equatable {
    public var scenario: String
    public var repo: String
    public var kind: String
    public var members: [String]
    public var canonical: String?
    public var details: [String: JSONValue]?

    public init(scenario: String, repo: String, kind: String, members: [String], canonical: String? = nil,
                details: [String: JSONValue]? = nil) {
        self.scenario = scenario
        self.repo = repo
        self.kind = kind
        self.members = members
        self.canonical = canonical
        self.details = details
    }
}

public struct ExpectedOption: Codable, Sendable, Equatable {
    public var title: String
    public var outcome: String

    public init(title: String, outcome: String) {
        self.title = title
        self.outcome = outcome
    }
}

public struct ExpectedDecision: Codable, Sendable, Equatable {
    public var scenario: String
    public var repo: String
    public var key: String
    public var status: String
    public var options: [ExpectedOption]?
    public var details: [String: JSONValue]?

    public init(scenario: String, repo: String, key: String, status: String, options: [ExpectedOption]? = nil,
                details: [String: JSONValue]? = nil) {
        self.scenario = scenario
        self.repo = repo
        self.key = key
        self.status = status
        self.options = options
        self.details = details
    }
}

/// The generic shape of the less structured sections (ideas, subsystems, sessions, docs, refusals, alignment,
/// belief trace): the scenario, an optional repo/path/key, and open `details`.
public struct ExpectedEntry: Codable, Sendable, Equatable {
    public var scenario: String
    public var repo: String?
    public var path: String?
    public var key: String?
    public var details: [String: JSONValue]

    public init(scenario: String, repo: String? = nil, path: String? = nil, key: String? = nil,
                details: [String: JSONValue] = [:]) {
        self.scenario = scenario
        self.repo = repo
        self.path = path
        self.key = key
        self.details = details
    }
}

public enum AliasReason: String, Sendable, Codable, CaseIterable {
    case provisionalCommitted = "provisional_committed"
    case squashMerge = "squash_merge"
    case rebase, unshallow
    case historyDeepened = "history_deepened"
    case historyRewrite = "history_rewrite"
    case userMergeLineage = "user_merge_lineage"
    case userSplitLineage = "user_split_lineage"
    case userReattach = "user_reattach"
}

public enum AliasMethod: String, Sendable, Codable, CaseIterable {
    case exact, path, lineage, user
}

public struct ExpectedAlias: Codable, Sendable, Equatable {
    public var scenario: String
    public var repo: String
    public var fromId: String
    public var reason: AliasReason
    public var method: AliasMethod
    public var judgments: Int
    public var details: [String: JSONValue]?

    public init(scenario: String, repo: String, fromId: String, reason: AliasReason, method: AliasMethod,
                judgments: Int, details: [String: JSONValue]? = nil) {
        self.scenario = scenario
        self.repo = repo
        self.fromId = fromId
        self.reason = reason
        self.method = method
        self.judgments = judgments
        self.details = details
    }
}

public struct ExpectedRefusal: Codable, Sendable, Equatable {
    public var scenario: String
    /// Path under <out>, e.g. refusals/01.txt.
    public var file: String
    public var sourceLabel: String
    public var basis: String
    public var containsSecret: Bool
    public var details: [String: JSONValue]?

    public init(scenario: String, file: String, sourceLabel: String, basis: String, containsSecret: Bool,
                details: [String: JSONValue]? = nil) {
        self.scenario = scenario
        self.file = file
        self.sourceLabel = sourceLabel
        self.basis = basis
        self.containsSecret = containsSecret
        self.details = details
    }
}

public struct NegativeExpectation: Codable, Sendable, Equatable {
    public var scenario: String
    public var rule: String
    public var note: String
    public var repo: String?
    public var path: String?

    public init(scenario: String, rule: String, note: String, repo: String? = nil, path: String? = nil) {
        self.scenario = scenario
        self.rule = rule
        self.note = note
        self.repo = repo
        self.path = path
    }
}

public struct ExpectedCount: Codable, Sendable, Equatable {
    public var scenario: String?
    public var repo: String
    /// e.g. "docs", "commits", "sources", "dirty_files".
    public var metric: String
    public var value: Int

    public init(scenario: String? = nil, repo: String, metric: String, value: Int) {
        self.scenario = scenario
        self.repo = repo
        self.metric = metric
        self.value = value
    }
}

/// `expectations.json` (generator_version 3). Every section exists from M1 on so no later task edits Core.
public struct Expectations: Codable, Sendable, Equatable {
    public var generatorVersion = Generator.version
    public var seed: UInt64
    public var profile: String
    /// ISO-8601 UTC instant the M4 FixedClock uses for this profile.
    public var asOf: String?
    public var expectedFindings: [ExpectedFinding] = []
    public var expectedClusters: [ExpectedCluster] = []
    public var expectedDecisions: [ExpectedDecision] = []
    public var expectedIdeas: [ExpectedEntry] = []
    public var expectedSubsystems: [ExpectedEntry] = []
    public var expectedSessions: [ExpectedEntry] = []
    public var negative: [NegativeExpectation] = []
    public var expectedDocs: [ExpectedEntry]?
    public var expectedRefusals: [ExpectedRefusal]?
    public var expectedAliases: [ExpectedAlias]?
    public var expectedAlignment: [ExpectedEntry]?
    public var expectedBeliefTrace: [ExpectedEntry]?
    public var expectedCounts: [ExpectedCount]?
}

public enum ExpectationError: Error, CustomStringConvertible {
    case needleNotFound(repo: String, path: String, snapshot: String, needle: String)
    case needleNotUnique(repo: String, path: String, snapshot: String, needle: String, lines: [Int])
    case unreadable(repo: String, path: String, snapshot: String)
    case noPrimaryRepo(scenario: String)

    public var description: String {
        switch self {
        case let .needleNotFound(repo, path, snapshot, needle): "\(repo)/\(path) [\(snapshot)]: no line contains \(needle.debugDescription)"
        case let .needleNotUnique(repo, path, snapshot, needle, lines): "\(repo)/\(path) [\(snapshot)]: \(needle.debugDescription) is on lines \(lines)"
        case let .unreadable(repo, path, snapshot): "\(repo)/\(path) [\(snapshot)]: file not found"
        case let .noPrimaryRepo(scenario): "\(scenario): the profile has no primary repository; pass repo:"
        }
    }
}

/// Collects expectations during a run. Findings are resolved after final assembly.
public final class ExpectationsBuilder {
    struct PendingFinding {
        var finding: ExpectedFinding
        var target: LineTarget
        var snapshot: Snapshot
    }

    public var expectations: Expectations
    var pending: [PendingFinding] = []

    init(seed: UInt64, profile: String, asOf: String?) {
        expectations = Expectations(seed: seed, profile: profile, asOf: asOf)
    }

    func addFinding(_ finding: ExpectedFinding, target: LineTarget, snapshot: Snapshot) {
        pending.append(PendingFinding(finding: finding, target: target, snapshot: snapshot))
    }

    /// Resolves every pending line against the generated files and sorts all sections canonically.
    func finalize(git: DeterministicGit) throws -> Expectations {
        var result = expectations
        for item in pending {
            var finding = item.finding
            let label = item.snapshot.encoded ?? "HEAD"
            switch item.target {
            case .document:
                finding.line = 0
            case let .needle(needle):
                let data = try read(repo: finding.repo, path: finding.path, snapshot: item.snapshot, git: git)
                let lines = String(decoding: data, as: UTF8.self).components(separatedBy: "\n")
                let hits = lines.indices.filter { lines[$0].contains(needle) }.map { $0 + 1 }
                guard let line = hits.first else {
                    throw ExpectationError.needleNotFound(repo: finding.repo, path: finding.path, snapshot: label,
                                                          needle: needle)
                }
                guard hits.count == 1 else {
                    throw ExpectationError.needleNotUnique(repo: finding.repo, path: finding.path, snapshot: label,
                                                           needle: needle, lines: hits)
                }
                finding.line = line
                finding.needle = needle
            case let .bytes(needle):
                let data = try read(repo: finding.repo, path: finding.path, snapshot: item.snapshot, git: git)
                let offsets = Self.offsets(of: needle, in: data)
                let text = String(decoding: needle, as: UTF8.self)
                guard let offset = offsets.first else {
                    throw ExpectationError.needleNotFound(repo: finding.repo, path: finding.path, snapshot: label,
                                                          needle: text)
                }
                guard offsets.count == 1 else {
                    throw ExpectationError.needleNotUnique(repo: finding.repo, path: finding.path, snapshot: label,
                                                           needle: text, lines: offsets)
                }
                finding.byteOffset = offset
                finding.line = data.prefix(offset).count(where: { $0 == 0x0A }) + 1
                finding.needle = text
            }
            result.expectedFindings.append(finding)
        }
        result.expectedFindings = try Self.canonicalOrder(result.expectedFindings)
        result.expectedClusters = try Self.canonicalOrder(result.expectedClusters)
        result.expectedDecisions = try Self.canonicalOrder(result.expectedDecisions)
        result.expectedIdeas = try Self.canonicalOrder(result.expectedIdeas)
        result.expectedSubsystems = try Self.canonicalOrder(result.expectedSubsystems)
        result.expectedSessions = try Self.canonicalOrder(result.expectedSessions)
        result.negative = try Self.canonicalOrder(result.negative)
        result.expectedDocs = try result.expectedDocs.map(Self.canonicalOrder)
        result.expectedRefusals = try result.expectedRefusals.map(Self.canonicalOrder)
        result.expectedAliases = try result.expectedAliases.map(Self.canonicalOrder)
        result.expectedAlignment = try result.expectedAlignment.map(Self.canonicalOrder)
        result.expectedBeliefTrace = try result.expectedBeliefTrace.map(Self.canonicalOrder)
        result.expectedCounts = try result.expectedCounts.map(Self.canonicalOrder)
        return result
    }

    /// Stable arrays: elements ordered by their compact canonical JSON.
    static func canonicalOrder<T: Encodable>(_ items: [T]) throws -> [T] {
        let keyed = try items.map { try (CanonicalJSON.compactKey(CanonicalJSON.toValue($0)), $0) }
        return keyed.sorted { Array($0.0.utf8).lexicographicallyPrecedes(Array($1.0.utf8)) }.map(\.1)
    }

    static func offsets(of needle: Data, in data: Data) -> [Int] {
        guard !needle.isEmpty, needle.count <= data.count else { return [] }
        let bytes = [UInt8](data)
        let pattern = [UInt8](needle)
        var hits = [Int]()
        for start in 0 ... (bytes.count - pattern.count) where bytes[start] == pattern[0] {
            if Array(bytes[start ..< start + pattern.count]) == pattern { hits.append(start) }
        }
        return hits
    }

    private func read(repo: String, path: String, snapshot: Snapshot, git: DeterministicGit) throws -> Data {
        let label = snapshot.encoded ?? "HEAD"
        let repoURL = git.url(repo)
        switch snapshot {
        case .head, .branch:
            let revision: String = if case let .branch(name) = snapshot { name } else { "HEAD" }
            let result = try git.run(["cat-file", "blob", "\(revision):\(path)"], in: repoURL, allowFailure: true)
            guard result.status == 0 else { throw ExpectationError.unreadable(repo: repo, path: path, snapshot: label) }
            return result.stdout
        case let .worktree(folder):
            guard let data = FileManager.default.contents(atPath: git.url(folder).appendingPathComponent(path).path)
            else { throw ExpectationError.unreadable(repo: repo, path: path, snapshot: label) }
            return data
        case .disk:
            guard let data = FileManager.default.contents(atPath: repoURL.appendingPathComponent(path).path) else {
                throw ExpectationError.unreadable(repo: repo, path: path, snapshot: label)
            }
            return data
        }
    }
}

import Crypto
import Foundation

public typealias RepoID = String
public typealias Fingerprint = String

/// Stable document identity (APP_DESIGN §9.1).
/// `d_` + base32(sha256(originCommitOID ":" originPath))[0..<20] on the default branch's first-parent history;
/// `b_` for docs that exist only on a non-default snapshot; `p_` for uncommitted docs.
public struct DocUID: Hashable, Sendable, Codable, CustomStringConvertible, RawRepresentable {
    public let rawValue: String
    public init(rawValue: String) {
        self.rawValue = rawValue
    }

    public var description: String { rawValue }

    public static func committed(originCommitOID: String, originPath: String) -> DocUID {
        DocUID(rawValue: "d_" + digest("\(originCommitOID):\(originPath)"))
    }

    public static func branchOnly(repoID: RepoID, path: String, firstCommitOID: String) -> DocUID {
        DocUID(rawValue: "b_" + digest("\(repoID):\(path):\(firstCommitOID)"))
    }

    public static func provisional(repoID: RepoID, path: String, firstSeen: Date) -> DocUID {
        DocUID(rawValue: "p_" + digest("\(repoID):\(path):\(Int64(firstSeen.timeIntervalSince1970 * 1000))"))
    }

    private static func digest(_ text: String) -> String {
        let hash = SHA256.hash(data: Data(text.utf8))
        return String(Base32.encode(hash).prefix(20))
    }
}

/// A git object id (blob). 40 hex characters for SHA-1 repositories, 64 for SHA-256 repositories.
public struct ContentOID: Hashable, Sendable, Codable, CustomStringConvertible, RawRepresentable {
    public let rawValue: String
    public init(rawValue: String) {
        self.rawValue = rawValue
    }

    public var description: String { rawValue }
}

/// The id of one indexed snapshot (a branch tip, a worktree overlay, a commit view).
public struct SnapshotID: Hashable, Sendable, Codable, CustomStringConvertible, RawRepresentable {
    public let rawValue: Int64
    public init(rawValue: Int64) {
        self.rawValue = rawValue
    }

    public var description: String { String(rawValue) }
}

/// A repository-relative path, always `/`-separated and never absolute or containing `..`.
public struct RepoPath: Hashable, Sendable, Codable, CustomStringConvertible, RawRepresentable {
    public let rawValue: String
    public init?(rawValue: String) {
        guard !rawValue.isEmpty, !rawValue.hasPrefix("/"),
              !rawValue.split(separator: "/", omittingEmptySubsequences: false).contains(where: { $0 == ".." }) else { return nil }
        self.rawValue = rawValue
    }

    public var description: String { rawValue }
}

public extension Fingerprint {
    /// `fingerprint = sha256(rule_id + subject_key + evidence_key)` (APP_DESIGN §9.1).
    static func finding(ruleID: String, subjectKey: String, evidenceKey: String) -> Fingerprint {
        let hash = SHA256.hash(data: Data((ruleID + subjectKey + evidenceKey).utf8))
        return hash.map { String(format: "%02x", $0) }.joined()
    }
}

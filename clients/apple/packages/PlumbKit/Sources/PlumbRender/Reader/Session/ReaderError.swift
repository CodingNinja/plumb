import Foundation
import PlumbClient

/// What went wrong reading a document, typed so the views never show a raw error (APP_DESIGN 4.5.24: one sentence
/// saying what happened and what to do next). Built from plumbd's `plumb_code` and `message_key` (AM1 5.4); the
/// sentence comes from the ReaderSession catalog.
public struct ReaderError: Error, Hashable, Sendable {
    public enum Kind: String, CaseIterable, Hashable, Sendable {
        case notFound = "not_found"
        case forbidden
        case conflict
        case staleSnapshot = "stale_snapshot"
        case blobUnavailable = "blob_unavailable"
        case repoMissing = "repo_missing"
        case invalidParams = "invalid_params"
        case rateLimited = "rate_limited"
        case deadlineExceeded = "deadline_exceeded"
        case unavailable
        /// The repository's first index has not reached this yet (plumb_code `indexing`, b2-16): not a failure. The
        /// views show "Still indexing" with progress and ask again when the index moves on.
        case indexing
        case connectionLost = "connection_lost"
        case stopped
        case protocolViolation = "protocol"
        /// The file could not be read (a documents.get `read_problem`).
        case unreadable
        /// The render service could not build the document.
        case render
        case cancelled
        case unknown

        /// The catalog key used when the daemon's own message key has no entry.
        var fallbackKey: String { "error.\(rawValue)" }
    }

    public var kind: Kind
    /// plumbd's localisation key (or the key of a reader problem); looked up first.
    public var messageKey: String
    /// The daemon says the same request may succeed later.
    public var retryable: Bool
    public var details: [String: String]

    public init(kind: Kind, messageKey: String? = nil, retryable: Bool = false, details: [String: String] = [:]) {
        self.kind = kind
        self.messageKey = messageKey ?? kind.fallbackKey
        self.retryable = retryable
        self.details = details
    }

    /// Maps anything a backend can throw.
    public init(_ error: any Error) {
        switch error {
        case let error as ReaderError:
            self = error
        case let PlumbClientError.rpc(rpc):
            self.init(rpc)
        case PlumbClientError.connectionLost:
            self.init(kind: .connectionLost, retryable: true)
        case PlumbClientError.stopped:
            self.init(kind: .stopped)
        case PlumbClientError.protocolViolation, PlumbClientError.requestTooLarge:
            self.init(kind: .protocolViolation)
        case is CancellationError:
            self.init(kind: .cancelled)
        case let error as RenderDocumentError:
            self.init(kind: .render, details: ["reason": String(describing: error)])
        default:
            self.init(kind: .unknown, details: ["reason": String(describing: error)])
        }
    }

    /// A JSON-RPC error from plumbd: `data.plumb_code` picks the kind, `data.message_key` the sentence.
    public init(_ rpc: RPCError) {
        guard let data = rpc.data else {
            self.init(kind: .unknown, details: ["reason": rpc.message])
            return
        }
        let kind: Kind = switch data.plumbCode {
        case .notFound: .notFound
        case .forbidden: .forbidden
        case .conflict: .conflict
        case .staleSnapshot: .staleSnapshot
        case .blobUnavailable: .blobUnavailable
        case .repoMissing: .repoMissing
        case .invalidParams: .invalidParams
        case .rateLimited: .rateLimited
        case .deadlineExceeded: .deadlineExceeded
        case .unavailable: .unavailable
        case .indexing: .indexing
        default: .unknown
        }
        self.init(kind: kind, messageKey: data.messageKey, retryable: data.retryable, details: data.details ?? [:])
    }

    /// The index run's progress an `indexing` error carries (details repo_id, phase, done, total); nil for any other
    /// kind.
    public var indexProgress: IndexProgress? {
        guard kind == .indexing else { return nil }
        let phase = details["phase"].map(IndexPhase.init(rawValue:)) ?? .identify
        return IndexProgress(
            repoID: details["repo_id"] ?? "", phase: phase,
            done: details["done"].flatMap(Int64.init) ?? 0, total: details["total"].flatMap(Int64.init) ?? 0
        )
    }

    /// The reader problem documents.get reports for a file it cannot show (unreadable, blob_unavailable, encoding).
    init(problem: ReadProblem, path: String) {
        var details = ["path": path]
        if let commit = problem.shownFromCommit {
            details["commit"] = String(commit.prefix(7))
        }
        self.init(kind: .unreadable, messageKey: problem.messageKey, details: details)
    }

    /// The sentence to show: the daemon's key, else the kind's, else the unknown-error sentence. Placeholders take
    /// `details["path"]` and `details["commit"]`.
    public var message: String {
        let path = details["path"] ?? ""
        let commit = details["commit"] ?? ""
        // A reader problem with no earlier version has its own shorter sentence.
        var keys = details["commit"] == nil ? [messageKey + ".noversion", messageKey] : [messageKey]
        // A sentence with a reader wording (`<key>.plain`, "AI assistant" for "AI agent") comes first for the reader profile.
        if ReaderWording.current() == .plain { keys = keys.map { $0 + ".plain" } + keys }
        for key in keys + [kind.fallbackKey, Kind.unknown.fallbackKey] {
            if let template = ReaderCatalog.string(key) {
                return String(format: template, path, commit)
            }
        }
        return Kind.unknown.fallbackKey
    }
}

/// Looks keys up in ReaderSession.xcstrings.
enum ReaderCatalog {
    static let table = "ReaderSession"
    private static let missing = "\u{0}missing\u{0}"

    /// The localized string for `key`, or nil when the catalog has no entry.
    static func string(_ key: String) -> String? {
        let value = Bundle.module.localizedString(forKey: key, value: missing, table: table)
        return value == missing ? nil : value
    }

    /// The string for a key the code owns: a missing entry shows the key (tests catch it).
    static func required(_ key: String) -> String {
        Bundle.module.localizedString(forKey: key, value: nil, table: table)
    }
}

import Foundation
import PlumbClient

/// A failure the shell can show: the daemon's stable `plumb_code`, its `message_key`, and whether the same request
/// may succeed later (AM1 §5.4). The UI never shows the daemon's English `message`; it shows `copy`, one sentence
/// from the catalog that says what to do next.
public struct ShellError: Error, Hashable, Sendable {
    public var plumbCode: PlumbCode
    /// The daemon's localisation key (for example `error.not_found.finding`), or a client key from `ClientKey`.
    public var messageKey: String
    public var retryable: Bool
    /// Evidence references and parameters for the message (ids, never model prose).
    public var details: [String: String]

    public init(plumbCode: PlumbCode, messageKey: String, retryable: Bool, details: [String: String] = [:]) {
        self.plumbCode = plumbCode
        self.messageKey = messageKey
        self.retryable = retryable
        self.details = details
    }

    /// The application error the daemon sent in `error.data`.
    public init(_ data: ErrorData) {
        self.init(plumbCode: data.plumbCode, messageKey: data.messageKey, retryable: data.retryable, details: data.details ?? [:])
    }

    /// A JSON-RPC error. Application errors carry `data`; a protocol fault without it (-32700 to -32603) means the
    /// client and daemon disagree about plumb.v1, which no retry fixes.
    public init(rpc: RPCError) {
        if let data = rpc.data {
            self.init(data)
        } else if rpc.code == Int64(PlumbRPCErrorCode.methodNotFound.rawValue) {
            // An older service that lacks this request: nothing is out of step, the feature just isn't there (ONB-05).
            self.init(plumbCode: .unavailable, messageKey: ClientKey.notAvailable, retryable: false)
        } else if rpc.code == Int64(PlumbRPCErrorCode.invalidParams.rawValue) {
            self.init(plumbCode: .invalidParams, messageKey: ClientKey.protocolFault, retryable: false)
        } else {
            self.init(plumbCode: .unavailable, messageKey: ClientKey.protocolFault, retryable: false)
        }
    }

    /// Message keys the client itself uses when no daemon answer exists.
    public enum ClientKey {
        /// The connection to plumbd dropped while the request was in flight (requests are never resent).
        public static let connectionLost = "client.connection_lost"
        /// The client stopped for good (refused, rejected hello, or stopped by the app).
        public static let stopped = "client.stopped"
        /// The daemon answered with a JSON-RPC protocol fault.
        public static let protocolFault = "client.protocol_fault"
        /// The daemon does not know the request (JSON-RPC -32601): this version of the service lacks it.
        public static let notAvailable = "client.not_available"
    }

    /// The way out a message offers beside its sentence.
    public enum Recovery: Equatable, Sendable {
        /// Asking again may work (the request is retryable).
        case tryAgain
        /// Only quitting and reopening Plumb helps: the app and its service disagree (ONB-05). The alert offers Quit Plumb.
        case quitAndReopen
        case none
    }

    public var recovery: Recovery {
        if messageKey == ClientKey.protocolFault { return .quitAndReopen }
        return retryable ? .tryAgain : .none
    }

    /// The daemon is connected but older than the app: it does not know the method asked for.
    public var isMethodNotFound: Bool { messageKey == ClientKey.notAvailable }

    /// The connection dropped mid-request; the caller may retry the same intent with the same idempotency key.
    public static let connectionLost = ShellError(plumbCode: .unavailable, messageKey: ClientKey.connectionLost, retryable: true)

    /// The client will not reconnect.
    public static let stopped = ShellError(plumbCode: .unavailable, messageKey: ClientKey.stopped, retryable: false)

    /// One sentence for the UI, chosen by `plumb_code` (an unknown code from a newer daemon gets the general one).
    /// Areas that know a `message_key` better may show more specific copy from their own catalog.
    public var copy: LocalizedStringResource {
        switch plumbCode {
        case _ where messageKey == ClientKey.protocolFault: ShellText.core("shell.error.protocol_fault")
        case _ where messageKey == ClientKey.notAvailable: ShellText.core("shell.error.not_available")
        case .notFound: ShellText.core("shell.error.not_found")
        case .forbidden: ShellText.core("shell.error.forbidden")
        case .conflict: ShellText.core("shell.error.conflict")
        case .staleSnapshot: ShellText.core("shell.error.stale_snapshot")
        case .blobUnavailable: ShellText.core("shell.error.blob_unavailable")
        case .repoMissing: ShellText.core("shell.error.repo_missing")
        case .repoNotRegistered: ShellText.core("shell.error.repo_not_registered")
        case .ambiguousRepo: ShellText.core("shell.error.ambiguous_repo")
        case .anchorNotFound: ShellText.core("shell.error.anchor_not_found")
        case .indexing: ShellText.core("shell.error.indexing")
        case .invalidParams: ShellText.core("shell.error.invalid_params")
        case .rateLimited: ShellText.core("shell.error.rate_limited")
        case .deadlineExceeded: ShellText.core("shell.error.deadline_exceeded")
        case .unavailable where messageKey == ClientKey.connectionLost: ShellText.core("shell.error.connection_lost")
        case .unavailable where messageKey == ClientKey.stopped: ShellText.core("shell.error.stopped")
        case .unavailable: ShellText.core("shell.error.unavailable")
        default: ShellText.core("shell.error.other")
        }
    }
}

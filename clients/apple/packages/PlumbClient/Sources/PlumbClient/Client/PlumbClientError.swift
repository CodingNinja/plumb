import Foundation

/// Errors the client raises. JSON-RPC errors from the daemon arrive as `.rpc`.
public enum PlumbClientError: Error, Equatable, Sendable {
    /// The daemon answered the request with a JSON-RPC error.
    case rpc(RPCError)
    /// The connection ended while the request was in flight. Requests are never resent: the caller decides.
    case connectionLost(WebSocketCloseInfo)
    /// The client was stopped, or stopped itself after a close it cannot recover from.
    case stopped(PlumbStopReason)
    /// The daemon broke plumb.v1 (an unparsable frame, an unknown response id).
    case protocolViolation(String)
    /// The encoded request is larger than the daemon's frame limit (AM1 5.2).
    case requestTooLarge(bytes: Int)
}

/// Why a client stopped for good.
public enum PlumbStopReason: Equatable, Sendable {
    /// `stop()` was called.
    case requested
    /// The daemon closed with a code that reconnecting cannot fix: 4401, 4403 or 4409.
    case refused(code: UInt16, reason: String)
    /// The daemon rejected `session.hello`.
    case helloRejected(RPCError)
}

extension PlumbCloseCode {
    /// The close codes after which the client stops instead of reconnecting (decisions/m0b-07-reconnect.md).
    var isFatal: Bool {
        switch self {
        case .notAuthenticated, .forbidden, .unsupportedProtocol:
            true
        case .malformedMessage, .handshakeTimeout, .frameTooLarge, .rateLimited, .internalError, .daemonRestarting, .reauthenticate:
            false
        }
    }
}

extension RPCError {
    /// True when the daemon says the same request may succeed later (`data.retryable`, or a `rate_limited` /
    /// `unavailable` code).
    var isTransient: Bool {
        guard let data else { return false }
        return data.retryable || data.plumbCode == .rateLimited || data.plumbCode == .unavailable
    }
}

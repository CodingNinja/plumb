import CryptoKit
import Foundation

/// Why the HTTP upgrade did not produce a WebSocket.
public enum WebSocketHandshakeError: Error, Equatable, Sendable {
    /// The server answered with another HTTP status (for example 404 for a wrong path).
    case rejected(status: Int)
    /// The response was not HTTP, or was larger than the limit.
    case malformedResponse
    /// `Upgrade`, `Connection` or `Sec-WebSocket-Accept` was missing or wrong.
    case invalidUpgrade(String)
    /// The server chose another subprotocol than the one asked for, or none.
    case subprotocolMismatch(String?)
    /// The stream closed before the response was complete.
    case closedDuringHandshake
}

/// The client half of the RFC 6455 opening handshake (§4.1, §4.2.2).
public struct WebSocketHandshake: Sendable {
    /// The largest response head accepted.
    public static let maxResponseBytes = 16 * 1024
    static let acceptGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

    public let host: String
    public let path: String
    public let subprotocol: String
    public let key: String

    /// `key` is the base64 of 16 random bytes; tests pass a fixed one.
    public init(host: String, path: String, subprotocol: String, key: String? = nil) {
        self.host = host
        self.path = path
        self.subprotocol = subprotocol
        if let key {
            self.key = key
        } else {
            var generator = SystemRandomNumberGenerator()
            let bytes = (0 ..< 16).map { _ in UInt8.random(in: .min ... .max, using: &generator) }
            self.key = Data(bytes).base64EncodedString()
        }
    }

    /// The upgrade request. No `permessage-deflate`: the Unix socket door never compresses (AM1 5.2).
    public var request: Data {
        let lines = [
            "GET \(path) HTTP/1.1",
            "Host: \(host)",
            "Upgrade: websocket",
            "Connection: Upgrade",
            "Sec-WebSocket-Key: \(key)",
            "Sec-WebSocket-Version: 13",
            "Sec-WebSocket-Protocol: \(subprotocol)",
        ]
        return Data((lines.joined(separator: "\r\n") + "\r\n\r\n").utf8)
    }

    /// The `Sec-WebSocket-Accept` value the server must send for `key`.
    public static func expectedAccept(for key: String) -> String {
        let digest = Insecure.SHA1.hash(data: Data((key + acceptGUID).utf8))
        return Data(digest).base64EncodedString()
    }

    /// Splits `buffer` at the end of the response head. Returns nil while the head is incomplete; throws when the
    /// head is over the limit.
    public static func splitHead(_ buffer: Data) throws(WebSocketHandshakeError) -> (head: Data, rest: Data)? {
        let marker = Data("\r\n\r\n".utf8)
        guard let range = buffer.range(of: marker) else {
            if buffer.count > maxResponseBytes {
                throw .malformedResponse
            }
            return nil
        }
        let head = Data(buffer[buffer.startIndex ..< range.lowerBound])
        guard head.count <= maxResponseBytes else { throw .malformedResponse }
        return (head, Data(buffer[range.upperBound...]))
    }

    /// Checks the response head (without the final blank line).
    public func validate(head: Data) throws(WebSocketHandshakeError) {
        guard let text = String(validating: head, as: UTF8.self) else { throw .malformedResponse }
        var lines = text.components(separatedBy: "\r\n")
        guard !lines.isEmpty else { throw .malformedResponse }
        let statusLine = lines.removeFirst().split(separator: " ", maxSplits: 2)
        guard statusLine.count >= 2, statusLine[0].hasPrefix("HTTP/1."), let status = Int(statusLine[1]) else {
            throw .malformedResponse
        }
        guard status == 101 else { throw .rejected(status: status) }
        var headers: [String: String] = [:]
        for line in lines {
            guard let colon = line.firstIndex(of: ":") else { throw .malformedResponse }
            let name = line[..<colon].trimmingCharacters(in: .whitespaces).lowercased()
            let value = line[line.index(after: colon)...].trimmingCharacters(in: .whitespaces)
            headers[name] = headers[name].map { "\($0), \(value)" } ?? value
        }
        guard headers["upgrade"]?.lowercased() == "websocket" else { throw .invalidUpgrade("upgrade") }
        let connection = headers["connection"]?.lowercased().split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) } ?? []
        guard connection.contains("upgrade") else { throw .invalidUpgrade("connection") }
        guard headers["sec-websocket-accept"] == Self.expectedAccept(for: key) else { throw .invalidUpgrade("sec-websocket-accept") }
        let chosen = headers["sec-websocket-protocol"]
        guard chosen == subprotocol else { throw .subprotocolMismatch(chosen) }
    }
}

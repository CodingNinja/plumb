import Foundation

/// What `WebSocketConnection.receive()` hands up. Pings are answered inside the connection.
public enum WebSocketInbound: Equatable, Sendable {
    case text(String)
    case binary(Data)
    case pong(Data)
    /// The connection is over; every later `receive()` returns the same value.
    case closed(WebSocketCloseInfo)
}

/// How a connection ended.
public struct WebSocketCloseInfo: Equatable, Sendable {
    /// The close code: the peer's (4503, 4409, …), or the one this side sent on a protocol error. Nil when the
    /// connection dropped without a close frame, or the close frame had no code.
    public var code: UInt16?
    public var reason: String
    /// True when the peer sent a close frame.
    public var byPeer: Bool

    public init(code: UInt16?, reason: String, byPeer: Bool) {
        self.code = code
        self.reason = reason
        self.byPeer = byPeer
    }
}

/// An RFC 6455 client connection over any `ByteStream`. This is the V59 fallback: Network.framework's own
/// `NWProtocolWebSocket` does not run over `NWEndpoint.unix(path:)` (decisions/verify/V59.md).
///
/// One task calls `receive()` in a loop; any task may send.
public actor WebSocketConnection {
    /// RFC 6455 §7.4.1 codes this side sends.
    public enum LocalCloseCode {
        public static let normal: UInt16 = 1000
        public static let protocolError: UInt16 = 1002
        public static let messageTooBig: UInt16 = 1009
    }

    private let stream: any ByteStream
    private var decoder: WebSocketFrameDecoder
    private var assembler: WebSocketMessageAssembler
    private var closeInfo: WebSocketCloseInfo?
    private var sentClose = false

    private init(stream: any ByteStream, leftover: Data, maxMessageBytes: Int) {
        self.stream = stream
        decoder = WebSocketFrameDecoder(maxPayloadBytes: maxMessageBytes)
        decoder.append(leftover)
        assembler = WebSocketMessageAssembler(maxMessageBytes: maxMessageBytes)
    }

    /// Performs the opening handshake on `stream`. On failure the stream is cancelled.
    public static func open(stream: any ByteStream, handshake: WebSocketHandshake, maxMessageBytes: Int) async throws -> WebSocketConnection {
        do {
            try await stream.send(handshake.request)
            var buffer = Data()
            while true {
                guard let chunk = try await stream.receive(maximumLength: 4096) else {
                    throw WebSocketHandshakeError.closedDuringHandshake
                }
                buffer.append(chunk)
                if let (head, rest) = try WebSocketHandshake.splitHead(buffer) {
                    try handshake.validate(head: head)
                    return WebSocketConnection(stream: stream, leftover: rest, maxMessageBytes: maxMessageBytes)
                }
            }
        } catch {
            stream.cancel()
            throw error
        }
    }

    /// How the connection ended, once it has.
    public var closed: WebSocketCloseInfo? { closeInfo }

    /// The next message. Answers pings and the peer's close frame itself.
    public func receive() async -> WebSocketInbound {
        while true {
            if let closeInfo {
                return .closed(closeInfo)
            }
            do {
                if let frame = try decoder.nextFrame() {
                    guard let event = try assembler.take(frame) else { continue }
                    switch event {
                    case let .text(text):
                        return .text(text)
                    case let .binary(data):
                        return .binary(data)
                    case let .pong(data):
                        return .pong(data)
                    case let .ping(data):
                        try? await sendFrame(WebSocketFrame(opcode: .pong, payload: data))
                    case let .close(code, reason):
                        if !sentClose {
                            sentClose = true
                            try? await stream.send(WebSocketFrameEncoder.encode(WebSocketFrame(
                                opcode: .close,
                                payload: Self.closePayload(code: code, reason: "")
                            )))
                        }
                        finish(WebSocketCloseInfo(code: code, reason: reason, byPeer: true))
                    }
                    continue
                }
                guard let chunk = try await stream.receive(maximumLength: 64 * 1024) else {
                    finish(WebSocketCloseInfo(code: nil, reason: "the peer closed the stream", byPeer: false))
                    continue
                }
                decoder.append(chunk)
            } catch let error as WebSocketProtocolError {
                let code = if case .messageTooLarge = error {
                    LocalCloseCode.messageTooBig
                } else {
                    LocalCloseCode.protocolError
                }
                if !sentClose {
                    sentClose = true
                    try? await stream.send(WebSocketFrameEncoder.encode(WebSocketFrame(opcode: .close, payload: Self.closePayload(code: code, reason: ""))))
                }
                finish(WebSocketCloseInfo(code: code, reason: "\(error)", byPeer: false))
            } catch {
                finish(WebSocketCloseInfo(code: nil, reason: "\(error)", byPeer: false))
            }
        }
    }

    /// Sends one text message.
    public func send(text: String) async throws {
        try await sendFrame(WebSocketFrame(opcode: .text, payload: Data(text.utf8)))
    }

    /// Sends a ping; the peer's pong comes back through `receive()`.
    public func sendPing(_ payload: Data) async throws {
        try await sendFrame(WebSocketFrame(opcode: .ping, payload: payload))
    }

    /// Starts the closing handshake. The reader sees `.closed` when the peer answers; `abort()` ends it at once.
    public func close(code: UInt16 = LocalCloseCode.normal, reason: String = "") async {
        guard closeInfo == nil, !sentClose else { return }
        sentClose = true
        do {
            try await stream.send(WebSocketFrameEncoder.encode(WebSocketFrame(opcode: .close, payload: Self.closePayload(code: code, reason: reason))))
        } catch {
            finish(WebSocketCloseInfo(code: code, reason: reason, byPeer: false))
        }
    }

    /// Drops the connection without a closing handshake.
    public func abort(reason: String) {
        finish(WebSocketCloseInfo(code: nil, reason: reason, byPeer: false))
    }

    private func sendFrame(_ frame: WebSocketFrame) async throws {
        guard closeInfo == nil, !sentClose else { throw ByteStreamError.cancelled }
        try await stream.send(WebSocketFrameEncoder.encode(frame))
    }

    private func finish(_ info: WebSocketCloseInfo) {
        guard closeInfo == nil else { return }
        closeInfo = info
        stream.cancel()
    }

    static func closePayload(code: UInt16?, reason: String) -> Data {
        guard let code else { return Data() }
        var payload = Data([UInt8(code >> 8), UInt8(code & 0xFF)])
        payload.append(Data(reason.utf8.prefix(123)))
        return payload
    }
}

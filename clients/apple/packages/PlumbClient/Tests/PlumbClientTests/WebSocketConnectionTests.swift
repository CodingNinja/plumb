import Foundation
@testable import PlumbClient
import Synchronization
import Testing

/// An in-memory `ByteStream`: the test plays the server.
final class FakeByteStream: ByteStream {
    private struct State {
        var incoming: [Data] = []
        var waiter: CheckedContinuation<Data?, any Error>?
        var peerClosed = false
        var cancelled = false
        var sent: [Data] = []
    }

    private let state = Mutex(State())

    /// Bytes the server sends.
    func deliver(_ data: Data) {
        let waiter = state.withLock { state -> CheckedContinuation<Data?, any Error>? in
            guard let waiter = state.waiter else {
                state.incoming.append(data)
                return nil
            }
            state.waiter = nil
            return waiter
        }
        waiter?.resume(returning: data)
    }

    /// Everything the client wrote, in order.
    var sent: [Data] { state.withLock { $0.sent } }
    var isCancelled: Bool { state.withLock { $0.cancelled } }

    func send(_ data: Data) async throws {
        try state.withLock { state in
            guard !state.cancelled else { throw ByteStreamError.cancelled }
            state.sent.append(data)
        }
    }

    func receive(maximumLength _: Int) async throws -> Data? {
        try await withCheckedThrowingContinuation { continuation in
            let ready: Result<Data?, any Error>? = state.withLock { state in
                if state.cancelled {
                    return .failure(ByteStreamError.cancelled)
                }
                if !state.incoming.isEmpty {
                    return .success(state.incoming.removeFirst())
                }
                if state.peerClosed {
                    return .success(nil)
                }
                state.waiter = continuation
                return nil
            }
            if let ready {
                continuation.resume(with: ready)
            }
        }
    }

    func cancel() {
        let waiter = state.withLock { state -> CheckedContinuation<Data?, any Error>? in
            state.cancelled = true
            defer { state.waiter = nil }
            return state.waiter
        }
        waiter?.resume(throwing: ByteStreamError.cancelled)
    }
}

/// Decodes the masked frames a client wrote.
func clientFrames(_ chunks: [Data]) throws -> [WebSocketFrame] {
    var frames: [WebSocketFrame] = []
    for chunk in chunks {
        let bytes = [UInt8](chunk)
        var length = Int(bytes[1] & 0x7F)
        var offset = 2
        if length == 126 {
            length = Int(bytes[2]) << 8 | Int(bytes[3])
            offset = 4
        } else if length == 127 {
            length = bytes[2 ..< 10].reduce(0) { $0 << 8 | Int($1) }
            offset = 10
        }
        #expect(bytes[1] & 0x80 != 0, "client frames must be masked")
        let key = Array(bytes[offset ..< offset + 4])
        let payload = bytes[(offset + 4)...].enumerated().map { $0.element ^ key[$0.offset & 3] }
        #expect(payload.count == length)
        try frames.append(WebSocketFrame(fin: bytes[0] & 0x80 != 0, opcode: #require(WebSocketOpcode(rawValue: bytes[0] & 0x0F)), payload: Data(payload)))
    }
    return frames
}

@Suite("WebSocket connection over a byte stream")
struct WebSocketConnectionTests {
    private let handshake = WebSocketHandshake(host: "localhost", path: "/v1/ws", subprotocol: "plumb.v1+json", key: "dGhlIHNhbXBsZSBub25jZQ==")
    private let accept = "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
        + "Sec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo=\r\nSec-WebSocket-Protocol: plumb.v1+json\r\n\r\n"

    @Test("frames after the response head in the same read are not lost; pings are answered")
    func leftoverAndPing() async throws {
        let stream = FakeByteStream()
        stream.deliver(Data(accept.utf8) + Data([0x89, 0x02, 0x68, 0x69, 0x81, 0x02]))
        stream.deliver(Data("ok".utf8))
        let connection = try await WebSocketConnection.open(stream: stream, handshake: handshake, maxMessageBytes: 1024)
        #expect(await connection.receive() == .text("ok"))
        let frames = try clientFrames(Array(stream.sent.dropFirst()))
        #expect(frames == [WebSocketFrame(opcode: .pong, payload: Data("hi".utf8))])
    }

    @Test("the peer's close code is reported and echoed")
    func peerClose() async throws {
        let stream = FakeByteStream()
        stream.deliver(Data(accept.utf8))
        let connection = try await WebSocketConnection.open(stream: stream, handshake: handshake, maxMessageBytes: 1024)
        try await connection.send(text: "{}")
        stream.deliver(Data([0x88, 0x02, 0x11, 0x97]))
        let expected = WebSocketCloseInfo(code: 4503, reason: "", byPeer: true)
        #expect(await connection.receive() == .closed(expected))
        #expect(await connection.receive() == .closed(expected))
        let frames = try clientFrames(Array(stream.sent.dropFirst()))
        #expect(frames == [WebSocketFrame(opcode: .text, payload: Data("{}".utf8)), WebSocketFrame(opcode: .close, payload: Data([0x11, 0x97]))])
        #expect(stream.isCancelled)
        await #expect(throws: ByteStreamError.cancelled) { try await connection.send(text: "late") }
    }

    @Test("a protocol violation closes with 1002, an oversized message with 1009")
    func violations() async throws {
        for (bytes, code) in [([UInt8]([0x81, 0x81, 0, 0, 0, 0, 0x41]), UInt16(1002)), ([0x81, 0x7E, 0x08, 0x00], 1009)] {
            let stream = FakeByteStream()
            stream.deliver(Data(accept.utf8) + Data(bytes))
            let connection = try await WebSocketConnection.open(stream: stream, handshake: handshake, maxMessageBytes: 1024)
            guard case let .closed(info) = await connection.receive() else {
                Issue.record("expected the connection to close")
                continue
            }
            #expect(info.code == code)
            #expect(!info.byPeer)
            #expect(try clientFrames(Array(stream.sent.dropFirst())).map(\.opcode) == [.close])
        }
    }

    @Test("a refused upgrade fails open and cancels the stream")
    func refusedUpgrade() async {
        let stream = FakeByteStream()
        stream.deliver(Data("HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n".utf8))
        await #expect(throws: WebSocketHandshakeError.rejected(status: 404)) {
            _ = try await WebSocketConnection.open(stream: stream, handshake: handshake, maxMessageBytes: 1024)
        }
        #expect(stream.isCancelled)
    }

    @Test("a dropped stream is reported without a code")
    func dropped() async throws {
        let stream = FakeByteStream()
        stream.deliver(Data(accept.utf8))
        let connection = try await WebSocketConnection.open(stream: stream, handshake: handshake, maxMessageBytes: 1024)
        Task { stream.cancel() }
        guard case let .closed(info) = await connection.receive() else {
            Issue.record("expected the connection to close")
            return
        }
        #expect(info.code == nil)
        #expect(!info.byPeer)
    }
}

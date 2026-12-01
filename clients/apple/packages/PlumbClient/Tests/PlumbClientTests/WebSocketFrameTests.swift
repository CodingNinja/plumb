import Foundation
@testable import PlumbClient
import Testing

@Suite("RFC 6455 framing")
struct WebSocketFrameTests {
    private func decodeAll(_ bytes: [UInt8], max: Int = 1 << 20, chunk: Int = 1) throws -> [WebSocketEvent] {
        var decoder = WebSocketFrameDecoder(maxPayloadBytes: max)
        var assembler = WebSocketMessageAssembler(maxMessageBytes: max)
        var events: [WebSocketEvent] = []
        var index = 0
        while index < bytes.count {
            decoder.append(Data(bytes[index ..< min(index + chunk, bytes.count)]))
            index += chunk
            while let frame = try decoder.nextFrame() {
                if let event = try assembler.take(frame) {
                    events.append(event)
                }
            }
        }
        return events
    }

    @Test("masked client frame matches RFC 6455 §5.7")
    func maskedHello() {
        let data = WebSocketFrameEncoder.encode(WebSocketFrame(opcode: .text, payload: Data("Hello".utf8)), maskKey: (0x37, 0xFA, 0x21, 0x3D))
        #expect([UInt8](data) == [0x81, 0x85, 0x37, 0xFA, 0x21, 0x3D, 0x7F, 0x9F, 0x4D, 0x51, 0x58])
    }

    @Test("client frames use 16- and 64-bit lengths")
    func extendedLengths() {
        let medium = WebSocketFrameEncoder.encode(WebSocketFrame(opcode: .binary, payload: Data(count: 256)), maskKey: (0, 0, 0, 0))
        #expect([UInt8](medium.prefix(4)) == [0x82, 0xFE, 0x01, 0x00])
        #expect(medium.count == 4 + 4 + 256)
        let large = WebSocketFrameEncoder.encode(WebSocketFrame(opcode: .binary, payload: Data(count: 65536)), maskKey: (0, 0, 0, 0))
        #expect([UInt8](large.prefix(10)) == [0x82, 0xFF, 0, 0, 0, 0, 0, 1, 0, 0])
    }

    @Test("server frames decode byte by byte, fragmented and unfragmented")
    func decodesExamples() throws {
        let single: [UInt8] = [0x81, 0x05, 0x48, 0x65, 0x6C, 0x6C, 0x6F]
        #expect(try decodeAll(single) == [.text("Hello")])
        // Fragmented "Hel" + "lo" with a ping between the fragments (§5.4 allows control frames there).
        let fragmented: [UInt8] = [0x01, 0x03, 0x48, 0x65, 0x6C, 0x89, 0x01, 0x21, 0x80, 0x02, 0x6C, 0x6F]
        #expect(try decodeAll(fragmented) == [.ping(Data([0x21])), .text("Hello")])
        let medium: [UInt8] = [0x82, 0x7E, 0x01, 0x00] + [UInt8](repeating: 7, count: 256)
        #expect(try decodeAll(medium, chunk: 100) == [.binary(Data(repeating: 7, count: 256))])
        let large: [UInt8] = [0x82, 0x7F, 0, 0, 0, 0, 0, 1, 0, 0] + [UInt8](repeating: 1, count: 65536)
        #expect(try decodeAll(large, chunk: 4096) == [.binary(Data(repeating: 1, count: 65536))])
    }

    @Test("close frames carry the code and reason")
    func closeFrames() throws {
        #expect(try decodeAll([0x88, 0x06, 0x11, 0x97] + Array("bye!".utf8)) == [.close(code: 4503, reason: "bye!")])
        #expect(try decodeAll([0x88, 0x00]) == [.close(code: nil, reason: "")])
        #expect(throws: WebSocketProtocolError.invalidClosePayload) { try decodeAll([0x88, 0x01, 0x03]) }
    }

    @Test("protocol violations are rejected")
    func violations() {
        #expect(throws: WebSocketProtocolError.maskedServerFrame) { try decodeAll([0x81, 0x81, 0, 0, 0, 0, 0x41]) }
        #expect(throws: WebSocketProtocolError.reservedBitsSet) { try decodeAll([0xC1, 0x00]) }
        #expect(throws: WebSocketProtocolError.unknownOpcode(3)) { try decodeAll([0x83, 0x00]) }
        #expect(throws: WebSocketProtocolError.fragmentedControlFrame) { try decodeAll([0x09, 0x00]) }
        #expect(throws: WebSocketProtocolError.controlFrameTooLong(126)) { try decodeAll([0x89, 0x7E, 0x00, 0x7E]) }
        #expect(throws: WebSocketProtocolError.unexpectedContinuation) { try decodeAll([0x80, 0x00]) }
        #expect(throws: WebSocketProtocolError.expectedContinuation) { try decodeAll([0x01, 0x01, 0x41, 0x81, 0x01, 0x41]) }
        #expect(throws: WebSocketProtocolError.invalidUTF8) { try decodeAll([0x81, 0x01, 0xFF]) }
    }

    @Test("messages over the limit are rejected, also across fragments")
    func sizeLimit() {
        #expect(throws: WebSocketProtocolError.messageTooLarge(11)) { try decodeAll([0x81, 0x0B] + [UInt8](repeating: 0x41, count: 11), max: 10) }
        #expect(throws: WebSocketProtocolError.messageTooLarge(1 << 40)) { try decodeAll([0x82, 0x7F, 0, 0, 1, 0, 0, 0, 0, 0], max: 10) }
        let fragments: [UInt8] = [0x01, 0x06] + [UInt8](repeating: 0x41, count: 6) + [0x80, 0x06] + [UInt8](repeating: 0x41, count: 6)
        #expect(throws: WebSocketProtocolError.messageTooLarge(12)) { try decodeAll(fragments, max: 10) }
    }
}

@Suite("RFC 6455 opening handshake")
struct WebSocketHandshakeTests {
    private let handshake = WebSocketHandshake(host: "localhost", path: "/v1/ws", subprotocol: "plumb.v1+json", key: "dGhlIHNhbXBsZSBub25jZQ==")

    private func head(_ lines: [String]) -> Data {
        Data(lines.joined(separator: "\r\n").utf8)
    }

    @Test("the accept value matches RFC 6455 §1.3")
    func acceptValue() {
        #expect(WebSocketHandshake.expectedAccept(for: "dGhlIHNhbXBsZSBub25jZQ==") == "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=")
    }

    @Test("the request asks for the path, the subprotocol and no compression")
    func request() {
        let text = String(decoding: handshake.request, as: UTF8.self)
        #expect(text.hasPrefix("GET /v1/ws HTTP/1.1\r\nHost: localhost\r\n"))
        #expect(text.contains("\r\nSec-WebSocket-Protocol: plumb.v1+json\r\n"))
        #expect(text.contains("\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n"))
        #expect(!text.contains("deflate"))
        #expect(text.hasSuffix("\r\n\r\n"))
        #expect(WebSocketHandshake(host: "h", path: "/", subprotocol: "p").key.count == 24)
    }

    @Test("a valid 101 response passes; headers are case-insensitive")
    func validResponse() throws {
        try handshake.validate(head: head([
            "HTTP/1.1 101 Switching Protocols", "upgrade: WebSocket", "Connection: keep-alive, Upgrade",
            "Sec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo=", "sec-websocket-protocol: plumb.v1+json",
        ]))
    }

    @Test("wrong status, accept or subprotocol is refused")
    func refusals() {
        #expect(throws: WebSocketHandshakeError.rejected(status: 404)) { try handshake.validate(head: head(["HTTP/1.1 404 Not Found", "Content-Length: 0"])) }
        #expect(throws: WebSocketHandshakeError.invalidUpgrade("sec-websocket-accept")) {
            try handshake.validate(head: head(["HTTP/1.1 101 Switching Protocols", "Upgrade: websocket", "Connection: Upgrade", "Sec-WebSocket-Accept: nope"]))
        }
        #expect(throws: WebSocketHandshakeError.subprotocolMismatch(nil)) {
            try handshake.validate(head: head([
                "HTTP/1.1 101 Switching Protocols",
                "Upgrade: websocket",
                "Connection: Upgrade",
                "Sec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo="
            ]))
        }
        #expect(throws: WebSocketHandshakeError.malformedResponse) { try handshake.validate(head: head(["SSH-2.0-OpenSSH"])) }
    }

    @Test("the head is split from the first frame bytes")
    func splitHead() throws {
        #expect(try WebSocketHandshake.splitHead(Data("HTTP/1.1 101 OK\r\nA: b\r\n".utf8)) == nil)
        let split = try #require(try WebSocketHandshake.splitHead(Data("HTTP/1.1 101 OK\r\nA: b\r\n\r\n".utf8) + Data([0x81, 0x00])))
        #expect(split.head == Data("HTTP/1.1 101 OK\r\nA: b".utf8))
        #expect(split.rest == Data([0x81, 0x00]))
        #expect(throws: WebSocketHandshakeError.malformedResponse) { try WebSocketHandshake.splitHead(Data(count: WebSocketHandshake.maxResponseBytes + 1)) }
    }
}

@Suite("reconnect back-off")
struct ReconnectPolicyTests {
    @Test("0.5 s doubling to 30 s (AM1 5.3)")
    func doubling() {
        let policy = ReconnectPolicy()
        let delays = (1 ... 9).map { policy.delay(forAttempt: $0, unit: 0.5) }
        #expect(delays == [.milliseconds(500), .seconds(1), .seconds(2), .seconds(4), .seconds(8), .seconds(16), .seconds(30), .seconds(30), .seconds(30)])
        #expect(policy.delay(forAttempt: 10000, unit: 0.5) == .seconds(30))
    }

    @Test("jitter spreads ±20% and never passes the maximum")
    func jitter() {
        let policy = ReconnectPolicy()
        #expect(policy.delay(forAttempt: 1, unit: 0) == .milliseconds(400))
        #expect(policy.delay(forAttempt: 1, unit: 1) == .milliseconds(600))
        #expect(policy.delay(forAttempt: 8, unit: 1) == .seconds(30))
        for attempt in 1 ... 12 {
            let delay = policy.delay(forAttempt: attempt)
            #expect(delay >= .milliseconds(400) && delay <= .seconds(30))
        }
    }
}

import Foundation

/// RFC 6455 opcodes.
public enum WebSocketOpcode: UInt8, Sendable {
    case continuation = 0x0
    case text = 0x1
    case binary = 0x2
    case close = 0x8
    case ping = 0x9
    case pong = 0xA

    var isControl: Bool { rawValue & 0x8 != 0 }
}

/// One frame as it travels on the wire (payload already unmasked).
public struct WebSocketFrame: Equatable, Sendable {
    public var fin: Bool
    public var opcode: WebSocketOpcode
    public var payload: Data

    public init(fin: Bool = true, opcode: WebSocketOpcode, payload: Data) {
        self.fin = fin
        self.opcode = opcode
        self.payload = payload
    }
}

/// A violation of RFC 6455 by the peer, or a message over the size limit.
public enum WebSocketProtocolError: Error, Equatable, Sendable {
    case reservedBitsSet
    case unknownOpcode(UInt8)
    case maskedServerFrame
    case fragmentedControlFrame
    case controlFrameTooLong(Int)
    case messageTooLarge(Int)
    case unexpectedContinuation
    case expectedContinuation
    case invalidUTF8
    case invalidClosePayload
}

/// Client-side frame encoding: every client frame is masked (RFC 6455 §5.3).
public enum WebSocketFrameEncoder {
    /// Encodes one frame with the given 4-byte masking key.
    public static func encode(_ frame: WebSocketFrame, maskKey: (UInt8, UInt8, UInt8, UInt8)) -> Data {
        let count = frame.payload.count
        var out = Data(capacity: count + 14)
        out.append((frame.fin ? 0x80 : 0) | frame.opcode.rawValue)
        switch count {
        case 0 ... 125:
            out.append(0x80 | UInt8(count))
        case 126 ... 0xFFFF:
            out.append(0x80 | 126)
            out.append(UInt8(count >> 8))
            out.append(UInt8(count & 0xFF))
        default:
            out.append(0x80 | 127)
            for shift in stride(from: 56, through: 0, by: -8) {
                out.append(UInt8((UInt64(count) >> UInt64(shift)) & 0xFF))
            }
        }
        let key = [maskKey.0, maskKey.1, maskKey.2, maskKey.3]
        out.append(contentsOf: key)
        var masked = [UInt8](frame.payload)
        for index in masked.indices {
            masked[index] ^= key[index & 3]
        }
        out.append(contentsOf: masked)
        return out
    }

    /// Encodes one frame with a fresh random masking key.
    public static func encode(_ frame: WebSocketFrame) -> Data {
        var generator = SystemRandomNumberGenerator()
        let bits = generator.next() as UInt32
        return encode(frame, maskKey: (UInt8(bits >> 24), UInt8((bits >> 16) & 0xFF), UInt8((bits >> 8) & 0xFF), UInt8(bits & 0xFF)))
    }
}

/// Incremental decoding of server frames: feed bytes as they arrive, take whole frames out.
public struct WebSocketFrameDecoder: Sendable {
    private var buffer = Data()
    private let maxPayloadBytes: Int

    public init(maxPayloadBytes: Int) {
        self.maxPayloadBytes = maxPayloadBytes
    }

    public mutating func append(_ data: Data) {
        buffer.append(data)
    }

    /// The next complete frame, or nil if more bytes are needed.
    public mutating func nextFrame() throws(WebSocketProtocolError) -> WebSocketFrame? {
        let bytes = buffer
        guard bytes.count >= 2 else { return nil }
        let start = bytes.startIndex
        let first = bytes[start]
        let second = bytes[start + 1]
        guard first & 0x70 == 0 else { throw .reservedBitsSet }
        guard let opcode = WebSocketOpcode(rawValue: first & 0x0F) else { throw .unknownOpcode(first & 0x0F) }
        guard second & 0x80 == 0 else { throw .maskedServerFrame }
        let fin = first & 0x80 != 0
        var headerLength = 2
        var length = Int(second & 0x7F)
        if length == 126 {
            guard bytes.count >= 4 else { return nil }
            length = Int(bytes[start + 2]) << 8 | Int(bytes[start + 3])
            headerLength = 4
        } else if length == 127 {
            guard bytes.count >= 10 else { return nil }
            var value: UInt64 = 0
            for offset in 2 ..< 10 {
                value = value << 8 | UInt64(bytes[start + offset])
            }
            guard value <= UInt64(maxPayloadBytes) else { throw .messageTooLarge(Int(clamping: value)) }
            length = Int(value)
            headerLength = 10
        }
        if opcode.isControl {
            guard fin else { throw .fragmentedControlFrame }
            guard length <= 125 else { throw .controlFrameTooLong(length) }
        }
        guard length <= maxPayloadBytes else { throw .messageTooLarge(length) }
        guard bytes.count >= headerLength + length else { return nil }
        let payloadStart = start + headerLength
        let payload = Data(bytes[payloadStart ..< payloadStart + length])
        buffer = Data(bytes[(payloadStart + length)...])
        return WebSocketFrame(fin: fin, opcode: opcode, payload: payload)
    }
}

/// What the reader hands up once frames are reassembled.
public enum WebSocketEvent: Equatable, Sendable {
    case text(String)
    case binary(Data)
    case ping(Data)
    case pong(Data)
    /// The peer's close frame: its code (nil when the frame had no body) and reason.
    case close(code: UInt16?, reason: String)
}

/// Joins fragmented data frames into messages and checks the message rules (RFC 6455 §5.4, §5.5.1, §8.1).
public struct WebSocketMessageAssembler: Sendable {
    private var partialOpcode: WebSocketOpcode?
    private var partial = Data()
    private let maxMessageBytes: Int

    public init(maxMessageBytes: Int) {
        self.maxMessageBytes = maxMessageBytes
    }

    /// Takes one frame; returns an event when a message or control frame is complete.
    public mutating func take(_ frame: WebSocketFrame) throws(WebSocketProtocolError) -> WebSocketEvent? {
        switch frame.opcode {
        case .ping:
            return .ping(frame.payload)
        case .pong:
            return .pong(frame.payload)
        case .close:
            return try Self.closeEvent(frame.payload)
        case .text, .binary:
            guard partialOpcode == nil else { throw .expectedContinuation }
            if frame.fin {
                return try Self.message(frame.opcode, frame.payload)
            }
            partialOpcode = frame.opcode
            partial = frame.payload
            return nil
        case .continuation:
            guard let opcode = partialOpcode else { throw .unexpectedContinuation }
            guard partial.count + frame.payload.count <= maxMessageBytes else {
                throw .messageTooLarge(partial.count + frame.payload.count)
            }
            partial.append(frame.payload)
            guard frame.fin else { return nil }
            let whole = partial
            partialOpcode = nil
            partial = Data()
            return try Self.message(opcode, whole)
        }
    }

    private static func message(_ opcode: WebSocketOpcode, _ payload: Data) throws(WebSocketProtocolError) -> WebSocketEvent {
        guard opcode == .text else { return .binary(payload) }
        guard let text = String(validating: payload, as: UTF8.self) else { throw .invalidUTF8 }
        return .text(text)
    }

    private static func closeEvent(_ payload: Data) throws(WebSocketProtocolError) -> WebSocketEvent {
        if payload.isEmpty {
            return .close(code: nil, reason: "")
        }
        guard payload.count >= 2 else { throw .invalidClosePayload }
        let start = payload.startIndex
        let code = UInt16(payload[start]) << 8 | UInt16(payload[start + 1])
        guard let reason = String(validating: payload.dropFirst(2), as: UTF8.self) else { throw .invalidUTF8 }
        return .close(code: code, reason: reason)
    }
}

import Foundation
@testable import PlumbClient
import Synchronization

/// A scripted plumb.v1 server on a `FakeByteStream`: it answers the HTTP upgrade, then calls `respond` for every
/// JSON-RPC message the client sends and writes back the texts it returns. Pings are answered unless
/// `answerPings` is false.
final class FakeServer: Sendable {
    struct Message: Sendable {
        let id: String?
        let method: String
        let params: String
    }

    private struct State {
        var processed = 0
        var messages: [Message] = []
        var frames: [WebSocketFrame] = []
        var answerPings = true
        var answerHandshake = true
        var handshakeDone = false
    }

    let stream = FakeByteStream()
    private let state = Mutex(State())
    private let respond: @Sendable (Message) -> [String]
    private let pump = Mutex<Task<Void, Never>?>(nil)

    init(answerHandshake: Bool = true, respond: @escaping @Sendable (Message) -> [String]) {
        self.respond = respond
        state.withLock { $0.answerHandshake = answerHandshake }
        // Weak: a strong capture made a retain cycle (server -> pump task -> server), so deinit never ran, the pump
        // was never cancelled, and every test leaked a task polling every 2 ms until the test process hung.
        let task = Task { [weak self] in
            while !Task.isCancelled {
                guard let self else { return }
                self.step()
                try? await Task.sleep(for: .milliseconds(2))
            }
        }
        pump.withLock { $0 = task }
    }

    deinit {
        pump.withLock { $0 }?.cancel()
    }

    var answerPings: Bool {
        get { state.withLock { $0.answerPings } }
        set { state.withLock { $0.answerPings = newValue } }
    }

    /// Every JSON-RPC message the client sent.
    var messages: [Message] { state.withLock { $0.messages } }
    /// Every WebSocket frame the client sent after the upgrade.
    var frames: [WebSocketFrame] { state.withLock { $0.frames } }

    /// Sends a server text message.
    func push(_ text: String) {
        stream.deliver(Self.serverFrame(.text, Data(text.utf8)))
    }

    func pushFrame(_ opcode: WebSocketOpcode, _ payload: Data = Data()) {
        stream.deliver(Self.serverFrame(opcode, payload))
    }

    private func step() {
        let chunks = stream.sent
        let start = state.withLock { $0.processed }
        guard chunks.count > start else { return }
        for index in start ..< chunks.count {
            state.withLock { $0.processed = index + 1 }
            if !state.withLock({ $0.handshakeDone }) {
                state.withLock { $0.handshakeDone = true }
                answerUpgrade(chunks[index])
                continue
            }
            guard let frame = try? clientFrames([chunks[index]]).first else { continue }
            state.withLock { $0.frames.append(frame) }
            switch frame.opcode {
            case .ping:
                if state.withLock({ $0.answerPings }) {
                    pushFrame(.pong, frame.payload)
                }
            case .text:
                handle(frame.payload)
            default:
                break
            }
        }
    }

    private func answerUpgrade(_ request: Data) {
        guard state.withLock({ $0.answerHandshake }),
              let text = String(data: request, encoding: .utf8),
              let line = text.components(separatedBy: "\r\n").first(where: { $0.hasPrefix("Sec-WebSocket-Key:") }) else { return }
        let key = line.dropFirst("Sec-WebSocket-Key:".count).trimmingCharacters(in: .whitespaces)
        let head = "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
            + "Sec-WebSocket-Accept: \(WebSocketHandshake.expectedAccept(for: key))\r\nSec-WebSocket-Protocol: plumb.v1+json\r\n\r\n"
        stream.deliver(Data(head.utf8))
    }

    private func handle(_ payload: Data) {
        guard let object = try? JSONSerialization.jsonObject(with: payload) as? [String: Any], let method = object["method"] as? String else { return }
        let params = object["params"].flatMap { try? JSONSerialization.data(withJSONObject: $0) }.map { String(decoding: $0, as: UTF8.self) } ?? "{}"
        let message = Message(id: object["id"] as? String, method: method, params: params)
        state.withLock { $0.messages.append(message) }
        for reply in respond(message) {
            push(reply)
        }
    }

    /// An unmasked server frame.
    static func serverFrame(_ opcode: WebSocketOpcode, _ payload: Data) -> Data {
        var out = Data([0x80 | opcode.rawValue])
        switch payload.count {
        case 0 ... 125:
            out.append(UInt8(payload.count))
        case 126 ... 0xFFFF:
            out += [126, UInt8(payload.count >> 8), UInt8(payload.count & 0xFF)]
        default:
            out.append(127)
            for shift in stride(from: 56, through: 0, by: -8) {
                out.append(UInt8((UInt64(payload.count) >> UInt64(shift)) & 0xFF))
            }
        }
        return out + payload
    }
}

/// JSON the fake server writes.
enum FakeWire {
    static func encode(_ value: some Encodable) -> String {
        String(decoding: (try? PlumbCoding.makeEncoder().encode(value)) ?? Data(), as: UTF8.self)
    }

    static func result(_ id: String, _ value: some Encodable) -> String {
        "{\"jsonrpc\":\"2.0\",\"id\":\"\(id)\",\"result\":\(encode(value))}"
    }

    static func error(_ id: String, code: Int64 = -32000, plumbCode: PlumbCode, retryable: Bool) -> String {
        let data = ErrorData(plumbCode: plumbCode, messageKey: "test", retryable: retryable)
        return "{\"jsonrpc\":\"2.0\",\"id\":\"\(id)\",\"error\":\(encode(RPCError(code: code, message: "test", data: data)))}"
    }

    static func notification(_ method: String, _ params: some Encodable) -> String {
        "{\"jsonrpc\":\"2.0\",\"method\":\"\(method)\",\"params\":\(encode(params))}"
    }

    static func welcome(maxInflight: Int64 = 32) -> SessionWelcome {
        SessionWelcome(
            sessionID: "s-1",
            server: ServerInfo(version: "0", build: "test", protocol: PlumbProtocol.version),
            principal: Principal(subjectID: "user:local", kind: .user, display: "Local", orgID: "o", scopes: []),
            account: Account(
                subjectID: "user:local",
                display: "Local",
                org: AccountOrg(id: "o", name: "Personal", plan: "unlimited"),
                features: [:],
                limits: [:],
                billingState: .none
            ),
            limits: SessionLimits(maxFrame: 1_048_576, maxInflight: maxInflight, maxSubscriptions: 1000, ratePerSecond: 1000),
            features: [],
            ops: []
        )
    }

    static func tick(_ n: Int64) -> TopicSnapshot {
        .systemTicks(SystemTicksSnapshot(tick: n))
    }

    static func event(sub: String, seq: Int64, cursor: String) -> SubEventParams {
        SubEventParams(sub: sub, seq: seq, cursor: cursor, data: .systemTickV1(SystemTick(tick: seq, at: Date(timeIntervalSince1970: 0))))
    }
}

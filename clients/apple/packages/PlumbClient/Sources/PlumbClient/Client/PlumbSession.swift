import Foundation

/// One open plumb.v1 session on one WebSocket connection: request ids, results, notifications and the heartbeat
/// (AM1 5.3, 5.4). `PlumbClient` makes a new session for every connection; a session never reconnects.
actor PlumbSession: PlumbTransport {
    private enum Slot {
        /// Sent; the response has not arrived and nobody waits on it yet.
        case sent
        case awaiting(CheckedContinuation<Data, any Error>)
        /// The response arrived before the caller started waiting.
        case done(Result<Data, any Error>)
    }

    /// What the client applies in wire order.
    enum Inbound: Sendable {
        case notification(PlumbServerNotification)
        /// The result of a `subscribe(_:tag:)`, delivered in the same order as the notifications around it, so a
        /// daemon sub id is mapped before its first event and after any reset of an older sub with the same id.
        case subscribed(tag: Int, SubscribeResult)
    }

    /// Server notifications and tagged subscribe results in arrival order. Finishes when the connection ends.
    nonisolated let inbound: AsyncStream<Inbound>
    private let inboundSink: AsyncStream<Inbound>.Continuation
    private let connection: WebSocketConnection
    private let heartbeatInterval: Duration
    private let encoder = PlumbCoding.makeEncoder()
    private let decoder = PlumbCoding.makeDecoder()
    private var nextID = 0
    private var slots: [String: Slot] = [:]
    private var subscribeTags: [String: Int] = [:]
    private var missedPongs = 0
    private var reader: Task<Void, Never>?
    private var heartbeat: Task<Void, Never>?
    private var closeInfo: WebSocketCloseInfo?
    private var closeWaiters: [CheckedContinuation<WebSocketCloseInfo, Never>] = []

    private init(connection: WebSocketConnection, heartbeatInterval: Duration) {
        self.connection = connection
        self.heartbeatInterval = heartbeatInterval
        (inbound, inboundSink) = AsyncStream.makeStream()
    }

    /// Sends `session.hello` and waits for the welcome. On failure the connection is dropped.
    static func open(connection: WebSocketConnection, hello: SessionHelloParams, heartbeatInterval: Duration) async throws -> (PlumbSession, SessionWelcome) {
        let session = PlumbSession(connection: connection, heartbeatInterval: heartbeatInterval)
        await session.startReading()
        do {
            let welcome = try await session.request(method: PlumbMethod.sessionHello, params: hello, as: SessionWelcome.self)
            await session.startHeartbeat()
            return (session, welcome)
        } catch {
            await session.close()
            throw error
        }
    }

    // MARK: PlumbTransport

    func request<Params: Encodable & Sendable, Result: Decodable & Sendable>(
        method: String, params: Params, as resultType: Result.Type
    ) async throws -> Result {
        try await send(method: method, params: params, as: resultType, subscribeTag: nil)
    }

    /// Subscribes; besides returning the result, the session puts it on `inbound` as `.subscribed(tag:_:)`.
    func subscribe(_ params: SubscribeParams, tag: Int) async throws -> SubscribeResult {
        try await send(method: PlumbMethod.subscribe, params: params, as: SubscribeResult.self, subscribeTag: tag)
    }

    private func send<Params: Encodable & Sendable, Result: Decodable & Sendable>(
        method: String, params: Params, as _: Result.Type, subscribeTag: Int?
    ) async throws -> Result {
        try Task.checkCancellation()
        if let closeInfo {
            throw PlumbClientError.connectionLost(closeInfo)
        }
        nextID += 1
        let id = String(nextID)
        let text = try encode(JSONRPC.Request(id: id, method: method, params: params))
        let signpost = PlumbSignposts.beginRequest(method)
        var decoded = false
        defer { PlumbSignposts.endRequest(signpost, ok: decoded) }
        slots[id] = .sent
        subscribeTags[id] = subscribeTag
        let frame: Data = try await withTaskCancellationHandler {
            do {
                try await connection.send(text: text)
            } catch {
                slots[id] = nil
                subscribeTags[id] = nil
                throw closeInfo.map { PlumbClientError.connectionLost($0) } ?? error
            }
            return try await withCheckedThrowingContinuation { continuation in
                switch slots[id] {
                case .sent:
                    slots[id] = .awaiting(continuation)
                case let .done(result):
                    slots[id] = nil
                    continuation.resume(with: result)
                case .awaiting, nil:
                    continuation.resume(throwing: CancellationError())
                }
            }
        } onCancel: {
            Task { await self.cancelRequest(id) }
        }
        PlumbSignposts.response(signpost, bytes: frame.count)
        do {
            let result = try PlumbSignposts.decode(method, bytes: frame.count) {
                try decoder.decode(JSONRPC.ResultBox<Result>.self, from: frame).result
            }
            decoded = true
            return result
        } catch {
            throw PlumbClientError.protocolViolation("\(method) result: \(error)")
        }
    }

    /// Writes a request and returns once its frame is sent. No slot is kept, so the reply is dropped when it arrives.
    /// For requests where only wire order matters (the unsubscribe before a gap refetch's subscribe): a lost reply
    /// must never stall the caller.
    func sendIgnoringReply<Params: Encodable & Sendable>(method: String, params: Params) async throws {
        if let closeInfo {
            throw PlumbClientError.connectionLost(closeInfo)
        }
        nextID += 1
        try await connection.send(text: encode(JSONRPC.Request(id: String(nextID), method: method, params: params)))
    }

    func notify<Params: Encodable & Sendable>(method: String, params: Params) async throws {
        if let closeInfo {
            throw PlumbClientError.connectionLost(closeInfo)
        }
        try await connection.send(text: encode(JSONRPC.Notification(method: method, params: params)))
    }

    // MARK: Lifecycle

    /// Starts the closing handshake; the connection is dropped if the daemon does not answer within 2 s.
    func close() async {
        guard closeInfo == nil else { return }
        await connection.close()
        let connection = connection
        Task {
            try? await Task.sleep(for: .seconds(2))
            await connection.abort(reason: "the closing handshake timed out")
        }
    }

    /// Returns once the connection has ended, with how it ended.
    func waitUntilClosed() async -> WebSocketCloseInfo {
        if let closeInfo {
            return closeInfo
        }
        return await withCheckedContinuation { closeWaiters.append($0) }
    }

    // MARK: Internals

    private func encode(_ value: some Encodable) throws -> String {
        let data = try encoder.encode(value)
        guard data.count <= PlumbProtocol.maxTextFrameBytes else { throw PlumbClientError.requestTooLarge(bytes: data.count) }
        return String(decoding: data, as: UTF8.self)
    }

    private func startReading() {
        reader = Task { await self.readLoop() }
    }

    private func startHeartbeat() {
        let interval = heartbeatInterval
        heartbeat = Task {
            while !Task.isCancelled {
                do {
                    try await Task.sleep(for: interval)
                } catch {
                    return
                }
                await self.beat()
            }
        }
    }

    /// AM1 5.3: a ping every interval; two missed pongs drop the connection.
    private func beat() async {
        guard closeInfo == nil else { return }
        if missedPongs >= 2 {
            await connection.abort(reason: "two missed pongs")
            return
        }
        missedPongs += 1
        try? await connection.sendPing(Data("plumb".utf8))
    }

    private func readLoop() async {
        while true {
            switch await connection.receive() {
            case let .text(text):
                await handle(text)
            case .binary:
                // plumb.v1.0 defines no stream this client asks for, so a binary frame is a protocol fault.
                await connection.close(code: WebSocketConnection.LocalCloseCode.protocolError, reason: "unexpected binary frame")
            case .pong:
                missedPongs = 0
            case let .closed(info):
                finish(info)
                return
            }
        }
    }

    private func handle(_ text: String) async {
        let incoming: JSONRPC.Incoming
        do {
            incoming = try JSONRPC.parse(text, using: decoder)
        } catch {
            await connection.close(code: WebSocketConnection.LocalCloseCode.protocolError, reason: "malformed JSON-RPC message")
            return
        }
        switch incoming {
        case let .result(id, frame):
            if let tag = subscribeTags.removeValue(forKey: id),
               let result = try? decoder.decode(JSONRPC.ResultBox<SubscribeResult>.self, from: frame).result {
                inboundSink.yield(.subscribed(tag: tag, result))
            }
            complete(id, .success(frame))
        case let .error(id, error):
            subscribeTags[id] = nil
            complete(id, .failure(PlumbClientError.rpc(error)))
        case let .notification(method, params):
            // Unknown methods are ignored (forward compatibility). A known one that does not decode is dropped;
            // the subscription's seq check then sees the gap and refetches.
            if let notification = try? PlumbServerNotification.decode(method: method, params: params, using: decoder) {
                inboundSink.yield(.notification(notification))
            }
        case let .request(id, method):
            let reply = MethodNotFound(id: id, error: RPCError(code: Int64(PlumbRPCErrorCode.methodNotFound.rawValue), message: "method not found: \(method)"))
            if let text = try? encode(reply) {
                try? await connection.send(text: text)
            }
        }
    }

    private func complete(_ id: String, _ result: Result<Data, any Error>) {
        switch slots[id] {
        case .sent:
            slots[id] = .done(result)
        case let .awaiting(continuation):
            slots[id] = nil
            continuation.resume(with: result)
        case .done, nil:
            break
        }
    }

    private func cancelRequest(_ id: String) async {
        guard let slot = slots[id] else { return }
        if case .done = slot {
            return
        }
        complete(id, .failure(CancellationError()))
        try? await notify(method: PlumbMethod.cancel, params: CancelParams(id: id))
    }

    private func finish(_ info: WebSocketCloseInfo) {
        guard closeInfo == nil else { return }
        closeInfo = info
        heartbeat?.cancel()
        for id in slots.keys.sorted() {
            complete(id, .failure(PlumbClientError.connectionLost(info)))
        }
        inboundSink.finish()
        let waiters = closeWaiters
        closeWaiters = []
        for waiter in waiters {
            waiter.resume(returning: info)
        }
    }

    private struct MethodNotFound: Encodable {
        let jsonrpc = "2.0"
        let id: String
        let error: RPCError
    }
}

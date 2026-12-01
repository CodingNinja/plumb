import Foundation
@testable import PlumbClient
import Synchronization
import Testing

/// `PlumbClient` against a scripted server over a fake byte stream: the paths a real daemon cannot be made to take
/// on demand (a silent peer, a gap in `seq`, a daemon that accepts the socket and never answers).
@Suite("PlumbClient against a scripted server", .serialized, .timeLimit(.minutes(5)))
struct PlumbClientFakeServerTests {
    private func configuration(heartbeat: Duration = PlumbProtocol.heartbeatInterval, connectTimeout: Duration = .seconds(5)) -> PlumbClientConfiguration {
        PlumbClientConfiguration(
            endpoint: .unix(path: "/unused"),
            client: ClientInfo(name: "plumbclient-tests", version: "1.0", platform: "macos", build: "test"),
            reconnect: ReconnectPolicy(initialDelay: .milliseconds(20), maximumDelay: .milliseconds(100)),
            heartbeatInterval: heartbeat,
            connectTimeout: connectTimeout
        )
    }

    /// A client whose connection attempts take these servers in order; later attempts are refused.
    private func client(_ servers: [FakeServer], heartbeat: Duration = PlumbProtocol.heartbeatInterval, connectTimeout: Duration = .seconds(5)) -> PlumbClient {
        let next = Mutex(0)
        return PlumbClient(configuration: configuration(heartbeat: heartbeat, connectTimeout: connectTimeout)) { _ in
            let index = next.withLock { value -> Int in
                defer { value += 1 }
                return value
            }
            guard index < servers.count else { throw ByteStreamError.unreachable("no more servers") }
            return servers[index].stream
        }
    }

    private static func hello(_ message: FakeServer.Message, maxInflight: Int64 = 32) -> String? {
        message.method == PlumbMethod.sessionHello ? message.id.map { FakeWire.result($0, FakeWire.welcome(maxInflight: maxInflight)) } : nil
    }

    /// Answers hello, and subscribe with `sub-1`, `sub-2`, … at cursor `c0`.
    private func standardServer(maxInflight: Int64 = 32, onOther: @escaping @Sendable (FakeServer.Message) -> [String] = { _ in [] }) -> FakeServer {
        let counter = Mutex(0)
        return FakeServer { message in
            if let welcome = Self.hello(message, maxInflight: maxInflight) {
                return [welcome]
            }
            if message.method == PlumbMethod.subscribe, let id = message.id {
                let n = counter.withLock { value -> Int in
                    value += 1
                    return value
                }
                return [FakeWire.result(id, SubscribeResult(sub: "sub-\(n)", cursor: "c0", snapshot: FakeWire.tick(0)))]
            }
            return onOther(message)
        }
    }

    /// Polls `condition`; returns as soon as it holds. The deadline is generous because land gates run at load 100+
    /// (design/steward/lessons.md rule 9). A cancelled test (its time limit passed) stops waiting at once.
    private func waitUntil(_ what: String, timeout: Duration = .seconds(30), _ condition: () -> Bool) async {
        let deadline = ContinuousClock.now + timeout
        while !condition() {
            if ContinuousClock.now > deadline {
                Issue.record("timed out waiting for \(what)")
                return
            }
            if Task.isCancelled {
                Issue.record("cancelled while waiting for \(what)")
                return
            }
            try? await Task.sleep(for: .milliseconds(5))
        }
    }

    private func firstState(_ client: PlumbClient, _ matches: (PlumbConnectionState) -> Bool) async -> PlumbConnectionState? {
        for await state in await client.states() where matches(state) {
            return state
        }
        return nil
    }

    private func waitingError(_ state: PlumbConnectionState?) -> String? {
        if case let .waitingToReconnect(_, _, lastError)? = state {
            return lastError
        }
        return nil
    }

    @Test("reconnectNow() ends the back-off wait and connects at once")
    func reconnectNowSkipsTheWait() async {
        let attempts = Mutex(0)
        let server = standardServer()
        // A back-off of a minute: only reconnectNow() can make the second attempt happen within the test.
        let configuration = PlumbClientConfiguration(
            endpoint: .unix(path: "/unused"),
            client: ClientInfo(name: "plumbclient-tests", version: "1.0", platform: "macos", build: "test"),
            reconnect: ReconnectPolicy(initialDelay: .seconds(60), maximumDelay: .seconds(60), jitter: 0)
        )
        let client = PlumbClient(configuration: configuration) { _ in
            let attempt = attempts.withLock { value -> Int in
                value += 1
                return value
            }
            guard attempt > 1 else { throw ByteStreamError.unreachable("not yet") }
            return server.stream
        }
        await client.start()
        let waiting = await firstState(client) { waitingError($0) != nil }
        #expect(waiting != nil)
        await client.reconnectNow()
        let connected = await firstState(client) { if case .connected = $0 { true } else { false } }
        #expect(connected != nil)
        await client.stop()
    }

    @Test("a daemon that accepts the socket but never answers the upgrade fails the attempt after connectTimeout")
    func handshakeDeadline() async {
        let silent = FakeServer(answerHandshake: false) { _ in [] }
        let client = client([silent], connectTimeout: .milliseconds(150))
        await client.start()
        let state = await firstState(client) { waitingError($0) != nil }
        #expect(waitingError(state)?.contains("timedOut") == true)
        #expect(silent.stream.isCancelled)
        await client.stop()
    }

    @Test("a daemon that completes the upgrade but never answers session.hello fails the attempt after connectTimeout")
    func helloDeadline() async {
        let mute = FakeServer { _ in [] }
        let client = client([mute], connectTimeout: .milliseconds(150))
        await client.start()
        let state = await firstState(client) { waitingError($0) != nil }
        #expect(waitingError(state)?.contains("timedOut") == true)
        #expect(mute.messages.map(\.method) == [PlumbMethod.sessionHello])
        #expect(mute.stream.isCancelled)
        await client.stop()
    }

    @Test("stop() while the session is opening leaves the client stopped and the connection closed")
    func stopDuringOpen() async {
        let mute = FakeServer { _ in [] }
        let client = client([mute])
        await client.start()
        await waitUntil("hello") { !mute.messages.isEmpty }
        await client.stop()
        #expect(await client.state == .stopped(.requested))
        await waitUntil("the stream to be torn down") { mute.stream.isCancelled }
    }

    @Test("a gap in seq unsubscribes, resubscribes from the cursor and yields a fresh snapshot")
    func gapRefetch() async throws {
        let server = standardServer()
        let client = client([server])
        var updates: [PlumbSubscriptionUpdate] = []
        for try await update in await client.subscribe(.systemTicks(SystemTicksParams())) {
            updates.append(update)
            switch updates.count {
            case 1:
                server.push(FakeWire.notification(PlumbMethod.subEvent, FakeWire.event(sub: "sub-1", seq: 1, cursor: "c1")))
                server.push(FakeWire.notification(PlumbMethod.subEvent, FakeWire.event(sub: "sub-1", seq: 3, cursor: "c3")))
            case 3:
                break
            default:
                continue
            }
            if updates.count == 3 {
                break
            }
        }
        guard updates.count == 3, case .snapshot = updates[0], case let .event(event) = updates[1], case .snapshot = updates[2] else {
            Issue.record("unexpected updates: \(updates)")
            return
        }
        #expect(event.seq == 1)
        let methods = server.messages.map(\.method)
        #expect(methods == [PlumbMethod.sessionHello, PlumbMethod.subscribe, PlumbMethod.unsubscribe, PlumbMethod.subscribe])
        let resubscribe = try #require(server.messages.last)
        #expect(resubscribe.params.contains("\"cursor\":\"c1\""), "resubscribes from the last applied cursor: \(resubscribe.params)")
        await client.stop()
    }

    @Test("two missed pongs drop the connection")
    func missedPongs() async {
        let server = standardServer()
        let client = client([server], heartbeat: .milliseconds(40))
        server.answerPings = false
        await client.start()
        let state = await firstState(client) { waitingError($0) != nil }
        #expect(state != nil)
        let pings = server.frames.filter { $0.opcode == .ping }.count
        #expect(pings == 2, "two unanswered pings, then the third interval aborts")
        #expect(server.stream.isCancelled)
        await client.stop()
    }

    @Test("a cancelled request sends $/cancel with its id")
    func cancelFrame() async throws {
        let server = standardServer()
        let client = client([server])
        let call = Task { try await client.api.systemPing(SystemPingParams(nonce: "slow")) }
        await waitUntil("the ping request") { server.messages.contains { $0.method == PlumbMethod.systemPing } }
        let pingID = try #require(server.messages.first { $0.method == PlumbMethod.systemPing }?.id)
        call.cancel()
        await #expect(throws: CancellationError.self) { _ = try await call.value }
        await waitUntil("$/cancel") { server.messages.contains { $0.method == PlumbMethod.cancel } }
        let cancel = try #require(server.messages.first { $0.method == PlumbMethod.cancel })
        #expect(cancel.id == nil)
        #expect(cancel.params.contains("\"id\":\"\(pingID)\""))
        await client.stop()
    }

    @Test("a request from the daemon is answered with -32601")
    func serverRequest() async throws {
        let server = standardServer()
        let client = client([server])
        await client.start()
        _ = await firstState(client) {
            if case .connected = $0 {
                true
            } else {
                false
            }
        }
        server.push("{\"jsonrpc\":\"2.0\",\"id\":\"srv-1\",\"method\":\"do.something\"}")
        await waitUntil("the reply") { server.frames.contains { String(decoding: $0.payload, as: UTF8.self).contains("srv-1") } }
        let reply = try #require(server.frames.first { String(decoding: $0.payload, as: UTF8.self).contains("srv-1") })
        let text = String(decoding: reply.payload, as: UTF8.self)
        #expect(text.contains("\"code\":-32601"))
        #expect(text.contains("\"id\":\"srv-1\""))
        await client.stop()
    }

    @Test("a binary frame closes the connection with 1002")
    func binaryFrame() async throws {
        let server = standardServer()
        let client = client([server])
        await client.start()
        _ = await firstState(client) {
            if case .connected = $0 {
                true
            } else {
                false
            }
        }
        server.pushFrame(.binary, Data([1, 2, 3]))
        await waitUntil("the close frame") { server.frames.contains { $0.opcode == .close } }
        let close = try #require(server.frames.first { $0.opcode == .close })
        #expect(Array(close.payload.prefix(2)) == [0x03, 0xEA])
        await client.stop()
    }

    @Test("a rate_limited subscribe is retried with back-off instead of ending the subscription")
    func retryableSubscribe() async throws {
        let attempts = Mutex(0)
        let server = FakeServer { message in
            if let welcome = Self.hello(message) {
                return [welcome]
            }
            guard message.method == PlumbMethod.subscribe, let id = message.id else { return [] }
            let attempt = attempts.withLock { value -> Int in
                value += 1
                return value
            }
            if attempt <= 2 {
                return [FakeWire.error(id, plumbCode: .rateLimited, retryable: true)]
            }
            return [FakeWire.result(id, SubscribeResult(sub: "sub-1", cursor: "c0", snapshot: FakeWire.tick(7)))]
        }
        let client = client([server])
        var first: PlumbSubscriptionUpdate?
        for try await update in await client.subscribe(.systemTicks(SystemTicksParams())) {
            first = update
            break
        }
        guard case let .snapshot(result)? = first else {
            Issue.record("expected a snapshot, got \(String(describing: first))")
            return
        }
        #expect(result.sub == "sub-1")
        #expect(attempts.withLock { $0 } == 3)
        await client.stop()
    }

    @Test("a refused subscribe that is not retryable ends the subscription with the error")
    func fatalSubscribe() async throws {
        let server = FakeServer { message in
            if let welcome = Self.hello(message) {
                return [welcome]
            }
            guard message.method == PlumbMethod.subscribe, let id = message.id else { return [] }
            return [FakeWire.error(id, plumbCode: .forbidden, retryable: false)]
        }
        let client = client([server])
        await #expect(throws: PlumbClientError.self) {
            for try await _ in await client.subscribe(.systemTicks(SystemTicksParams())) {}
        }
        await client.stop()
    }

    @Test("after a reconnect, subscribes are limited to half of max_inflight at a time", .timeLimit(.minutes(5)))
    func resubscribeWaves() async {
        let count = 6
        let first = standardServer(maxInflight: 4)
        let held = Mutex<[String]>([])
        let second = FakeServer { message in
            if let welcome = Self.hello(message, maxInflight: 4) {
                return [welcome]
            }
            if message.method == PlumbMethod.subscribe, let id = message.id {
                held.withLock { $0.append(id) }
            }
            return []
        }
        let client = client([first, second])
        var streams: [PlumbSubscription] = []
        for _ in 0 ..< count {
            await streams.append(client.subscribe(.systemTicks(SystemTicksParams())))
        }
        let snapshots = Counter()
        let consumers = streams.map { stream in
            Task {
                for try await update in stream {
                    switch update {
                    case .snapshot:
                        snapshots.increment()
                    default:
                        continue
                    }
                }
            }
        }
        await waitUntil("the first snapshots") { snapshots.value == count }
        // The daemon restarts; the new one resets every subscription, so each is subscribed again.
        first.pushFrame(.close, Data([0x11, 0x97]))
        await waitUntil("the second session") { second.messages.contains { $0.method == PlumbMethod.sessionHello } }
        for index in 1 ... count {
            second.push(FakeWire.notification(PlumbMethod.subReset, SubResetParams(sub: "sub-\(index)", reason: .cursorExpired)))
        }
        var answered = 0
        var rounds = 0
        while answered < count, rounds < 20 {
            rounds += 1
            await waitUntil("pending subscribes") { !held.withLock { $0 }.isEmpty }
            try? await Task.sleep(for: .milliseconds(100))
            let pending = held.withLock { value -> [String] in
                defer { value = [] }
                return value
            }
            #expect(pending.count <= 2, "max_inflight 4 allows 2 concurrent subscribes, saw \(pending.count)")
            for id in pending {
                answered += 1
                second.push(FakeWire.result(id, SubscribeResult(sub: "new-\(answered)", cursor: "c9", snapshot: FakeWire.tick(9))))
            }
        }
        #expect(answered == count)
        await waitUntil("the refetched snapshots") { snapshots.value == 2 * count }
        await client.stop()
        for consumer in consumers {
            _ = try? await consumer.value
        }
    }
}

private final class Counter: Sendable {
    private let count = Mutex(0)
    var value: Int { count.withLock { $0 } }
    func increment() {
        count.withLock { $0 += 1 }
    }
}

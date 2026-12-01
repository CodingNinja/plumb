import Foundation
@testable import PlumbClient
import Testing

/// End-to-end against the real plumbd binary over its Unix socket (V59).
@Suite("PlumbClient against plumbd", .serialized, .timeLimit(.minutes(5)))
struct PlumbdIntegrationTests {
    private func configuration(
        _ daemon: Daemon,
        auth: HelloAuth = HelloAuth(kind: .peer),
        heartbeat: Duration = PlumbProtocol.heartbeatInterval
    ) -> PlumbClientConfiguration {
        PlumbClientConfiguration(
            endpoint: .unix(path: daemon.socketPath),
            client: ClientInfo(name: "plumbclient-tests", version: "1.0", platform: "macos", build: "test"),
            auth: auth,
            capabilities: [.openInEditor],
            reconnect: ReconnectPolicy(initialDelay: .milliseconds(50), maximumDelay: .milliseconds(400)),
            heartbeatInterval: heartbeat
        )
    }

    /// Waits for the first state that matches.
    private func waitFor(_ client: PlumbClient, _ matches: (PlumbConnectionState) -> Bool) async -> PlumbConnectionState? {
        for await state in await client.states() where matches(state) {
            return state
        }
        return nil
    }

    private func welcome(of state: PlumbConnectionState?) -> SessionWelcome? {
        if case let .connected(welcome) = state {
            return welcome
        }
        return nil
    }

    @Test("hello, welcome, ping and account.get")
    func helloAndRequests() async throws {
        let daemon = try Daemon()
        try await daemon.start()
        let client = PlumbClient(configuration: configuration(daemon))
        let pong = try await client.api.systemPing(SystemPingParams(nonce: "n-1"))
        #expect(pong.nonce == "n-1")
        let welcome = try #require(await welcome(of: client.state))
        #expect(welcome.server.protocol.hasPrefix("plumb.v1."))
        #expect(welcome.principal.subjectID == "user:local")
        #expect(welcome.ops.contains(PlumbMethod.systemPing))
        let account = try await client.api.accountGet(AccountGetParams())
        #expect(account == welcome.account)
        #expect(account.org.name == "Personal")
        #expect(account.org.plan == "unlimited")
        // Requests run concurrently on one connection.
        let nonces = try await withThrowingTaskGroup(of: String?.self) { group in
            for index in 0 ..< 20 {
                group.addTask { try await client.api.systemPing(SystemPingParams(nonce: "c\(index)")).nonce }
            }
            return try await group.reduce(into: Set<String>()) { $0.insert($1 ?? "") }
        }
        #expect(nonces == Set((0 ..< 20).map { "c\($0)" }))
        await #expect(throws: PlumbClientError.self) {
            _ = try await client.api.accountGet(AccountGetParams(meta: RequestMeta(orgID: "someone-else")))
        }
        await client.stop()
        #expect(await client.state == .stopped(.requested))
        await #expect(throws: PlumbClientError.stopped(.requested)) { _ = try await client.api.systemPing(SystemPingParams()) }
    }

    @Test("a subscription yields the snapshot, then events in seq order")
    func subscription() async throws {
        let daemon = try Daemon()
        try await daemon.start()
        let client = PlumbClient(configuration: configuration(daemon))
        var updates: [PlumbSubscriptionUpdate] = []
        for try await update in await client.subscribe(.systemTicks(SystemTicksParams(intervalMS: 20))) {
            updates.append(update)
            if updates.count == 4 {
                break
            }
        }
        guard case let .snapshot(result) = updates.first else {
            Issue.record("first update is not a snapshot: \(updates)")
            return
        }
        #expect(result.topic == .systemTicks)
        let seqs = updates.dropFirst().compactMap { update -> Int64? in
            if case let .event(event) = update {
                return event.seq
            }
            return nil
        }
        #expect(seqs == [1, 2, 3])
        // Params the daemon refuses end the sequence with its error; so do params that cannot be encoded.
        do {
            for try await _ in await client.subscribe(.systemTicks(SystemTicksParams(intervalMS: 60001))) {}
            Issue.record("the daemon accepted interval_ms 60001")
        } catch let PlumbClientError.rpc(error) {
            #expect(error.data?.plumbCode == .invalidParams)
        }
        await #expect(throws: EncodingError.self) {
            for try await _ in await client.subscribe(.unknown(Topic(rawValue: "no.such.topic"))) {}
        }
        await client.stop()
    }

    @Test("a daemon restart (4503) reconnects at once and resumes the subscription")
    func restartResumes() async throws {
        let daemon = try Daemon()
        try await daemon.start()
        let client = PlumbClient(configuration: configuration(daemon))
        let subscription = await client.subscribe(.systemTicks(SystemTicksParams(intervalMS: 20)))
        var iterator = subscription.makeAsyncIterator()
        guard case .snapshot = try await iterator.next() else {
            Issue.record("expected a snapshot first")
            return
        }
        guard case .event = try await iterator.next() else {
            Issue.record("expected an event")
            return
        }
        let first = try #require(await welcome(of: client.state))
        await daemon.terminate()
        try await daemon.start()
        // Events still queued from the old session may come first; then the resumed subscription is reset,
        // because plumbd keeps no tick history, and refetched.
        var sawReset = false
        var sawSnapshot = false
        while !sawSnapshot {
            switch try await iterator.next() {
            case let .reset(reason):
                #expect(reason == .cursorExpired)
                sawReset = true
            case .snapshot:
                sawSnapshot = true
            case .event:
                #expect(!sawReset, "no event between the reset and the new snapshot")
            case nil:
                Issue.record("the subscription ended")
                return
            }
        }
        #expect(sawReset, "the hello carried resume, so plumbd answered it with sub.reset")
        guard case let .event(event) = try await iterator.next() else {
            Issue.record("expected events after the new snapshot")
            return
        }
        #expect(event.seq == 1)
        let second = try #require(await welcome(of: client.state))
        #expect(second.sessionID != first.sessionID)
        await client.stop()
    }

    @Test("a killed daemon is retried with back-off until it is back")
    func backOffUntilBack() async throws {
        let daemon = try Daemon()
        try await daemon.start()
        let client = PlumbClient(configuration: configuration(daemon))
        _ = try await client.api.systemPing(SystemPingParams())
        let first = try #require(await welcome(of: client.state))
        let states = await client.states()
        await daemon.kill()
        var waits: [PlumbConnectionState] = []
        var reconnected: SessionWelcome?
        let restart = Task {
            try await Task.sleep(for: .milliseconds(800))
            try await daemon.start()
        }
        for await state in states {
            if case .waitingToReconnect = state {
                waits.append(state)
            }
            if let welcome = welcome(of: state), welcome.sessionID != first.sessionID {
                reconnected = welcome
                break
            }
        }
        try await restart.value
        #expect(reconnected != nil)
        let attempts = waits.compactMap { state -> Int? in
            if case let .waitingToReconnect(attempt, _, _) = state {
                return attempt
            }
            return nil
        }
        #expect(attempts.count >= 2, "several attempts while the daemon was down: \(attempts)")
        #expect(attempts == Array(1 ... attempts.count))
        let pong = try await client.api.systemPing(SystemPingParams(nonce: "after"))
        #expect(pong.nonce == "after")
        await client.stop()
    }

    @Test("a request waits for the daemon to come up")
    func requestWaitsForSession() async throws {
        let daemon = try Daemon()
        let client = PlumbClient(configuration: configuration(daemon))
        let ping = Task { try await client.api.systemPing(SystemPingParams(nonce: "early")) }
        try await Task.sleep(for: .milliseconds(200))
        try await daemon.start()
        #expect(try await ping.value.nonce == "early")
        await client.stop()
    }

    @Test("a refused hello (4401) stops the client instead of retrying")
    func refusedStops() async throws {
        let daemon = try Daemon()
        try await daemon.start()
        let client = PlumbClient(configuration: configuration(daemon, auth: HelloAuth(kind: .token, token: "plb_x")))
        do {
            _ = try await client.api.systemPing(SystemPingParams())
            Issue.record("a token hello on the local door was accepted")
        } catch let PlumbClientError.stopped(.refused(code, _)) {
            #expect(code == 4401)
        }
        guard case .stopped(.refused(code: 4401, reason: _)) = await client.state else {
            await Issue.record("expected stopped(refused 4401), got \(client.state)")
            return
        }
    }

    @Test("the client's heartbeat keeps a quiet session open")
    func heartbeat() async throws {
        let daemon = try Daemon()
        try await daemon.start()
        let client = PlumbClient(configuration: configuration(daemon, heartbeat: .milliseconds(50)))
        _ = try await client.api.systemPing(SystemPingParams())
        let first = try #require(await welcome(of: client.state))
        try await Task.sleep(for: .milliseconds(600))
        #expect(await welcome(of: client.state)?.sessionID == first.sessionID, "pongs arrived, so the session stayed")
        await client.stop()
    }
}

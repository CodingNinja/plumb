import Foundation
import Synchronization

/// The plumb.v1 client: connects to `plumbd`, says hello, reconnects with back-off and resumes subscriptions
/// (AM1 5.3, 5.5, 7). Requests wait for a session; a request in flight when the connection drops fails with
/// `PlumbClientError.connectionLost` and is not resent.
///
///     let client = PlumbClient(configuration: …)
///     let pong = try await client.api.systemPing(SystemPingParams(nonce: "n"))
///     for try await update in await client.subscribe(.systemTicks(SystemTicksParams())) { … }
public actor PlumbClient: PlumbTransport {
    private struct Subscription {
        let params: TopicParams
        let sink: PlumbSubscription.Continuation
        /// The last durable position seen; sent again on resubscribe and resume.
        var cursor: String?
        /// The daemon's id for this subscription on the current session, or the previous session's id while a
        /// resume is pending.
        var serverSub: String?
        /// The last `seq` applied; nil accepts any first `seq` (a resumed subscription continues the old count).
        var lastSeq: Int64?
        var subscribing = false
    }

    public let configuration: PlumbClientConfiguration
    private var runner: Task<Void, Never>?
    /// The sleep of the back-off in progress; `reconnectNow()` cancels it to end the wait early.
    private var backOffSleep: Task<Void, Never>?
    private var session: PlumbSession?
    private var sessionID: String?
    private var current: PlumbConnectionState = .idle
    private var observers: [UUID: AsyncStream<PlumbConnectionState>.Continuation] = [:]
    private var sessionWaiters: [UUID: CheckedContinuation<PlumbSession, any Error>] = [:]
    private var subscriptions: [Int: Subscription] = [:]
    private var nextLocalID = 0
    /// Daemon sub id on the current session → local subscription.
    private var localIDs: [String: Int] = [:]
    /// At most this many subscribes are in flight at once (half of `welcome.limits.maxInflight`).
    private var bindLimit = 16
    private var activeBinds = 0
    private var bindWaiters: [CheckedContinuation<Void, Never>] = []

    /// Opens the byte stream for one connection attempt. Tests supply their own.
    typealias StreamFactory = @Sendable (PlumbClientConfiguration) async throws -> any ByteStream
    private let openStream: StreamFactory

    public init(configuration: PlumbClientConfiguration) {
        self.init(configuration: configuration, openStream: Self.nativeStream)
    }

    init(configuration: PlumbClientConfiguration, openStream: @escaping StreamFactory) {
        self.configuration = configuration
        self.openStream = openStream
    }

    private static let nativeStream: StreamFactory = { configuration in
        switch configuration.endpoint {
        case let .unix(path):
            try await NWByteStream.connect(unixPath: path, timeout: configuration.connectTimeout)
        }
    }

    /// The typed calls of the catalogue, over this client.
    public nonisolated var api: PlumbV1Client { PlumbV1Client(transport: self) }

    /// The current connection state.
    public var state: PlumbConnectionState { current }

    /// The current state, then every change. Ends when the client stops.
    public func states() -> AsyncStream<PlumbConnectionState> {
        let (stream, sink) = AsyncStream<PlumbConnectionState>.makeStream()
        sink.yield(current)
        if case .stopped = current {
            sink.finish()
            return stream
        }
        let id = UUID()
        observers[id] = sink
        sink.onTermination = { _ in Task { await self.removeObserver(id) } }
        return stream
    }

    /// Starts connecting. Requests and subscriptions start the client themselves; calling it again does nothing.
    public func start() {
        guard runner == nil, !isStopped else { return }
        runner = Task { await self.run() }
    }

    /// Ends the wait before the next attempt and tries at once (the user asked to reconnect). Does nothing while an
    /// attempt is already under way, while connected, or after the client stopped; the attempt count is kept.
    public func reconnectNow() {
        backOffSleep?.cancel()
    }

    /// Closes the session and stops reconnecting. Subscriptions end; waiting requests fail with `.stopped`.
    public func stop() async {
        guard !isStopped else { return }
        runner?.cancel()
        runner = nil
        let open = session
        session = nil
        stopForGood(.requested)
        await open?.close()
    }

    // MARK: PlumbTransport

    public func request<Params: Encodable & Sendable, Result: Decodable & Sendable>(
        method: String, params: Params, as resultType: Result.Type
    ) async throws -> Result {
        try await connectedSession().request(method: method, params: params, as: resultType)
    }

    public func notify<Params: Encodable & Sendable>(method: String, params: Params) async throws {
        try await connectedSession().notify(method: method, params: params)
    }

    // MARK: Subscriptions

    /// Subscribes to a topic. The sequence yields the snapshot first, then events; it survives reconnects.
    public func subscribe(_ params: TopicParams, cursor: String? = nil) -> PlumbSubscription {
        let (stream, sink) = PlumbSubscription.makeStream()
        if case let .stopped(reason) = current {
            sink.finish(throwing: reason == .requested ? nil : PlumbClientError.stopped(reason))
            return stream
        }
        nextLocalID += 1
        let local = nextLocalID
        subscriptions[local] = Subscription(params: params, sink: sink, cursor: cursor)
        sink.onTermination = { _ in Task { await self.endSubscription(local) } }
        start()
        if let session {
            Task { await self.bind(local, on: session) }
        }
        return stream
    }

    // MARK: Connection cycle

    private var isStopped: Bool {
        if case .stopped = current {
            return true
        }
        return false
    }

    private func run() async {
        var failures = 0
        while !Task.isCancelled {
            setState(.connecting(attempt: failures + 1))
            let opened: (PlumbSession, SessionWelcome)
            do {
                opened = try await openSession()
            } catch let PlumbClientError.stopped(reason) {
                stopForGood(reason)
                return
            } catch {
                failures += 1
                guard await backOff(attempt: failures, after: error) else { return }
                continue
            }
            let (session, welcome) = opened
            // stop() may have run while the session was opening; it could not close a session it did not hold yet.
            guard !Task.isCancelled, !isStopped else {
                await session.close()
                return
            }
            failures = 0
            attach(session, welcome: welcome)
            for await inbound in session.inbound {
                switch inbound {
                case let .notification(notification):
                    handle(notification, on: session)
                case let .subscribed(local, result):
                    install(result, for: local, on: session)
                }
            }
            let info = await session.waitUntilClosed()
            detach(session)
            guard !Task.isCancelled else { return }
            if let code = info.code, let close = PlumbCloseCode(rawValue: Int(code)) {
                if close.isFatal {
                    stopForGood(.refused(code: code, reason: info.reason))
                    return
                }
                if close == .daemonRestarting {
                    continue
                }
            }
            failures = 1
            guard await backOff(attempt: failures, after: PlumbClientError.connectionLost(info)) else { return }
        }
    }

    /// Sleeps before the next attempt; false if the client was stopped meanwhile.
    private func backOff(attempt: Int, after error: any Error) async -> Bool {
        guard !Task.isCancelled else { return false }
        let delay = configuration.reconnect.delay(forAttempt: attempt)
        setState(.waitingToReconnect(attempt: attempt, delay: delay, lastError: "\(error)"))
        // The sleep runs in its own task so `reconnectNow()` can end it without cancelling the runner.
        let sleep = Task<Void, Never> {
            do { try await Task.sleep(for: delay) } catch {}
        }
        backOffSleep = sleep
        await withTaskCancellationHandler { await sleep.value } onCancel: { sleep.cancel() }
        backOffSleep = nil
        return !Task.isCancelled
    }

    private func openSession() async throws -> (PlumbSession, SessionWelcome) {
        let stream = try await openStream(configuration)
        let hello = SessionHelloParams(
            client: configuration.client,
            auth: configuration.auth,
            resume: resumeRequest(),
            want: HelloWant(opsVersion: PlumbProtocol.version, features: configuration.features),
            capabilities: configuration.capabilities
        )
        let heartbeatInterval = configuration.heartbeatInterval
        return try await Self.withDeadline(configuration.connectTimeout, stream: stream) {
            try await Self.establish(on: stream, hello: hello, heartbeatInterval: heartbeatInterval)
        }
    }

    /// The WebSocket handshake and `session.hello` on an open stream.
    private static func establish(
        on stream: any ByteStream,
        hello: SessionHelloParams,
        heartbeatInterval: Duration
    ) async throws -> (PlumbSession, SessionWelcome) {
        let handshake = WebSocketHandshake(host: "localhost", path: PlumbProtocol.path, subprotocol: PlumbProtocol.subprotocol)
        let connection = try await WebSocketConnection.open(stream: stream, handshake: handshake, maxMessageBytes: PlumbProtocol.maxTextFrameBytes)
        do {
            return try await PlumbSession.open(connection: connection, hello: hello, heartbeatInterval: heartbeatInterval)
        } catch let PlumbClientError.rpc(error) {
            throw PlumbClientError.stopped(.helloRejected(error))
        } catch let PlumbClientError.connectionLost(info) {
            if let code = info.code, let close = PlumbCloseCode(rawValue: Int(code)), close.isFatal {
                throw PlumbClientError.stopped(.refused(code: code, reason: info.reason))
            }
            throw PlumbClientError.connectionLost(info)
        }
    }

    /// Runs `work` (handshake and hello) against a deadline. A daemon that accepted the socket but never answers
    /// (stopped, deadlocked) fails the attempt with `ByteStreamError.timedOut`, which goes through back-off.
    private static func withDeadline(
        _ timeout: Duration, stream: any ByteStream,
        _ work: @escaping @Sendable () async throws -> (PlumbSession, SessionWelcome)
    ) async throws -> (PlumbSession, SessionWelcome) {
        enum Outcome: Sendable {
            case opened(PlumbSession, SessionWelcome)
            case timedOut
        }
        // Set before the deadline cancels the stream. Cancelling makes `work` throw too (cancelled, connectionLost),
        // and that error can reach `group.next()` before `.timedOut` does; the flag keeps the outcome `timedOut`.
        let deadlinePassed = DeadlineFlag()
        return try await withTaskCancellationHandler {
            try await withThrowingTaskGroup(of: Outcome.self) { group in
                group.addTask {
                    let (session, welcome) = try await work()
                    return .opened(session, welcome)
                }
                group.addTask {
                    try await Task.sleep(for: timeout)
                    deadlinePassed.value.store(true, ordering: .sequentiallyConsistent)
                    stream.cancel()
                    return .timedOut
                }
                defer { group.cancelAll() }
                let first: Outcome?
                do {
                    first = try await group.next()
                } catch where deadlinePassed.value.load(ordering: .sequentiallyConsistent) {
                    throw ByteStreamError.timedOut
                }
                switch first {
                case let .opened(session, welcome):
                    return (session, welcome)
                case .timedOut, nil:
                    // Cancelling the stream ends `work`; one that finished in the same instant is closed.
                    while let late = try? await group.next() {
                        if case let .opened(session, _) = late {
                            await session.close()
                        }
                    }
                    throw ByteStreamError.timedOut
                }
            }
        } onCancel: {
            stream.cancel()
        }
    }

    /// `hello.resume`: the previous session and every subscription it had with a cursor (AM1 5.3, 5.5).
    private func resumeRequest() -> HelloResume? {
        guard let sessionID else { return nil }
        let resumable = subscriptions.keys.sorted().compactMap { local -> ResumeSubscription? in
            guard let sub = subscriptions[local], let serverSub = sub.serverSub, let cursor = sub.cursor else { return nil }
            return ResumeSubscription(sub: serverSub, topic: sub.params.topic, cursor: cursor)
        }
        return HelloResume(sessionID: sessionID, subscriptions: resumable)
    }

    private func attach(_ session: PlumbSession, welcome: SessionWelcome) {
        self.session = session
        sessionID = welcome.sessionID
        // Resumed subscriptions keep their old daemon ids: the daemon either replays under them or resets them.
        for local in subscriptions.keys.sorted() {
            guard let serverSub = subscriptions[local]?.serverSub else { continue }
            localIDs[serverSub] = local
            subscriptions[local]?.lastSeq = nil
        }
        setState(.connected(welcome))
        let waiters = sessionWaiters
        sessionWaiters = [:]
        for waiter in waiters.values {
            waiter.resume(returning: session)
        }
        // The daemon answers more than max_inflight concurrent requests with rate_limited, so subscribes run in
        // waves that leave half of the allowance to the app's own requests.
        bindLimit = max(1, Int(min(welcome.limits.maxInflight, 1024)) / 2)
        for local in subscriptions.keys.sorted() where subscriptions[local]?.serverSub == nil {
            Task { await self.bind(local, on: session) }
        }
    }

    private func detach(_ session: PlumbSession) {
        guard self.session === session else { return }
        self.session = nil
        localIDs = [:]
        for local in subscriptions.keys {
            subscriptions[local]?.subscribing = false
        }
    }

    private func connectedSession() async throws -> PlumbSession {
        if case let .stopped(reason) = current {
            throw PlumbClientError.stopped(reason)
        }
        if let session {
            return session
        }
        start()
        let id = UUID()
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { continuation in
                if Task.isCancelled {
                    continuation.resume(throwing: CancellationError())
                } else if case let .stopped(reason) = current {
                    continuation.resume(throwing: PlumbClientError.stopped(reason))
                } else if let session {
                    continuation.resume(returning: session)
                } else {
                    sessionWaiters[id] = continuation
                }
            }
        } onCancel: {
            Task { await self.cancelWaiter(id) }
        }
    }

    private func cancelWaiter(_ id: UUID) {
        sessionWaiters.removeValue(forKey: id)?.resume(throwing: CancellationError())
    }

    private func setState(_ state: PlumbConnectionState) {
        current = state
        for observer in observers.values {
            observer.yield(state)
        }
    }

    private func removeObserver(_ id: UUID) {
        observers[id] = nil
    }

    private func stopForGood(_ reason: PlumbStopReason) {
        guard !isStopped else { return }
        setState(.stopped(reason))
        for observer in observers.values {
            observer.finish()
        }
        observers = [:]
        let waiters = sessionWaiters
        sessionWaiters = [:]
        for waiter in waiters.values {
            waiter.resume(throwing: PlumbClientError.stopped(reason))
        }
        let ending = subscriptions
        subscriptions = [:]
        localIDs = [:]
        for local in ending.keys.sorted() {
            ending[local]?.sink.finish(throwing: reason == .requested ? nil : PlumbClientError.stopped(reason))
        }
    }

    // MARK: Subscription plumbing

    /// Subscribes (or resubscribes from the last cursor) on `session`. The result is applied by `install`, in
    /// wire order with the notifications.
    private func bind(_ local: Int, on session: PlumbSession) async {
        guard self.session === session, let queued = subscriptions[local], queued.serverSub == nil, !queued.subscribing else { return }
        subscriptions[local]?.subscribing = true
        await acquireBindSlot()
        defer { releaseBindSlot() }
        guard self.session === session, let sub = subscriptions[local], sub.serverSub == nil else { return }
        var attempt = 0
        while true {
            do {
                _ = try await session.subscribe(SubscribeParams(params: sub.params, cursor: sub.cursor), tag: local)
                return
            } catch PlumbClientError.connectionLost {
                // The connection ended; attach() binds again on the next session. Once the next session is
                // attached, the flag may belong to a newer bind there (detach() already cleared this one's).
                if self.session === session || self.session == nil {
                    subscriptions[local]?.subscribing = false
                }
                return
            } catch let PlumbClientError.rpc(error) where error.isTransient {
                // rate_limited, unavailable: the same request may succeed shortly (AM1 5.4).
                attempt += 1
                do {
                    try await Task.sleep(for: configuration.reconnect.delay(forAttempt: attempt))
                } catch {
                    subscriptions[local]?.subscribing = false
                    return
                }
                guard self.session === session, subscriptions[local] != nil else { return }
            } catch {
                // The daemon refused the subscription, or its params do not encode: retrying cannot help.
                subscriptions.removeValue(forKey: local)?.sink.finish(throwing: error)
                return
            }
        }
    }

    private func acquireBindSlot() async {
        if activeBinds < bindLimit {
            activeBinds += 1
            return
        }
        // The slot is handed over by releaseBindSlot, so the count stays right.
        await withCheckedContinuation { bindWaiters.append($0) }
    }

    private func releaseBindSlot() {
        if bindWaiters.isEmpty {
            activeBinds -= 1
        } else {
            bindWaiters.removeFirst().resume()
        }
    }

    private func install(_ result: SubscribeResult, for local: Int, on session: PlumbSession) {
        guard subscriptions[local] != nil else {
            unsubscribe(result.sub, on: session)
            return
        }
        subscriptions[local]?.subscribing = false
        subscriptions[local]?.serverSub = result.sub
        subscriptions[local]?.cursor = result.cursor
        subscriptions[local]?.lastSeq = 0
        localIDs[result.sub] = local
        subscriptions[local]?.sink.yield(.snapshot(result))
    }

    private func handle(_ notification: PlumbServerNotification, on session: PlumbSession) {
        let serverSub = switch notification {
        case let .subEvent(event): event.sub
        case let .subReset(reset): reset.sub
        }
        // Anything else is for a subscription this client has ended.
        guard let local = localIDs[serverSub], let sub = subscriptions[local] else { return }
        switch notification {
        case let .subEvent(event):
            if let last = sub.lastSeq, event.seq != last + 1 {
                // A gap: the deltas cannot be applied, so refetch the snapshot from the last cursor (AM1 5.5).
                // The unsubscribe frame is written before the new subscribe, so the wire order is fixed; its reply is
                // not awaited, so a lost reply cannot stall the refetch (decisions/m6a-01-gap-refetch-order.md).
                localIDs[serverSub] = nil
                subscriptions[local]?.serverSub = nil
                Task {
                    try? await session.sendIgnoringReply(method: PlumbMethod.unsubscribe, params: UnsubscribeParams(sub: serverSub))
                    await self.bind(local, on: session)
                }
                return
            }
            subscriptions[local]?.lastSeq = event.seq
            subscriptions[local]?.cursor = event.cursor
            sub.sink.yield(.event(event))
        case let .subReset(reset):
            sub.sink.yield(.reset(reset.reason))
            rebind(local, from: serverSub, on: session)
        }
    }

    private func rebind(_ local: Int, from serverSub: String, on session: PlumbSession) {
        localIDs[serverSub] = nil
        subscriptions[local]?.serverSub = nil
        Task { await self.bind(local, on: session) }
    }

    private func endSubscription(_ local: Int) {
        guard let sub = subscriptions.removeValue(forKey: local), let serverSub = sub.serverSub else { return }
        localIDs[serverSub] = nil
        if let session {
            unsubscribe(serverSub, on: session)
        }
    }

    private func unsubscribe(_ serverSub: String, on session: PlumbSession) {
        Task {
            _ = try? await session.request(method: PlumbMethod.unsubscribe, params: UnsubscribeParams(sub: serverSub), as: UnsubscribeResult.self)
        }
    }
}

/// Set by `withDeadline`'s timer before it cancels the stream (a class: an `Atomic` cannot be captured itself).
private final class DeadlineFlag: Sendable {
    let value = Atomic(false)
}

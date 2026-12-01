import Foundation
import PlumbClient
@testable import PlumbShell
import Synchronization
import Testing

@Suite("Paging and connection state")
struct PagedFetchTests {
    private struct Page: Sendable { var items: [Int]; var next: String? }

    @Test("pages are followed from the first cursor to the end, in order")
    func followsCursors() async throws {
        let asked = Mutex<[String?]>([])
        let pages = try await PagedFetch.pages(from: nil, fetch: { cursor in
            asked.withLock { $0.append(cursor) }
            switch cursor {
            case nil: return Page(items: [1, 2], next: "a")
            case "a": return Page(items: [3, 4], next: "b")
            default: return Page(items: [5], next: nil)
            }
        }, next: \.next)
        #expect(pages.flatMap(\.items) == [1, 2, 3, 4, 5])
        #expect(asked.withLock { $0 } == [nil, "a", "b"])
    }

    @Test("a caller's cursor starts the walk there")
    func startsAtTheCallersCursor() async throws {
        let pages = try await PagedFetch.pages(from: "b", fetch: { cursor in
            Page(items: [cursor == "b" ? 5 : 0], next: nil)
        }, next: \.next)
        #expect(pages.flatMap(\.items) == [5])
    }

    @Test("a cursor that repeats is a protocol fault, not an endless loop")
    func repeatedCursorStops() async throws {
        await #expect(throws: ShellError.self) {
            _ = try await PagedFetch.pages(from: nil, fetch: { _ in Page(items: [1], next: "same") }, next: \.next)
        }
    }

    @Test("a failing page throws and returns nothing")
    func failureAborts() async throws {
        await #expect(throws: ShellError.self) {
            _ = try await PagedFetch.pages(from: nil, fetch: { cursor -> Page in
                if cursor == nil {
                    return Page(items: [1], next: "a")
                }
                throw ShellError.connectionLost
            }, next: \.next)
        }
    }

    @Test("client failures map to ShellError, never to the daemon's message")
    func errorMapping() {
        let rpc = RPCError(
            code: -32000,
            message: "english prose",
            data: ErrorData(plumbCode: .unavailable, messageKey: "error.unavailable.demo", retryable: true)
        )
        #expect(ShellError(client: PlumbClientError.rpc(rpc)) == ShellError(plumbCode: .unavailable, messageKey: "error.unavailable.demo", retryable: true))
        #expect(ShellError(client: PlumbClientError.connectionLost(WebSocketCloseInfo(code: 1006, reason: "", byPeer: false))) == .connectionLost)
        #expect(ShellError(client: PlumbClientError.stopped(.requested)) == .stopped)
        #expect(ShellError(client: PlumbClientError.protocolViolation("x")).messageKey == ShellError.ClientKey.protocolFault)
        #expect(ShellError(client: PlumbClientError.requestTooLarge(bytes: 9)).plumbCode == .invalidParams)
        #expect(ShellError(client: URLError(.badURL)).messageKey == ShellError.ClientKey.protocolFault)
    }

    @Test("the standard socket follows PLUMB_DATA_DIR, else Application Support")
    func standardSocket() {
        #expect(PlumbClientShellBackend.standardSocketPath(environment: ["PLUMB_DATA_DIR": "/tmp/pd"]) == "/tmp/pd/run/plumb.sock")
        #expect(PlumbClientShellBackend.standardSocketPath(environment: [:]).hasSuffix("/Application Support/Plumb/run/plumb.sock"))
    }

    @Test("the hello announces the shell's capabilities and the -PlumbSocket path")
    func configuration() {
        let config = PlumbClientShellBackend.configuration(for: ShellLaunchOptions(socketPath: "/tmp/x/run/plumb.sock"))
        #expect(config.endpoint == .unix(path: "/tmp/x/run/plumb.sock"))
        #expect(Set(config.capabilities) == [.localFiles, .openInEditor, .nativeNotifications, .quickLook])
    }
}

@MainActor
@Suite("ConnectionModel")
struct ConnectionModelTests {
    private func welcome() -> SessionWelcome {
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
            limits: SessionLimits(maxFrame: 1_048_576, maxInflight: 32, maxSubscriptions: 1000, ratePerSecond: 1000),
            features: [],
            ops: []
        )
    }

    @Test("states map to connecting, connected, reconnecting with the attempt, and stopped")
    func mapping() {
        let model = ConnectionModel()
        #expect(model.status == .connecting)
        model.apply(.idle)
        model.apply(.connecting(attempt: 1))
        #expect(model.status == .connecting)
        #expect(model.isOffline)
        model.apply(.waitingToReconnect(attempt: 2, delay: .milliseconds(50), lastError: "refused"))
        #expect(model.status == .reconnecting(attempt: 2))
        model.apply(.stopped(.refused(code: 4403, reason: "forbidden")))
        #expect(model.status == .stopped(.refused(code: 4403, reason: "forbidden")))
        model.apply(.stopped(.requested))
        #expect(model.status == .stopped(.requested))
    }

    @Test("after a session, a new attempt is a reconnect, and a session ends it")
    func reconnecting() {
        let model = ConnectionModel()
        model.apply(.connected(welcome()))
        #expect(model.status == .connected)
        #expect(!model.isOffline)
        model.apply(.connecting(attempt: 1))
        #expect(model.status == .reconnecting(attempt: 1))
        model.apply(.connected(welcome()))
        #expect(model.status == .connected)
    }

    @Test("observing a state stream mirrors it")
    func observing() async throws {
        let model = ConnectionModel()
        let (stream, sink) = AsyncStream<PlumbConnectionState>.makeStream()
        model.observe(stream)
        sink.yield(.waitingToReconnect(attempt: 3, delay: .seconds(1), lastError: "x"))
        let deadline = ContinuousClock.now + .seconds(30)
        while model.status != .reconnecting(attempt: 3), ContinuousClock.now < deadline {
            try await Task.sleep(for: .milliseconds(10))
        }
        #expect(model.status == .reconnecting(attempt: 3))
        model.stopObserving()
    }

    @Test("every status has one catalog sentence, never a key")
    func copy() throws {
        try #require(ShellText.isCompiled(table: "Connection"))
        let model = ConnectionModel()
        for state in [PlumbConnectionState.idle, .waitingToReconnect(attempt: 4, delay: .seconds(1), lastError: ""), .stopped(.requested),
                      .stopped(.refused(code: 4401, reason: "")), .stopped(.helloRejected(RPCError(code: -32000, message: "no")))] {
            model.apply(state)
            let text = String(localized: model.footerText)
            #expect(!text.hasPrefix("connection."), "\(text)")
            #expect(text.hasSuffix(".") || text.hasSuffix("…"))
        }
        // Users never see an attempt count: it is only in a tooltip.
        model.apply(.waitingToReconnect(attempt: 4, delay: .seconds(1), lastError: ""))
        #expect(!String(localized: model.footerText).contains("4"))
        #expect(model.attemptHelp != nil)
    }
}

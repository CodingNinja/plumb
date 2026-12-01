import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// The offline state of the connection (b2-25): the countdown, the quiet period of a young drop, the one-minute rule,
/// and Reconnect Now. The clock is the model's own, so nothing here waits.
@MainActor
@Suite("Connection: offline state")
struct ConnectionOfflineTests {
    private let start = Date(timeIntervalSince1970: 1_800_000_000)

    private func model(reconnector: (@MainActor () async -> ConnectionModel.ServiceProblem?)? = { nil }) -> (ConnectionModel, Ticker) {
        let clock = Ticker(start)
        let model = ConnectionModel()
        model.now = { clock.now }
        model.reconnector = reconnector
        return (model, clock)
    }

    static let welcome = SessionWelcome(
        sessionID: "s-1",
        server: ServerInfo(version: "0", build: "test", protocol: PlumbProtocol.version),
        principal: Principal(subjectID: "user:local", kind: .user, display: "Local", orgID: "o", scopes: []),
        account: Account(
            subjectID: "user:local", display: "Local", org: AccountOrg(id: "o", name: "Personal", plan: "unlimited"),
            features: [:], limits: [:], billingState: .none
        ),
        limits: SessionLimits(maxFrame: 1_048_576, maxInflight: 32, maxSubscriptions: 1000, ratePerSecond: 1000),
        features: [],
        ops: []
    )

    @MainActor
    final class Ticker {
        var now: Date
        init(_ now: Date) { self.now = now }
    }

    @Test("a wait is a countdown in whole seconds, rounded up, and never an attempt number")
    func countdown() {
        let (model, clock) = model()
        model.apply(.waitingToReconnect(attempt: 6, delay: .seconds(12), lastError: "refused"))
        #expect(model.secondsUntilRetry == 12)
        clock.now = start.addingTimeInterval(2.4)
        #expect(model.secondsUntilRetry == 10)
        clock.now = start.addingTimeInterval(20)
        #expect(model.secondsUntilRetry == 0)
        model.apply(.connecting(attempt: 7))
        #expect(model.secondsUntilRetry == nil)
        #expect(model.isBusy)
    }

    @Test("a drop younger than the quiet period reads as connecting; after it, offline")
    func quietPeriod() {
        let (model, clock) = model()
        model.apply(.connected(Self.welcome))
        model.apply(.waitingToReconnect(attempt: 1, delay: .milliseconds(500), lastError: ""))
        #expect(model.presentation == .connecting)
        clock.now = start.addingTimeInterval(ConnectionModel.quietPeriod)
        #expect(model.presentation == .offline)
        model.apply(.connected(Self.welcome))
        #expect(model.presentation == .connected)
        #expect(model.offlineSince == nil)
    }

    @Test("after a minute the footer says what to do; the offline time survives later attempts")
    func longOffline() {
        let (model, clock) = model()
        model.apply(.waitingToReconnect(attempt: 1, delay: .seconds(1), lastError: ""))
        clock.now = start.addingTimeInterval(30)
        model.apply(.connecting(attempt: 2))
        model.apply(.waitingToReconnect(attempt: 2, delay: .seconds(2), lastError: ""))
        #expect(!model.isLongOffline)
        clock.now = start.addingTimeInterval(ConnectionModel.longOfflineAfter + 1)
        #expect(model.isLongOffline)
    }

    @Test("Reconnect Now runs the reconnector once, shows busy meanwhile and keeps the problem it reports")
    func reconnectNow() async {
        var calls = 0
        let (model, _) = model(reconnector: { calls += 1; return .needsApproval })
        #expect(!model.canReconnect, "not while connecting for the first time")
        model.apply(.waitingToReconnect(attempt: 1, delay: .seconds(8), lastError: ""))
        #expect(model.canReconnect)
        model.reconnectNow()
        #expect(model.isBusy)
        model.reconnectNow()
        let deadline = ContinuousClock.now + .seconds(30)
        while model.isRestarting, ContinuousClock.now < deadline {
            try? await Task.sleep(for: .milliseconds(5))
        }
        #expect(calls == 1)
        #expect(model.serviceProblem == .needsApproval)
        #expect(!String(localized: model.offlineTitle).isEmpty)
        model.apply(.connected(Self.welcome))
        #expect(model.serviceProblem == nil)
    }

    @Test("without a reconnector (a test host) there is nothing to press")
    func noReconnector() {
        let (model, _) = model(reconnector: nil)
        model.apply(.waitingToReconnect(attempt: 1, delay: .seconds(8), lastError: ""))
        #expect(!model.canReconnect)
    }

    @Test("every line of the offline state is a catalog sentence, never a key, and has no attempt number")
    func copy() throws {
        try #require(ShellText.isCompiled(table: "Connection"))
        let (model, clock) = model()
        model.apply(.waitingToReconnect(attempt: 6, delay: .seconds(12), lastError: ""))
        clock.now = start.addingTimeInterval(5)
        let waiting = String(localized: model.offlineDetail)
        #expect(waiting.contains("7"), "\(waiting)")
        for resource in [model.offlineTitle, model.offlineDetail] {
            #expect(!String(localized: resource).hasPrefix("connection."))
        }
        model.apply(.waitingToReconnect(attempt: 6, delay: .seconds(1), lastError: ""))
        #expect(String(localized: model.offlineDetail).contains("1 second"))
        #expect(!String(localized: model.offlineDetail).contains("seconds"))
    }
}

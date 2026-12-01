import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// qa-02: what the first run and a lost connection say (ONB-01, ONB-03, ONB-05, ONB-10).
@Suite("qa-02: connection and onboarding states")
@MainActor
struct ConnectionOnboardingTests {
    @MainActor
    final class Ticker {
        var now: Date
        init(_ now: Date) { self.now = now }
    }

    private static let base = Date(timeIntervalSince1970: 1_800_000_000)

    private func model() -> (ConnectionModel, Ticker) {
        let model = ConnectionModel()
        let clock = Ticker(Self.base)
        model.now = { clock.now }
        return (model, clock)
    }

    @Test("Login Items approval found at launch shows at once, not a quiet Connecting…")
    func approvalAtLaunch() {
        let (connection, _) = model()
        connection.apply(.connecting(attempt: 1))
        #expect(connection.presentation == .connecting)
        connection.report(service: .problem(.needsApproval))
        #expect(connection.serviceProblem == .needsApproval)
        #expect(connection.presentation == .offline)
    }

    @Test("a session that opens clears the problem")
    func clearsOnConnect() {
        let (connection, _) = model()
        connection.report(service: .problem(.couldNotStart))
        connection.apply(.connected(Fixtures.welcome))
        #expect(connection.serviceProblem == nil)
        #expect(connection.presentation == .connected)
    }

    @Test("a problem reported after the session opened is ignored")
    func ignoredWhenConnected() {
        let (connection, _) = model()
        connection.apply(.connected(Fixtures.welcome))
        connection.report(service: .problem(.needsApproval))
        #expect(connection.serviceProblem == nil)
    }

    @Test("a service the app updated is said once, briefly")
    func updatedNotice() {
        let (connection, clock) = model()
        connection.apply(.connected(Fixtures.welcome))
        connection.report(service: .restarted)
        #expect(connection.notice == .updated)
        clock.now = Self.base.addingTimeInterval(ConnectionModel.noticeDuration + 1)
        #expect(connection.notice == nil)
    }

    @Test("coming back after a drop the user saw says Reconnected; a blip says nothing")
    func reconnectedNotice() {
        let (connection, clock) = model()
        connection.apply(.connected(Fixtures.welcome))
        connection.apply(.waitingToReconnect(attempt: 1, delay: .milliseconds(500), lastError: "x"))
        clock.now = Self.base.addingTimeInterval(1)
        connection.apply(.connected(Fixtures.welcome))
        #expect(connection.notice == nil)
        connection.apply(.waitingToReconnect(attempt: 1, delay: .seconds(5), lastError: "x"))
        clock.now = Self.base.addingTimeInterval(20)
        connection.apply(.connected(Fixtures.welcome))
        #expect(connection.notice == .reconnected)
    }

    @Test("a request the running service doesn't know is 'not available', not 'out of step'")
    func methodNotFound() {
        let missing = ShellError(rpc: RPCError(code: -32601, message: "method not found"))
        #expect(missing.messageKey == ShellError.ClientKey.notAvailable)
        #expect(missing.recovery == .none)
        let fault = ShellError(rpc: RPCError(code: -32700, message: "parse"))
        #expect(fault.recovery == .quitAndReopen)
        #expect(ShellError.connectionLost.recovery == .tryAgain)
    }

    enum Fixtures {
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
    }
}

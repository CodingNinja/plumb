import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import PlumbShellTestSupport
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// Snapshots of the offline state (b2-25), light and dark: the sidebar footer at the default width and at the narrowest
/// width (counting down, trying to connect, a young drop, after a minute, the service turned off, stopped for good), the
/// notice above a screen that keeps what Plumb last knew, and the pane before a first connection.
@Suite("Connection: offline snapshots")
@MainActor
struct ConnectionFooterSnapshotTests {
    private static let modes: [DSSnapshotMode] = [.light, .dark]
    private static let base = Date(timeIntervalSince1970: 1_800_000_000)

    private enum Moment {
        case waiting(seconds: Int)
        case trying
        case quiet
        case long
        case needsApproval
        case stopped
    }

    /// A connection in the given moment of an outage, on a fixed clock.
    private func connection(_ moment: Moment, hasConnected: Bool = true) -> ConnectionModel {
        let model = ConnectionModel()
        let clock = Ticker(Self.base)
        model.now = { clock.now }
        model.reconnector = { nil }
        model.openLoginItems = {}
        if hasConnected { model.apply(.connected(Self.welcome)) }
        switch moment {
        case let .waiting(seconds):
            // Five seconds into the outage (past the quiet period), `seconds` still to wait.
            model.apply(.waitingToReconnect(attempt: 6, delay: .seconds(seconds + 5), lastError: "refused"))
            clock.now = Self.base.addingTimeInterval(5)
        case .trying:
            model.apply(.waitingToReconnect(attempt: 6, delay: .seconds(1), lastError: "refused"))
            clock.now = Self.base.addingTimeInterval(20)
            model.apply(.connecting(attempt: 7))
        case .quiet:
            model.apply(.waitingToReconnect(attempt: 1, delay: .milliseconds(500), lastError: "refused"))
            clock.now = Self.base.addingTimeInterval(1)
        case .long:
            model.apply(.waitingToReconnect(attempt: 14, delay: .seconds(30), lastError: "refused"))
            clock.now = Self.base.addingTimeInterval(95)
        case .needsApproval:
            model.apply(.waitingToReconnect(attempt: 2, delay: .seconds(30), lastError: "refused"))
            clock.now = Self.base.addingTimeInterval(10)
            model.reconnector = { .needsApproval }
            model.reconnectNow()
        case .stopped:
            model.apply(.stopped(.refused(code: 4403, reason: "forbidden")))
        }
        return model
    }

    @MainActor
    private final class Ticker {
        var now: Date
        init(_ now: Date) { self.now = now }
    }

    private static let welcome = SessionWelcome(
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

    private func sidebar(_ connection: ConnectionModel) async -> SidebarModel {
        var summary = MenuBarFixtures.summary("telltale")
        summary.counts = SidebarCounts(
            today: 3, systems: 11, decisions: 23, ideas: 14, documents: 148, agentContext: 3, agentsLive: 0, findings: 19,
            safeToArchive: 9, conflicts: 2, agentFiles: 3
        )
        let backend = MenuBarTestBackend(repos: [MenuBarFixtures.repo("telltale", health: .needsYou, needs: 3)], today: MenuBarFixtures.today(), summaries: [summary])
        let window = WindowModel(
            route: WindowRoute(repo: .repo(id: "telltale")),
            defaults: UserDefaults(suiteName: "plumb.connection.snap.\(UUID().uuidString)") ?? .standard
        )
        let model = SidebarModel(window: window, backend: backend, connection: connection)
        model.start()
        let deadline = ContinuousClock.now + .seconds(30)
        while ContinuousClock.now < deadline, model.summary == nil || model.repos.isEmpty {
            try? await Task.sleep(for: .milliseconds(10))
        }
        model.stop()
        return model
    }

    private func snap(_ view: some View, named name: String, size: CGSize, testName: String = #function, line: UInt = #line) async {
        for mode in Self.modes {
            ShellSnapshot.assert(
                view.frame(width: size.width, height: size.height), named: name, size: size, modes: [mode], testName: testName, line: line
            )
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    /// `knownIssueAtMin` names a product bug that shows only at the narrowest width; that reference keeps the intended
    /// look and its mismatch is recorded as the known issue until the bug is fixed.
    private func footer(
        _ moment: Moment, named name: String, knownIssueAtMin: Comment? = nil, testName: String = #function, line: UInt = #line
    ) async {
        for (suffix, width) in [("ideal", SidebarMetrics.idealWidth), ("min", SidebarMetrics.minWidth)] {
            let model = await sidebar(connection(moment))
            let view = SidebarView(model: model)
            let size = CGSize(width: width, height: 420)
            if suffix == "min", let knownIssueAtMin {
                await withKnownIssue(knownIssueAtMin) {
                    await snap(view, named: "\(name)-\(suffix)", size: size, testName: testName, line: line)
                }
            } else {
                await snap(view, named: "\(name)-\(suffix)", size: size, testName: testName, line: line)
            }
        }
    }

    @Test("counting down to the next try: glyph, what is wrong, seconds left, Reconnect Now")
    func countdown() async {
        let model = connection(.waiting(seconds: 12))
        #expect(model.secondsUntilRetry == 12)
        await footer(.waiting(seconds: 12), named: "offline-countdown")
    }

    @Test("an attempt under way: the same layout with a spinner where the button was")
    func trying() async {
        await footer(.trying, named: "offline-trying")
    }

    @Test("a drop in its first seconds is a quiet Connecting line, not an alarm")
    func quiet() async {
        await footer(.quiet, named: "connecting-quiet")
    }

    @Test("after a minute the line says what to do")
    func longOffline() async {
        await footer(.long, named: "offline-long")
    }

    @Test("a service turned off in Login Items says so and offers Open Login Items")
    func needsApproval() async {
        // At the narrowest width "Open Login Items Settings" wraps onto two lines centred on each other (a link
        // button centres a multi-line label), so the first line sits indented under the text above it.
        await footer(
            .needsApproval, named: "offline-login-items",
            knownIssueAtMin: "bug: at the narrowest width the Open Login Items Settings link wraps centred, not left-aligned; see handoffs/fp-06g1.md"
        )
    }

    @Test("a client that will not retry says what to do and has no button")
    func stopped() async {
        await footer(.stopped, named: "offline-stopped")
    }

    @Test("the notice above a screen that keeps what Plumb last knew")
    func banner() async {
        let size = CGSize(width: 640, height: 60)
        await snap(ConnectionBanner(connection: connection(.waiting(seconds: 12))).frame(maxWidth: .infinity, maxHeight: .infinity).background(Color.ds.bgContent), named: "banner-countdown", size: size)
        await snap(ConnectionBanner(connection: connection(.trying)).frame(maxWidth: .infinity, maxHeight: .infinity).background(Color.ds.bgContent), named: "banner-trying", size: size)
    }

    @Test("a window that has never connected: the unavailable pane with Try Again")
    func pane() async {
        let size = CGSize(width: 640, height: 360)
        await snap(
            ConnectionUnavailableView(connection: connection(.waiting(seconds: 12), hasConnected: false)).frame(maxWidth: .infinity, maxHeight: .infinity).background(Color.ds.bgContent),
            named: "pane-countdown", size: size
        )
        // After a minute the sentence says "Try again", which fits this pane's Try Again button and the footer's Reconnect Now.
        await snap(
            ConnectionUnavailableView(connection: connection(.long, hasConnected: false)).frame(maxWidth: .infinity, maxHeight: .infinity).background(Color.ds.bgContent),
            named: "pane-long", size: size
        )
    }
}

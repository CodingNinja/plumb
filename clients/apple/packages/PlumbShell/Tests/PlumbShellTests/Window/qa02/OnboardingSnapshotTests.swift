import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// qa-02 renders, light and dark: the first-run welcome (with and without the Add Repository flow), the pane when
/// Login Items approval is needed, when the service didn't start, when the client gave up (Quit Plumb), and the
/// passing note after an update. References are copied to design/Renders/window-onboarding/ for review.
@Suite("qa-02: onboarding and connection renders")
@MainActor
struct OnboardingSnapshotTests {
    private static let modes: [DSSnapshotMode] = [.light, .dark]
    private static let pane = CGSize(width: 720, height: 420)
    private static let base = Date(timeIntervalSince1970: 1_800_000_000)

    private func snap(_ view: some View, named name: String, size: CGSize = pane, testName: String = #function) async {
        for mode in Self.modes {
            ShellSnapshot.assert(
                view.frame(width: size.width, height: size.height).background(Color.ds.bgContent),
                named: name, size: size, modes: [mode], testName: testName
            )
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    private func connection(_ problem: ConnectionModel.ServiceProblem?, stopped: Bool = false) -> ConnectionModel {
        let model = ConnectionModel()
        model.now = { Self.base }
        model.reconnector = { nil }
        model.openLoginItems = {}
        if stopped {
            model.apply(.stopped(.helloRejected(RPCError(code: -32600, message: "protocol"))))
        } else {
            model.apply(.waitingToReconnect(attempt: 2, delay: .seconds(8), lastError: "refused"))
            if let problem { model.report(service: .problem(problem)) }
        }
        return model
    }

    @Test("first run: welcome with Add Repository…")
    func welcomeWithFlow() async {
        await snap(WelcomeView(addRepository: {}), named: "welcome-add")
    }

    @Test("first run before the Add Repository flow exists: one calm line, no dead button")
    func welcomeComing() async {
        await snap(WelcomeView(addRepository: nil), named: "welcome-coming")
    }

    @Test("Login Items approval needed: why, what to do, Open Login Items Settings")
    func needsApproval() async {
        await snap(ConnectionUnavailableView(connection: connection(.needsApproval)), named: "pane-login-items")
    }

    @Test("the service didn't start: what to do and Try Again")
    func couldNotStart() async {
        await snap(ConnectionUnavailableView(connection: connection(.couldNotStart)), named: "pane-could-not-start")
    }

    @Test("the client gave up: the sentence and Quit Plumb")
    func stopped() async {
        await snap(ConnectionUnavailableView(connection: connection(nil, stopped: true)), named: "pane-stopped")
    }

    @Test("the passing note after the app updated its service")
    func updatedNotice() async {
        let model = ConnectionModel()
        model.now = { Self.base }
        model.apply(.connected(ConnectionOnboardingTests.Fixtures.welcome))
        model.report(service: .restarted)
        await snap(ConnectionBanner(connection: model).frame(maxHeight: .infinity, alignment: .top), named: "banner-updated", size: CGSize(width: 640, height: 60))
    }
}

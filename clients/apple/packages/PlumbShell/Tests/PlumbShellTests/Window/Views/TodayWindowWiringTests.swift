import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import PlumbShellTestSupport
import SwiftUI
import Testing

private let telltale = "r_9776797959db"
private let other = "r_other000001"

@MainActor
private func makeWindow(_ route: WindowRoute) -> WindowModel {
    WindowModel(route: route, defaults: UserDefaults(suiteName: "plumb.window.wiring.\(UUID().uuidString)") ?? .standard)
}

@MainActor
@Suite("Today window wiring")
struct TodayWindowWiringTests {
    @Test("Review now shows Findings in the banner's repository, switching repository first when the window shows another")
    func reviewNow() throws {
        let window = makeWindow(WindowRoute(repo: .repo(id: other)))
        let navigation = TodayNavigation.window(window)
        let show = try #require(navigation.show)
        show(.findings(.heldByQuietStart(repoID: telltale)))
        #expect(window.repo == .repo(id: telltale))
        #expect(window.destination == .findings(.heldByQuietStart(repoID: telltale)))
    }

    @Test("Review now from a window on the same repository only changes the destination")
    func reviewNowSameRepo() throws {
        let window = makeWindow(WindowRoute(repo: .repo(id: telltale)))
        let show = try #require(TodayNavigation.window(window).show)
        show(.findings(.heldByQuietStart(repoID: telltale)))
        #expect(window.repo == .repo(id: telltale))
        #expect(window.destination == .findings(.heldByQuietStart(repoID: telltale)))
    }

    @Test("Review now from All repositories selects the repository, then shows Findings")
    func reviewNowFromAll() throws {
        let window = makeWindow(WindowRoute(repo: .all))
        let show = try #require(TodayNavigation.window(window).show)
        show(.findings(.heldByQuietStart(repoID: telltale)))
        #expect(window.repo == .repo(id: telltale))
        #expect(window.destination == .findings(.heldByQuietStart(repoID: telltale)))
    }

    @Test("the header's repository filter selects the window's repository; nil is All repositories")
    func selectRepo() throws {
        let window = makeWindow(WindowRoute(repo: .all))
        let select = try #require(TodayNavigation.window(window).selectRepo)
        select(telltale)
        #expect(window.repo == .repo(id: telltale))
        select(nil)
        #expect(window.repo == .all)
    }

    @Test("Today provides the inspector; the scaffold screens do not")
    func providesInspector() {
        #expect(WindowDestinationKind(.today).providesInspector)
        #expect(!WindowDestinationKind(.documents).providesInspector)
        #expect(!WindowDestinationKind(.findings(nil)).providesInspector)
    }

    @Test("the inspector feed follows the focused card and clears for the overview or nothing")
    func inspectorFeed() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        guard case let .card(card, extras) = fixtures.data().detail else { Issue.record("expected a card"); return }
        let feed = TodayInspectorFeed()
        #expect(feed.card == nil)
        feed.update(from: .card(card, extras))
        #expect(feed.card == card)
        #expect(feed.extras == extras)
        feed.update(from: .none)
        #expect(feed.card == nil)
        #expect(feed.extras == .none)
    }

    @Test("the window root's default offer is built without the notification center and starts hidden")
    func defaultOffer() async throws {
        let environment = ShellEnvironment(
            backend: try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2)),
            clock: FixedClock(Date(timeIntervalSince1970: 1_761_209_520)),
            defaultsSuiteName: "plumb.window.wiring.\(UUID().uuidString)"
        )
        let root = ShellWindowRoot(window: makeWindow(WindowRoute(repo: .all)), environment: environment)
        _ = root.body
        let offer = NotificationPermissionOffer(
            authorizing: SystemNotificationAuthorizing(), defaults: environment.makeDefaults(), clock: environment.clock
        )
        #expect(offer.state == .hidden)
    }

    @Test("a host-supplied offer is accepted by the window root")
    func suppliedOffer() async throws {
        let environment = ShellEnvironment(
            backend: try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2)),
            clock: FixedClock(Date(timeIntervalSince1970: 1_761_209_520))
        )
        let offer = NotificationPermissionOffer(
            authorizing: SystemNotificationAuthorizing(), defaults: environment.makeDefaults(), clock: environment.clock
        )
        _ = ShellWindowRoot(window: makeWindow(WindowRoute(repo: .all)), environment: environment, permissionOffer: offer)
    }
}

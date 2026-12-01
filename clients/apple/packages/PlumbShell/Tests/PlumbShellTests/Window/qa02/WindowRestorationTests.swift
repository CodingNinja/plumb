import Foundation
@testable import PlumbShell
import Testing

/// qa-02: windows come back where they were left (WIN-01), a launch window settles on plumbd's answer without moving
/// under the user (WIN-05), and the inspector command is off where there is nothing to inspect (WIN-10).
@Suite("qa-02: window restoration and launch route")
@MainActor
struct WindowRestorationTests {
    private func defaults() -> UserDefaults {
        UserDefaults(suiteName: "plumb.qa02.\(UUID().uuidString)") ?? .standard
    }

    @Test("the saved state brings back the route, history, panels and lens")
    func roundTrip() throws {
        let window = WindowModel(route: WindowRoute(repo: .repo(id: "r1")), defaults: defaults())
        window.show(.decisions)
        window.setScope(.branch(name: "feature"))
        window.show(.folder(path: "docs"))
        window.goBack()
        window.toggleSidebar()
        window.toggleInspector() // Decisions has no inspector: ignored
        window.showsHypotheses = false
        let data = try #require(window.restorationData)
        let state = try #require(WindowModel.restoration(from: data))
        let restored = WindowModel(restoring: state, defaults: defaults())
        #expect(restored.route == window.route)
        #expect(restored.backStack == window.backStack)
        #expect(restored.forwardStack == window.forwardStack)
        #expect(restored.canGoForward)
        #expect(!restored.isSidebarVisible)
        #expect(!restored.showsHypotheses)
        #expect(restored.restoration == window.restoration)
    }

    @Test("bytes that no longer decode give no state, never a broken window")
    func garbage() {
        #expect(WindowModel.restoration(from: Data("{}".utf8)) == nil)
        #expect(WindowModel.restoration(from: nil) == nil)
    }

    @Test("a window nobody has touched settles on plumbd's answer, without a history step")
    func settlesWhenUntouched() {
        let window = WindowModel(route: WindowRoute(repo: .all), defaults: defaults())
        #expect(window.settle(on: WindowRoute(repo: .repo(id: "only"))))
        #expect(window.route.repo == .repo(id: "only"))
        #expect(!window.canGoBack)
    }

    @Test("once the user has moved, plumbd's late answer moves nothing")
    func keepsWhereTheUserWent() {
        let window = WindowModel(route: WindowRoute(repo: .repo(id: "a")), defaults: defaults())
        window.show(.decisions)
        #expect(!window.settle(on: WindowRoute(repo: .all)))
        #expect(window.destination == .decisions)
    }

    @Test("the inspector toggle is off where the screen has nothing to inspect")
    func inspectorOnlyWhereItHasContent() {
        let window = WindowModel(route: WindowRoute(repo: .repo(id: "a")), defaults: defaults())
        #expect(window.canToggleInspector) // Today
        window.show(.decisions)
        #expect(!window.canToggleInspector)
        window.toggleInspector()
        #expect(!window.inspectorVisible)
        window.show(.folder(path: ""))
        window.toggleInspector()
        #expect(window.inspectorVisible)
    }

    @Test("the repositories plumbd last reported are remembered for the next launch window")
    func knownRepositories() {
        let suite = "plumb.qa02.known.\(UUID().uuidString)"
        let known = KnownRepositories(suiteName: suite)
        #expect(known.ids.isEmpty)
        known.remember(["r1", "r2"])
        #expect(KnownRepositories(suiteName: suite).ids == ["r1", "r2"])
    }
}

import Foundation
@testable import PlumbShell
import SwiftUI
import Testing

@MainActor
@Suite("WindowModel")
struct WindowModelTests {
    static func defaults() -> UserDefaults {
        let name = "plumb.test.\(UUID().uuidString)"
        let suite = UserDefaults(suiteName: name)!
        suite.removePersistentDomain(forName: name)
        return suite
    }

    static func model(_ route: WindowRoute = WindowRoute(repo: .repo(id: "telltale"))) -> WindowModel {
        WindowModel(route: route, defaults: defaults())
    }

    @Test func pushBackForward() {
        let model = Self.model()
        model.show(.systems)
        model.show(.decisions)
        #expect(model.destination == .decisions)
        #expect(model.canGoBack && !model.canGoForward)
        model.goBack()
        #expect(model.destination == .systems)
        model.goBack()
        #expect(model.destination == .today)
        #expect(!model.canGoBack)
        model.goBack()
        #expect(model.destination == .today)
        model.goForward()
        model.goForward()
        #expect(model.destination == .decisions)
        #expect(!model.canGoForward)
    }

    @Test func pushingClearsForwardAndSkipsDuplicates() {
        let model = Self.model()
        model.show(.systems)
        model.show(.systems)
        #expect(model.backStack.count == 1)
        model.goBack()
        model.show(.ideas)
        #expect(!model.canGoForward)
        #expect(model.backStack.count == 1)
    }

    @Test func historyIsBounded() {
        let model = Self.model()
        for index in 0 ..< 150 {
            model.setScope(.branch(name: "b\(index)"))
        }
        #expect(model.backStack.count == WindowModel.historyLimit)
        #expect(model.backStack.first?.scope == .branch(name: "b49"))
    }

    @Test func upGoesFromSavedFilterToFindings() {
        let model = Self.model(WindowRoute(repo: .repo(id: "telltale"), destination: .findings(.conflicts)))
        #expect(model.canGoUp)
        model.goUp()
        #expect(model.destination == .findings(nil))
        #expect(!model.canGoUp)
        model.goUp()
        #expect(model.destination == .findings(nil))
        model.goBack()
        #expect(model.destination == .findings(.conflicts))
    }

    @Test func tabsAreIndependent() {
        let defaults = Self.defaults()
        let first = WindowModel(route: WindowRoute(repo: .repo(id: "a")), defaults: defaults)
        let second = WindowModel(route: WindowRoute(repo: .repo(id: "b")), defaults: defaults)
        first.show(.systems)
        first.setScope(.workingTree)
        second.toggleInspector()
        second.showsHypotheses = false
        #expect(second.destination == .today && second.scope == .defaultBranch)
        #expect(!second.canGoBack)
        #expect(!first.inspectorVisible && first.showsHypotheses)
    }

    @Test func allRepositoriesAllowsOnlyToday() {
        let model = Self.model()
        model.show(.systems)
        model.setScope(.workingTree)
        model.select(.all)
        #expect(model.route == WindowRoute(repo: .all))
        for destination in SidebarDestination.rows where destination != .today {
            #expect(!model.isAvailable(destination))
            model.show(destination)
            #expect(model.destination == .today)
        }
        #expect(model.sidebarVisibility == .all)  // the switcher stays reachable
        model.toggleSidebar()
        #expect(model.sidebarVisibility == .detailOnly)
        model.toggleSidebar()
        model.setScope(.workingTree)
        #expect(model.scope == .defaultBranch)
        model.goBack()
        #expect(model.repo == .repo(id: "telltale") && model.destination == .systems)
        #expect(model.sidebarVisibility == .all)
    }

    @Test func scopeIsRememberedPerRepository() {
        let model = Self.model()
        model.setScope(.branch(name: "feature"))
        model.select(.repo(id: "helm"))
        #expect(model.scope == .defaultBranch)
        model.setScope(.workingTree)
        model.select(.repo(id: "telltale"))
        #expect(model.scope == .branch(name: "feature"))
        model.select(.all)
        model.select(.repo(id: "helm"))
        #expect(model.scope == .workingTree)
    }

    @Test func sidebarInspectorAndHypotheses() {
        let model = Self.model()
        #expect(model.sidebarVisibility == .all && !model.inspectorVisible && model.showsHypotheses)
        model.toggleSidebar()
        #expect(model.sidebarVisibility == .detailOnly)
        model.toggleSidebar()
        #expect(model.sidebarVisibility == .all)
        model.toggleInspector()
        #expect(model.inspectorVisible)
    }

    @Test func lensIsPerWindowWithPerDeviceDefault() {
        let defaults = Self.defaults()
        let first = WindowModel(defaults: defaults)
        #expect(first.lensID == "build")
        first.setLens("learn")
        let second = WindowModel(defaults: defaults)
        #expect(second.lensID == "learn")
        second.setLens("build")
        #expect(first.lensID == "learn")
        #expect(WindowModel(defaults: Self.defaults()).lensID == "build")
    }

    @Test func restorationRoundTrip() throws {
        let defaults = Self.defaults()
        let model = WindowModel(route: WindowRoute(repo: .repo(id: "telltale")), defaults: defaults)
        model.show(.findings(.safeToArchive))
        model.setScope(.commit(id: "abc", tag: "v1"))
        model.select(.repo(id: "helm"))
        model.goBack()
        model.toggleSidebar()
        model.toggleInspector()
        model.showsHypotheses = false
        model.setLens("learn")
        let data = try JSONEncoder().encode(model.restoration)
        let restored = try WindowModel(restoring: JSONDecoder().decode(WindowModel.Restoration.self, from: data), defaults: defaults)
        #expect(restored.restoration == model.restoration)
        #expect(restored.canGoForward && restored.canGoBack)
        #expect(restored.sidebarVisibility == .detailOnly)
        let routeData = try JSONEncoder().encode(model.route)
        #expect(try JSONDecoder().decode(WindowRoute.self, from: routeData) == model.route)
    }

    @Test func openNormalizesAllRepositories() {
        let model = Self.model()
        model.open(WindowRoute(repo: .all, scope: .workingTree, destination: .systems))
        #expect(model.route == WindowRoute(repo: .all))
    }

    @Test func eachTabKeepsItsOwnHistoryAndDropsTheSceneInstance() {
        let route = WindowRoute(repo: .repo(id: "telltale"))
        let first = Self.model(route.inNewInstance())
        let second = Self.model(route.inNewInstance())
        #expect(first.route == route && first.route.instance == nil, "the instance is the scene's, not the window's place")
        first.show(.systems)
        first.show(.decisions)
        #expect(first.canGoBack && !second.canGoBack)
        second.show(.ideas)
        first.goBack()
        #expect(first.destination == .systems && second.destination == .ideas)
        #expect(first.canGoForward && !second.canGoForward)
    }
}

@Suite("History gestures and open placement")
struct HistoryGestureTests {
    @Test func swipesAndMouseButtonsMapTheWaySafariDoes() {
        #expect(HistoryGesture(swipeDeltaX: -1) == .back, "a swipe right goes back")
        #expect(HistoryGesture(swipeDeltaX: 1) == .forward)
        #expect(HistoryGesture(swipeDeltaX: 0) == nil)
        #expect(HistoryGesture(mouseButton: 3) == .back)
        #expect(HistoryGesture(mouseButton: 4) == .forward)
        #expect(HistoryGesture(mouseButton: 2) == nil, "the middle button is not ours")
        #expect(HistoryGesture(finalGestureAmount: 1) == .back)
        #expect(HistoryGesture(finalGestureAmount: -1) == .forward)
        #expect(HistoryGesture(finalGestureAmount: 0.4) == nil, "a swipe let go early does nothing")
    }

    @Test func commandOpensABackgroundTabAndShiftBringsItToTheFront() {
        let command: LinkClickModifiers = .command
        #expect(LinkOpener.opensInBackground(modifiers: command))
        #expect(!LinkOpener.opensInBackground(modifiers: [.command, .shift]))
        #expect(!LinkOpener.opensInBackground(modifiers: []))
        let background = DocumentOpening.Placement(modifiers: command, preference: .sameTab)
        #expect(background == .init(.newTab, inBackground: true))
        let front = DocumentOpening.Placement(modifiers: [.command, .shift], preference: .sameTab)
        #expect(front == .init(.newTab, inBackground: false))
        #expect(DocumentOpening.Placement(modifiers: .option, preference: .newTab).placement == .newWindow)
        let preferred = DocumentOpening.Placement(modifiers: [], preference: .newTab)
        #expect(preferred == .init(.newTab, inBackground: false), "a tab the setting asks for opens in front")
    }

    @Test @MainActor func aListOpensWhereTheKeysAndTheSettingSay() {
        final class Log: @unchecked Sendable { var placements: [DocumentOpening.Placement] = [] }
        let log = Log()
        let opening = DocumentOpening(placing: { _, placement in log.placements.append(placement) }, preference: { .sameTab })
        let request = DocumentOpening.Request(repoID: "r", docUID: "d", path: "a.md")
        opening(request, modifiers: [])
        opening(request, modifiers: .command)
        opening(request, modifiers: [.command, .shift])
        opening(request, modifiers: .option)
        opening.open(request, at: .init(.newTab))
        #expect(log.placements == [
            .init(.sameTab), .init(.newTab, inBackground: true), .init(.newTab), .init(.newWindow), .init(.newTab),
        ])
    }

    @Test @MainActor func theLinkOpenerPutsACommandClickInABackgroundTab() {
        final class Log: @unchecked Sendable { var events: [String] = [] }
        let log = Log()
        let host = LinkOpener.Host(
            sameTab: { d, _ in log.events.append("same \(d)") },
            newTab: { d, _ in log.events.append("tab \(d)") },
            newBackgroundTab: { d, _ in log.events.append("background \(d)") },
            newWindow: { d, _ in log.events.append("window \(d)") },
            source: { _, _, _ in },
            external: { _ in }
        )
        let opener = LinkOpener(host: host, preference: { .sameTab })
        opener.open(target: .document(docUID: "d1", anchor: nil), modifiers: .command)
        opener.open(target: .document(docUID: "d2", anchor: nil), modifiers: [.command, .shift])
        opener.open(target: .document(docUID: "d3", anchor: nil), modifiers: [])
        #expect(log.events == ["background d1", "tab d2", "same d3"])
    }
}

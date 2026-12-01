import Foundation
@testable import PlumbShell
import SwiftUI
import Testing

/// lead-160 (All repositories keeps the sidebar), lead-149 (going into a system is a history step; one Agents row) and
/// pp-16 (a folder opens with the place you came from highlighted).
@MainActor
@Suite("Window: sidebar, history steps and folder routes")
struct WindowSidebarAndHistoryTests {
    private func model(_ route: WindowRoute = WindowRoute(repo: .repo(id: "telltale"))) -> WindowModel {
        WindowModelTests.model(route)
    }

    // MARK: lead-160

    @Test("choosing All repositories keeps the sidebar: it holds the switcher, the only way back to one repository")
    func allRepositoriesKeepsTheSidebar() {
        let window = model()
        #expect(window.sidebarVisibility == .all)
        window.select(.all)
        #expect(window.isAllRepositories)
        #expect(window.sidebarVisibility == .all, "the sidebar is not collapsed by the choice")
        window.select(.repo(id: "helm"))
        #expect(window.sidebarVisibility == .all)
    }

    @Test("a sidebar the person hid stays hidden through All repositories and back; Show Sidebar works inside All repositories")
    func theChoiceFollowsThePerson() {
        let window = model()
        window.toggleSidebar()
        #expect(window.sidebarVisibility == .detailOnly)
        window.select(.all)
        #expect(window.sidebarVisibility == .detailOnly, "hidden by the person, so hidden")
        window.toggleSidebar()
        #expect(window.sidebarVisibility == .all, "⌃⌘S is not refused in All repositories")
        window.select(.repo(id: "telltale"))
        #expect(window.sidebarVisibility == .all)
    }

    @Test("the sidebar choice is saved with the window, All repositories or not")
    func theChoiceIsRestored() throws {
        let defaults = WindowModelTests.defaults()
        let window = WindowModel(route: WindowRoute(repo: .all), defaults: defaults)
        window.toggleSidebar()
        let data = try JSONEncoder().encode(window.restoration)
        let restored = try WindowModel(restoring: JSONDecoder().decode(WindowModel.Restoration.self, from: data), defaults: defaults)
        #expect(restored.isAllRepositories)
        #expect(restored.sidebarVisibility == .detailOnly)
    }

    // MARK: lead-149 and the Agents row

    @Test("going into a system is a history step: Back returns to the gallery and Forward goes into the system again")
    func intoASystemIsAStep() {
        let window = model()
        window.show(.systems)
        let gallery = window.route
        var inside = gallery
        inside = inside.withDrill(DrillPath(item: "billing"))
        window.open(inside)
        #expect(window.route.drill?.item == "billing")
        #expect(window.backStack.last == gallery)
        window.goBack()
        #expect(window.route == gallery && window.route.drill == nil)
        #expect(window.canGoForward)
        window.goForward()
        #expect(window.route.drill?.item == "billing")
        #expect(window.destination == .systems)
    }

    @Test("a different system is a different step; the same system again is none")
    func stepsAreWhereYouAre() {
        let window = model()
        window.show(.systems)
        var billing = window.route
        billing = billing.withDrill(DrillPath(item: "billing"))
        window.open(billing)
        window.open(billing)
        #expect(window.backStack.count == 2, "Today, then the gallery; the same place twice is one step")
        var search = window.route
        search = search.withDrill(DrillPath(item: "search"))
        window.open(search)
        #expect(window.backStack.count == 3)
        window.goBack()
        #expect(window.route.drill?.item == "billing")
        #expect(WindowRoute(repo: .all) != WindowRoute(repo: .all).withDrill(DrillPath(item: "x")))
        #expect(WindowRoute(repo: .all).withDrill(DrillPath(item: "a")).hashValue == WindowRoute(repo: .all).withDrill(DrillPath(item: "a")).hashValue)
    }

    @Test("the open system survives quitting: the step is saved and restored with the window")
    func stepIsRestored() throws {
        let defaults = WindowModelTests.defaults()
        let window = WindowModel(route: WindowRoute(repo: .repo(id: "telltale"), destination: .systems).withDrill(DrillPath(item: "billing")), defaults: defaults)
        let data = try JSONEncoder().encode(window.route)
        #expect(try JSONDecoder().decode(WindowRoute.self, from: data).drill?.item == "billing")
    }

    @Test("All repositories forgets a system step: it shows Today only")
    func allRepositoriesDropsTheStep() {
        let window = model()
        window.open(WindowRoute(repo: .all, destination: .systems).withDrill(DrillPath(item: "billing")))
        #expect(window.route == WindowRoute(repo: .all))
    }

    @Test("Agents sits in Sources beside Documents, and Agent Context takes no row and no number")
    func oneAgentsRow() {
        #expect(SidebarDestination.agents.section == .sources)
        #expect(SidebarDestination.agentContext.section == .sources)
        #expect(SidebarDestination.timeline.section == .activity)
        for lens in [LensCatalog.build] {
            let numbered = lens.numberedSidebarRows
            #expect(!numbered.contains(.agentContext), "\(lens.id)")
            #expect(numbered.contains(.agents), "\(lens.id)")
            #expect(numbered.count <= 9)
            #expect(lens.shortcutNumber(of: .agentContext) == nil, "\(lens.id)")
            if let number = lens.shortcutNumber(of: .agents) {
                #expect(numbered[number - 1] == .agents, "\(lens.id)")
            }
        }
    }

    // MARK: pp-16

    @Test("going up from a file lands on its folder with the file highlighted; up from a folder highlights that folder")
    func goingUpHighlightsWhereYouCameFrom() {
        let window = model(WindowRoute(repo: .repo(id: "telltale"), destination: .file(path: "src/trim/Trim.swift")))
        window.goUp()
        #expect(window.destination == .folder(path: "src/trim"))
        #expect(window.route.select == "src/trim/Trim.swift")
        window.goUp()
        #expect(window.destination == .folder(path: "src"))
        #expect(window.route.select == "src/trim")
        window.goUp()
        #expect(window.destination == .folder(path: ""))
        #expect(window.route.select == "src")
        #expect(!window.canGoUp, "the repository's top folder has no folder above it")
        window.goBack()
        #expect(window.destination == .folder(path: "src"))
    }

    @Test("two routes that differ only in what is highlighted are the same place")
    func highlightIsNotAPlace() {
        let a = WindowRoute(repo: .repo(id: "telltale"), destination: .folder(path: "src"), select: "src/a.swift")
        let b = WindowRoute(repo: .repo(id: "telltale"), destination: .folder(path: "src"), select: "src/b.swift")
        #expect(a == b)
        let window = model(a)
        window.open(b)
        #expect(!window.canGoBack, "opening the folder already shown is no step")
    }
}

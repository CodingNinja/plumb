import Foundation
import PlumbClient
import PlumbShell
import Testing
@testable import Plumb

@Suite("Shell host")
struct ShellRoutingTests {
    @Test func defaultRouteIsAllRepositoriesWithSeveralRepos() {
        #expect(ShellRouting.defaultRoute(repoIDs: ["a", "b"]) == WindowRoute(repo: .all))
        #expect(ShellRouting.defaultRoute(repoIDs: []) == WindowRoute(repo: .all))
    }

    @Test func defaultRouteIsTheOnlyRepo() {
        #expect(ShellRouting.defaultRoute(repoIDs: ["solo"], defaults: UserDefaults(suiteName: "plumb.test.route")!) == WindowRoute(repo: .repo(id: "solo")))
    }

    @Test func urlsRoute() throws {
        let today = try #require(URL(string: "plumb://today"))
        #expect(ShellRouting.route(forURL: today) == WindowRoute(repo: .all))
        let doc = try #require(URL(string: "plumb://repo/r1/doc/d9"))
        #expect(ShellRouting.route(forURL: doc) == WindowRoute(repo: .repo(id: "r1"), destination: .documents))
        let repo = try #require(URL(string: "plumb://repo/r1"))
        #expect(ShellRouting.route(forURL: repo) == WindowRoute(repo: .repo(id: "r1")))
    }

    @Test func foreignAndBrokenUrlsDoNotRoute() throws {
        #expect(try ShellRouting.route(forURL: #require(URL(string: "https://example.com"))) == nil)
        #expect(try ShellRouting.route(forURL: #require(URL(string: "plumb://repo"))) == nil)
    }

    @Test func menuBarRoutes() {
        #expect(ShellRouting.route(for: MenuBarRoute.today(.all)) == WindowRoute(repo: .all))
        #expect(ShellRouting.route(for: MenuBarRoute.item(repoID: "r1", itemID: "i")) == WindowRoute(repo: .repo(id: "r1")))
        #expect(ShellRouting.route(for: MenuBarRoute.app) == nil)
    }

    @Test func notificationResponsesRoute() {
        let route = WindowRoute(repo: .repo(id: "r1"))
        #expect(ShellRouting.route(for: NotificationResponse.openRoute(route)) == route)
        #expect(ShellRouting.route(for: NotificationResponse.openInEditor(repoID: "r1", docUID: "d")) == nil)
    }

    @Test func editorFilesStayInsideTheRepository() {
        #expect(ShellRouting.fileURL(localRoot: "/tmp/repo", path: "docs/a.md")?.path == "/tmp/repo/docs/a.md")
        #expect(ShellRouting.fileURL(localRoot: "/tmp/repo", path: "../etc/passwd") == nil)
        #expect(ShellRouting.fileURL(localRoot: "/tmp/repo", path: "docs/../../x") == nil)
        #expect(ShellRouting.fileURL(localRoot: "/tmp/repo", path: "/etc/passwd") == nil)
        #expect(ShellRouting.fileURL(localRoot: "/tmp/repo", path: "") == nil)
        #expect(ShellRouting.fileURL(localRoot: "", path: "a.md") == nil)
    }
}

@Suite("Shell app model")
struct ShellAppModelTests {
    @Test func launchOptionsReachTheEnvironment() {
        let app = ShellAppModel(
            arguments: ["Plumb", "-PlumbSocket", "/tmp/x.sock", "-PlumbFixedClock", "2026-11-25T09:00:00Z"],
            managesConnection: false
        )
        #expect(app.launchOptions.socketPath == "/tmp/x.sock")
        #expect(app.environment.launchOptions == app.launchOptions)
        #expect(app.environment.clock.now() == app.launchOptions.fixedClockInstant)
        #expect(app.environment.documentOpening != nil, "m6b-27's reader window opens Today's Open and Verify")
        #expect(app.environment.editorOpening != nil)
    }

    @Test func routesAskedForBeforeAWindowExistsOpenOnceOneAttaches() {
        let app = ShellAppModel(arguments: ["Plumb"], managesConnection: false)
        let route = WindowRoute(repo: .repo(id: "r1"))
        app.handle(.openRoute(route))
        var opened: [WindowRoute] = []
        app.attach { opened.append($0) }
        #expect(opened == [route])
        app.handle(.openRoute(WindowRoute(repo: .all)))
        #expect(opened.count == 2)
    }

    @Test func urlsOpenTheirRoute() throws {
        let app = ShellAppModel(arguments: ["Plumb"], managesConnection: false)
        var opened: [WindowRoute] = []
        app.attach { opened.append($0) }
        try app.handleURL(#require(URL(string: "plumb://repo/r2")))
        try app.handleURL(#require(URL(string: "mailto:x@y.z")))
        #expect(opened == [WindowRoute(repo: .repo(id: "r2"))])
    }

    @Test func theLaunchRouteIsUsedOnce() async {
        let app = ShellAppModel(arguments: ["Plumb", "-PlumbOpenRoute", "plumb://repo/r3"], managesConnection: false)
        #expect(await app.initialRoute() == WindowRoute(repo: .repo(id: "r3")))
    }
}

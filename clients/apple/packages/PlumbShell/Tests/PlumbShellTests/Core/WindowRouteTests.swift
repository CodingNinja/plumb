import Foundation
import PlumbClient
import PlumbShell
import Testing

@Suite("WindowRoute")
struct WindowRouteTests {
    static let scopes: [ScopeSelection] = [
        .defaultBranch, .workingTree, .branch(name: "feature/x"), .worktree(name: "agent-1"),
        .commit(id: "0123abcd", tag: nil), .commit(id: "89efcdab", tag: "v1.2"),
    ]

    static let destinations: [SidebarDestination] = SidebarDestination.rows
        + FindingsFilter.saved.map { .findings($0) }
        + [.findings(.heldByQuietStart(repoID: "telltale"))]

    static var routes: [WindowRoute] {
        var routes = destinations.map { WindowRoute(repo: .repo(id: "telltale"), destination: $0) }
        routes += scopes.map { WindowRoute(repo: .repo(id: "helm-ios"), scope: $0, destination: .documents) }
        routes.append(WindowRoute(repo: .all))
        return routes
    }

    @Test(arguments: routes)
    func codableRoundTrip(route: WindowRoute) throws {
        let data = try JSONEncoder().encode(route)
        let decoded = try JSONDecoder().decode(WindowRoute.self, from: data)
        #expect(decoded == route)
        #expect(decoded.hashValue == route.hashValue)
    }

    @Test func defaultsAreTodayOnTheDefaultBranch() {
        let route = WindowRoute(repo: .all)
        #expect(route.destination == .today)
        #expect(route.scope == .defaultBranch)
        #expect(route.wireScope == nil)
        #expect(RepoSelection.all.repoID == nil)
        #expect(RepoSelection.repo(id: "r").repoID == "r")
    }

    @Test(arguments: scopes)
    func scopeSurvivesTheWire(scope: ScopeSelection) {
        let wire = scope.scope(repoID: "telltale")
        #expect(wire.repoID == "telltale")
        #expect(ScopeSelection(wire) == scope)
    }

    @Test func wireKindsAndNames() {
        #expect(ScopeSelection.defaultBranch.scope(repoID: "r") == Scope(repoID: "r", kind: .default))
        #expect(ScopeSelection.workingTree.scope(repoID: "r").kind == .workingTree)
        #expect(ScopeSelection.commit(id: "abc", tag: "v1").scope(repoID: "r") == Scope(repoID: "r", kind: .commit, name: "v1", commit: "abc"))
        #expect(WindowRoute(repo: .repo(id: "r"), scope: .branch(name: "b")).wireScope == Scope(repoID: "r", kind: .branch, name: "b"))
        #expect(ScopeSelection.defaultBranch.isDefault)
        #expect(!ScopeSelection.workingTree.isDefault)
    }

    @Test func incompleteOrUnknownWireScopesAreRejected() {
        #expect(ScopeSelection(Scope(repoID: "r", kind: .branch)) == nil)
        #expect(ScopeSelection(Scope(repoID: "r", kind: .worktree)) == nil)
        #expect(ScopeSelection(Scope(repoID: "r", kind: .commit, name: "v1")) == nil)
        #expect(ScopeSelection(Scope(repoID: "r", kind: ScopeKind(rawValue: "future_kind"))) == nil)
    }

    @Test func aNewInstanceIsAnotherWindowOfTheSamePlace() throws {
        let route = WindowRoute(repo: .repo(id: "r1"), destination: .decisions)
        let tab = route.inNewInstance()
        #expect(tab != route, "an equal route would only focus the window that has it")
        #expect(tab.inNewInstance() != tab)
        #expect(tab.repo == route.repo && tab.destination == route.destination)
        let decoded = try JSONDecoder().decode(WindowRoute.self, from: JSONEncoder().encode(tab))
        #expect(decoded == tab)
    }

    @Test func aRouteSavedBeforeInstancesExistedStillDecodes() throws {
        let old = try JSONEncoder().encode(WindowRoute(repo: .all))
        var object = try #require(JSONSerialization.jsonObject(with: old) as? [String: Any])
        object.removeValue(forKey: "instance")
        let data = try JSONSerialization.data(withJSONObject: object)
        #expect(try JSONDecoder().decode(WindowRoute.self, from: data) == WindowRoute(repo: .all))
    }
}

import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import PlumbShellTestSupport
import PlumbSnapshotSupport
import SwiftUI
import Testing

private let telltale = "r_9776797959db"
private let helm = "r_743d614118b3"

/// A connected session, so the sidebar footer is not the offline line.
private let welcome = SessionWelcome(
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

/// Four-mode snapshots of the sidebar (APP_DESIGN 4.4): one repository, "All repositories", a non-default scope, while
/// indexing, paused, not connected, and with Differentiate Without Color. The model is loaded before the view is drawn
/// (the view's own `start()` only restarts the subscriptions), so a reference never depends on a race.
@Suite("Sidebar: snapshots")
@MainActor
struct SidebarSnapshotTests {
    private static let size = CGSize(width: 260, height: 560)

    private func eventually(_ condition: @MainActor () -> Bool) async -> Bool {
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while clock.now < deadline {
            if condition() { return true }
            try? await Task.sleep(for: .milliseconds(10))
        }
        return condition()
    }

    private func window(_ route: WindowRoute) -> WindowModel {
        WindowModel(route: route, defaults: UserDefaults(suiteName: "plumb.sidebar.snap.\(UUID().uuidString)") ?? .standard)
    }

    /// The fixtures-demo daemon (the same answers the app shows in demo mode).
    private func fixtureModel(route: WindowRoute, connected: Bool = true) async throws -> SidebarModel {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2))
        let connection = ConnectionModel()
        if connected { connection.apply(.connected(welcome)) }
        let model = SidebarModel(
            window: window(route), backend: backend, connection: connection,
            scopeFor: { repoID, selection in
                Scope(repoID: repoID, kind: selection.isDefault ? .default : selection.scope(repoID: repoID).kind, name: "main")
            }
        )
        model.start()
        let loaded = await eventually {
            !model.repos.isEmpty && model.progressLoaded && model.sessions != nil && (model.isAllRepositories || model.summary != nil)
        }
        #expect(loaded)
        model.stop()
        return model
    }

    /// A scripted daemon: one repository with the given summary.
    private func scriptedModel(
        route: WindowRoute, summary: ReposSummary, health: RepoHealth = .needsYou, connected: Bool = true
    ) async -> SidebarModel {
        let repo = MenuBarFixtures.repo("telltale", health: health, needs: 3)
        let backend = MenuBarTestBackend(repos: [repo], today: MenuBarFixtures.today(), summaries: [summary])
        let connection = ConnectionModel()
        if connected { connection.apply(.connected(welcome)) }
        let model = SidebarModel(window: window(route), backend: backend, connection: connection)
        model.start()
        #expect(await eventually { !model.repos.isEmpty && model.summary != nil })
        model.stop()
        if !connected { connection.apply(.stopped(.requested)) }
        return model
    }

    private func summary(
        _ scope: Scope, activity: IndexActivity = .idle, done: Int64 = 0, total: Int64 = 0, paused: Bool = false
    ) -> ReposSummary {
        var base = MenuBarFixtures.summary("telltale")
        base.scope = scope
        base.counts = SidebarCounts(
            today: 3, systems: 11, decisions: 23, ideas: 14, documents: 148, agentContext: 3, agentsLive: 0, findings: 19,
            safeToArchive: 9, conflicts: 2, agentFiles: 3
        )
        base.index = IndexFooter(activity: activity, done: done, total: total)
        base.watchingPaused = paused
        return base
    }

    private func frame(_ model: SidebarModel, differentiate: Bool = false) -> some View {
        SidebarView(model: model)
            .frame(width: Self.size.width, height: Self.size.height)
            .environment(\.dsOverrides, differentiate ? DSAppearanceOverrides(differentiateWithoutColor: true) : DSAppearanceOverrides())
    }

    private func snap(
        _ view: some View, named name: String, modes: [DSSnapshotMode] = DSSnapshotMode.allCases,
        testName: String = #function, line: UInt = #line
    ) async {
        for mode in modes {
            ShellSnapshot.assert(view, named: name, size: Self.size, modes: [mode], testName: testName, line: line)
            // One mode per render, then a real pause: the model suites wait on the main actor with 5 s deadlines, and a
            // bare yield hands them one turn per render (lesson 9).
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    @Test("one repository: Today badge, Knowledge, Sources, Activity with live marker and saved filters")
    func oneRepository() async throws {
        let model = try await fixtureModel(route: WindowRoute(repo: .repo(id: telltale)))
        await snap(frame(model), named: "repo")
    }

    @Test("All repositories: Today and the repository list with state words")
    func allRepositories() async throws {
        let model = try await fixtureModel(route: WindowRoute(repo: .all))
        await snap(frame(model), named: "all-repos")
    }

    @Test("a non-default scope tints the header 8% accent and shows the branch glyph and name")
    func nonDefaultScope() async {
        let scope = Scope(repoID: "telltale", kind: .branch, name: "feature/billing")
        let route = WindowRoute(repo: .repo(id: "telltale"), scope: .branch(name: "feature/billing"))
        let model = await scriptedModel(route: route, summary: summary(scope))
        #expect(model.isNonDefaultScope)
        // The reference is the intended look: the tint fills the header's whole width. Since the switcher became the
        // list's first row (92584b97) the tint is a box hugging the header's text, inset from the sidebar's edges, with
        // the repository name touching its left edge. Re-record this reference once the header row is fixed.
        await withKnownIssue("bug: the non-default scope tint no longer fills the sidebar header (92584b97); see handoffs/fp-06g1.md") {
            await snap(frame(model), named: "scope-branch")
        }
    }

    @Test("indexing: a static caption and a determinate bar, never a spinner")
    func indexing() async throws {
        let model = try await fixtureModel(route: WindowRoute(repo: .repo(id: helm)))
        #expect(model.footer == .indexing(done: 28, total: 44))
        await snap(frame(model), named: "indexing")
    }

    @Test("watching paused")
    func paused() async {
        let model = await scriptedModel(
            route: WindowRoute(repo: .repo(id: "telltale")),
            summary: summary(Scope(repoID: "telltale", kind: .default), paused: true), health: .paused
        )
        #expect(model.footer == .watchingPaused)
        await snap(frame(model), named: "paused")
    }

    @Test("not connected: the connection's one line")
    func notConnected() async {
        let model = await scriptedModel(
            route: WindowRoute(repo: .repo(id: "telltale")), summary: summary(Scope(repoID: "telltale", kind: .default)), connected: false
        )
        #expect(model.footer == .offline)
        await snap(frame(model), named: "offline")
    }

    @Test("Differentiate Without Color: state words stay beside the dots; indexing and scope states")
    func differentiateWithoutColor() async throws {
        let model = try await fixtureModel(route: WindowRoute(repo: .all))
        await snap(frame(model, differentiate: true), named: "all-repos-dwc", modes: [.light])
        let indexing = try await fixtureModel(route: WindowRoute(repo: .repo(id: helm)))
        await snap(frame(indexing, differentiate: true), named: "indexing-dwc", modes: [.light])
    }
}

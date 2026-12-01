import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import PlumbShellTestSupport
import PlumbSnapshotSupport
import SwiftUI
import Testing

private let repoID = "r_9776797959db"
private let light: [DSSnapshotMode] = [.light, .dark]

/// Light and dark renders of what qa-08 changed: the sidebar with its selected row and counts, "All repositories" as real
/// rows, the Scope pill, the menu's single-choice groups and the Open Quickly-style picker. References are recorded for
/// these screens only (design/Renders/sidebar-scope/ holds copies for review).
@Suite("qa-08: renders")
@MainActor
struct Qa08SnapshotTests {
    private static let size = CGSize(width: 260, height: 560)

    private func sidebar(route: WindowRoute) async throws -> SidebarModel {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2))
        let connection = ConnectionModel()
        connection.apply(.connected(Self.welcome))
        let window = WindowModel(route: route, defaults: UserDefaults(suiteName: "plumb.qa08.snap.\(UUID().uuidString)") ?? .standard)
        let model = SidebarModel(
            window: window, backend: backend, connection: connection,
            scopeFor: { repoID, selection in
                Scope(repoID: repoID, kind: selection.isDefault ? .default : selection.scope(repoID: repoID).kind, name: "main")
            }
        )
        model.start()
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while clock.now < deadline, !(!model.repos.isEmpty && model.progressLoaded && model.sessions != nil && (model.isAllRepositories || model.summary != nil)) {
            try? await Task.sleep(for: .milliseconds(10))
        }
        model.stop()
        return model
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

    private func snap(
        _ view: some View, named name: String, size: CGSize, testName: String = #function, line: UInt = #line
    ) async {
        for mode in light {
            ShellSnapshot.assert(view.background(Color.ds.bgContent), named: name, size: size, modes: [mode], testName: testName, line: line)
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    @Test("one repository: system section headers, secondary text, counts")
    func oneRepository() async throws {
        let model = try await sidebar(route: WindowRoute(repo: .repo(id: "r_9776797959db")))
        await snap(SidebarView(model: model).frame(width: Self.size.width, height: Self.size.height), named: "repo", size: Self.size)
    }

    @Test("All repositories: repositories are list rows with the system header")
    func allRepositories() async throws {
        let model = try await sidebar(route: WindowRoute(repo: .all))
        await snap(SidebarView(model: model).frame(width: Self.size.width, height: Self.size.height), named: "all-repos", size: Self.size)
    }

    private func scopes() -> [ScopeRow] {
        func s(_ kind: ScopeKind, _ name: String, commit: String? = nil) -> Scope {
            Scope(repoID: repoID, kind: kind, name: name, commit: commit)
        }
        return [
            ScopeRow(scope: s(.default, "main"), label: "main"),
            ScopeRow(scope: s(.worktree, "wt-billing"), label: "wt-billing", agent: "Claude Code", notInMain: NotInMain(docs: 3, conflicts: 1, findings: 0)),
            ScopeRow(scope: s(.branch, "feature/export"), label: "feature/export", notInMain: NotInMain(docs: 2, conflicts: 0, findings: 0)),
            ScopeRow(scope: s(.worktree, "wt-old"), label: "wt-old", state: .merged),
            ScopeRow(scope: s(.commit, "v1.1.0", commit: "9c1e4b7a0d2f"), label: "v1.1.0"),
        ]
    }

    private func scopeModel(_ selection: ScopeSelection = .defaultBranch) async -> ScopeModel {
        let window = WindowModel(
            route: WindowRoute(repo: .repo(id: repoID), scope: selection),
            defaults: UserDefaults(suiteName: "plumb.qa08.scope.\(UUID().uuidString)") ?? .standard
        )
        let rows = scopes()
        let result = ScopesListResult(
            current: rows[0].scope, defaultBranch: "main", workingTreeDirty: 3, scopes: rows, nextCursor: nil,
            meta: ResultMeta(snapshotID: "s", generation: 1, indexedAt: ShellSnapshot.now, stale: false)
        )
        let model = ScopeModel(window: window) { _ in result }
        await model.reload()
        return model
    }

    @Test("the pill: short title, glyph only for a non-default scope")
    func pills() async {
        let main = await scopeModel()
        let branch = await scopeModel(.branch(name: "feature/export"))
        let column = VStack(alignment: .leading, spacing: DS.Space.s) {
            ScopePill(model: main)
            ScopePill(model: branch)
        }
        .padding(DS.Space.s)
        .frame(width: 320, alignment: .leading)
        await snap(column, named: "pills", size: CGSize(width: 320, height: 88))
    }

    @Test("the menu's content: single-choice groups with the current row checked, merged row dimmed")
    func menu() async {
        let model = await scopeModel(.branch(name: "feature/export"))
        let column = VStack(alignment: .leading, spacing: DS.Space.xs) { ScopePill(model: model).menuContents }
            .font(.ds.body)
            .padding(DS.Space.m)
            .frame(width: 380, alignment: .leading)
        await snap(column, named: "menu", size: CGSize(width: 380, height: 420))
    }

    @Test("the picker: first row highlighted, Switch is the default button")
    func picker() async {
        let model = await scopeModel()
        let list = model.makePickerModel()
        await list.reload()
        let size = CGSize(width: 420, height: 360)
        await snap(ScopePicker(model: model, list: list).frame(width: size.width, height: size.height), named: "picker", size: size)
    }
}

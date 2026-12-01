import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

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

@MainActor
private func eventually(_ condition: @MainActor () -> Bool) async -> Bool {
    let clock = ContinuousClock()
    let deadline = clock.now + .seconds(30)
    while clock.now < deadline {
        if condition() { return true }
        try? await Task.sleep(for: .milliseconds(10))
    }
    return condition()
}

/// A scripted daemon with one repository and a Documents count of 152.
@MainActor
func qa08SidebarModel(route: WindowRoute) async -> SidebarModel {
    let repo = MenuBarFixtures.repo("telltale", health: .needsYou, needs: 3)
    var summary = MenuBarFixtures.summary("telltale", docs: 152)
    summary.counts = SidebarCounts(
        today: 3, systems: 11, decisions: 1, ideas: 14, documents: 152, agentContext: 0, agentsLive: 0, findings: 19,
        safeToArchive: 0, conflicts: 0, agentFiles: 0
    )
    let backend = MenuBarTestBackend(repos: [repo], today: MenuBarFixtures.today(), summaries: [summary])
    let connection = ConnectionModel()
    connection.apply(.connected(welcome))
    let window = WindowModel(route: route, defaults: UserDefaults(suiteName: "plumb.qa08.\(UUID().uuidString)") ?? .standard)
    let model = SidebarModel(window: window, backend: backend, connection: connection)
    model.start()
    _ = await eventually { !model.repos.isEmpty && model.summary != nil }
    model.stop()
    return model
}

@MainActor
@Suite("qa-08: sidebar")
struct Qa08SidebarTests {
    @Test("counts explain themselves: each neutral count says what it counts, in the hint and the tooltip")
    func countsExplain() async throws {
        try #require(ShellText.isCompiled(table: "Sidebar"), "run through make test-shell, which compiles the catalogs")
        let model = await qa08SidebarModel(route: WindowRoute(repo: .repo(id: "telltale")))
        let documents = model.row(for: .documents)
        #expect(String(localized: documents.accessibilityLabel) == "Documents, 152")
        #expect(documents.explanation.map { String(localized: $0) } == "152 documents Plumb is keeping track of")
        #expect(SidebarRowView(row: documents).hint.hasPrefix("152 documents Plumb is keeping track of"))
        let decisions = SidebarModel.explanation(of: .decisions, accessory: .count(1))
        #expect(decisions.map { String(localized: $0) } == "1 decision recorded in your documents")
        // The Findings row's explanation is the split, built in the row (see SidebarBadgeTests.findingsSplit).
        // Today and the agent-file warning already say what they count in their own spoken labels.
        #expect(SidebarModel.explanation(of: .today, accessory: .badge(3)) == nil)
        #expect(SidebarModel.explanation(of: .documents, accessory: .none) == nil)
    }

    @Test("a row's hint joins what its count counts and its shortcut")
    func hintJoins() async throws {
        try #require(ShellText.isCompiled(table: "Sidebar"), "run through make test-shell, which compiles the catalogs")
        let row = SidebarRow(
            destination: .documents, title: ShellText.sidebar("sidebar.live"), accessory: .count(2),
            accessibilityLabel: ShellText.sidebar("sidebar.live"), isAvailable: true, shortcutNumber: 4,
            explanation: SidebarModel.explanation(of: .documents, accessory: .count(2))
        )
        #expect(SidebarRowView(row: row).hint == "2 documents Plumb is keeping track of. Shortcut: Command 4")
    }

    @Test("SB-06: Add a Repository… runs the hook qa-12 wires, and reports when there is none")
    func addRepositoryHook() async {
        let model = await qa08SidebarModel(route: WindowRoute(repo: .all))
        #expect(model.addRepository() == false)
        var ran = 0
        model.addRepositoryAction = { ran += 1 }
        #expect(model.addRepository())
        #expect(ran == 1)
    }

    @Test("SB-03: repositories in All repositories are selectable rows that open the repository")
    func repoRowsSelect() async {
        let model = await qa08SidebarModel(route: WindowRoute(repo: .all))
        #expect(model.isAllRepositories)
        #expect(model.repoSelection == .all)
        model.selectRepo(.repo(id: model.switcherRepos[0].id))
        #expect(!model.isAllRepositories)
        #expect(model.repoSelection == .repo(id: model.switcherRepos[0].id))
    }
}

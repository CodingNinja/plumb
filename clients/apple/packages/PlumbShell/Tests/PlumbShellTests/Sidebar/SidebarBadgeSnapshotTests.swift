import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import PlumbShellTestSupport
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// Snapshots of the sidebar badges (b2-17), light and dark: done and cold-indexing, with counts 0, 3 and 2,169, and the
/// row labels at the default width, at the narrowest width and as a pseudo-localised long string (APP_DESIGN 8.10).
@Suite("Sidebar: badge snapshots")
@MainActor
struct SidebarBadgeSnapshotTests {
    private static let size = CGSize(width: SidebarMetrics.idealWidth, height: 560)
    private static let modes: [DSSnapshotMode] = [.light, .dark]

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

    /// A repository whose every counted row (and Agent Context) carries `count`; `indexing` is a cold index run.
    private func model(count: Int64, indexing: Bool) async -> SidebarModel {
        var summary = MenuBarFixtures.summary("telltale")
        summary.counts = SidebarCounts(
            today: count, systems: count, decisions: count, ideas: count, documents: count == 0 ? 196 : count,
            agentContext: count, agentsLive: 0, findings: count, safeToArchive: count, conflicts: count, agentFiles: count
        )
        summary.index = IndexFooter(activity: indexing ? .indexing : .idle, done: indexing ? 412 : 0, total: indexing ? 2300 : 0)
        let repo = MenuBarFixtures.repo("telltale", health: .calm, needs: count)
        let backend = MenuBarTestBackend(repos: [repo], today: MenuBarFixtures.today(), summaries: [summary])
        let connection = ConnectionModel()
        connection.apply(.connected(Self.welcome))
        let window = WindowModel(
            route: WindowRoute(repo: .repo(id: "telltale")),
            defaults: UserDefaults(suiteName: "plumb.sidebar.badgesnap.\(UUID().uuidString)") ?? .standard
        )
        let model = SidebarModel(window: window, backend: backend, connection: connection)
        model.start()
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while clock.now < deadline, model.summary == nil || model.repos.isEmpty {
            try? await Task.sleep(for: .milliseconds(10))
        }
        model.stop()
        return model
    }

    private func snap(_ view: some View, named name: String, size: CGSize = Self.size, testName: String = #function, line: UInt = #line) async {
        for mode in Self.modes {
            ShellSnapshot.assert(
                view.frame(width: size.width, height: size.height),
                named: name, size: size, modes: [mode], testName: testName, line: line
            )
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    @Test("done: counts of 0 show no badges; 3 and 2,169 show the count, and Agent Context a warning")
    func done() async {
        for (name, count) in [("done-0", Int64(0)), ("done-3", 3), ("done-2169", 2169)] {
            await snap(SidebarView(model: model(count: count, indexing: false)), named: name)
        }
    }

    @Test("cold index: a 0 is never drawn as a count; counts already above 0 show")
    func indexing() async {
        for (name, count) in [("indexing-0", Int64(0)), ("indexing-3", 3), ("indexing-2169", 2169)] {
            await snap(SidebarView(model: model(count: count, indexing: true)), named: name)
        }
    }

    @Test("a short window: the indexing footer sits on a bar under the rows and covers none of them")
    func shortWindowWhileIndexing() async {
        let size = CGSize(width: SidebarMetrics.idealWidth, height: 400)
        await snap(SidebarView(model: model(count: 0, indexing: true)), named: "indexing-short", size: size)
    }

    /// The longest rows of the sidebar with a pseudo-localised label (140% expansion, accents, brackets) and a badge.
    private var longRows: some View {
        func row(_ destination: SidebarDestination, _ title: String, _ accessory: SidebarAccessory) -> some View {
            SidebarRowView(row: SidebarRow(
                destination: destination, title: LocalizedStringResource(stringLiteral: title), accessory: accessory,
                accessibilityLabel: LocalizedStringResource(stringLiteral: title), isAvailable: true, shortcutNumber: nil
            ))
        }
        return List {
            Section {
                row(.agentContext, "[Àgéñt Çóñtéxt ~~~~]", .warning(2169))
                row(.documents, "[Dóçúméñtš ~~~~]", .count(2169))
            } header: { Text(verbatim: "Sources") }
            Section {
                row(.findings(.safeToArchive), "[Šáfé tó árçhívé ~~~~~~]", .count(2169))
                row(.systems, "[Šýštéméš ~~~~]", .count(12))
            } header: { Text(verbatim: "Knowledge") }
        }
        .listStyle(.sidebar)
    }

    @Test("pseudo-localised long labels fit at the default width")
    func pseudoLocalisedAtIdealWidth() async {
        await snap(longRows, named: "pseudo-ideal")
    }

    @Test("dragged to the narrowest width, labels truncate at the tail")
    func narrowest() async {
        await snap(longRows, named: "pseudo-min", size: CGSize(width: SidebarMetrics.minWidth, height: 560))
    }
}

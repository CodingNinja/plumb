import AppKit
import Foundation
import PlumbClient
import PlumbCore
import PlumbDesign
@testable import PlumbShell
import PlumbSnapshotSupport
import SwiftUI
import Testing

private typealias F = MenuBarFixtures

/// Four-mode snapshots of the menu bar panel (calm, needs you, drifting, paused, empty, lost access) and of the four
/// plumb.bob glyph states (APP_DESIGN 4.10). Every model is loaded before it is drawn.
@Suite("MenuBar: snapshots")
@MainActor
struct MenuBarSnapshotTests {
    private static let panelSize = CGSize(width: 340, height: 560)
    private static let glyphSize = CGSize(width: 64, height: 56)

    private func eventually(_ condition: @MainActor () -> Bool) async -> Bool {
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while clock.now < deadline {
            if condition() { return true }
            try? await Task.sleep(for: .milliseconds(10))
        }
        return condition()
    }

    private func loaded(
        _ repos: [RepoRow], summaries: [ReposSummary] = [], focus: String? = nil, queue: [TodayItem] = [], today: TodaySummary = F.today()
    ) async -> MenuBarModel {
        let backend = MenuBarTestBackend(repos: repos, today: today, summaries: summaries)
        backend.setQueue(queue)
        let model = MenuBarModel(
            backend: backend, clock: FixedClock(F.now), writeMeta: WriteMetaFactory(makeID: { "id" }),
            focusedRepoID: focus, locale: DSSnapshotEnvironment.locale
        )
        model.start()
        #expect(await eventually {
            model.reposLoaded && model.today != nil && model.queueState != .loading && (focus == nil || model.stats != nil || summaries.isEmpty)
        })
        model.stop()
        return model
    }

    /// The panel as the app hosts it: the app always passes Add Repository (MenuBarScene, MainWindowScenes), so the
    /// empty state shows a live "Add a repository…" button here too, not the disabled one of a host without the flow.
    private func panel(_ model: MenuBarModel, differentiate: Bool = false) -> some View {
        MenuBarPanel(model: model, opening: MenuBarOpening { _ in }, addRepository: {})
            .background(Color.ds.bgContent)
            .environment(\.dsOverrides, differentiate ? DSAppearanceOverrides(differentiateWithoutColor: true) : DSAppearanceOverrides())
    }

    private func snap(
        _ view: some View, named name: String, size: CGSize, modes: [DSSnapshotMode] = DSSnapshotMode.allCases,
        testName: String = #function, line: UInt = #line
    ) async {
        for mode in modes {
            ShellSnapshot.assert(view, named: name, size: size, modes: [mode], testName: testName, line: line)
            // One mode per render, then a real pause: the model suites wait on the main actor with 5 s deadlines, and a
            // bare yield hands them one turn per render (lesson 9).
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    private static let top = TodayItemRef(itemID: "i1", kind: .finding, title: "ENGINE_ARCH refs deleted code")
    private static let conflict = TodayItemRef(itemID: "i2", kind: .conflict, title: "CLAUDE.md vs .cursor/rules conflict")

    /// What Today's handful holds: the sentence above the rows counts these.
    private static func queue(_ count: Int, repo: String = "telltale") -> [TodayItem] {
        let titles = ["ENGINE_ARCH refs deleted code", "CLAUDE.md vs .cursor/rules conflict", "README setup steps changed", "API.md mentions a removed flag",
                      "Two documents disagree on the retry limit", "Release notes skipped a breaking change", "Glossary defines a term twice"]
        return (0 ..< count).map { index in
            var item = TodayFixtures.item("q\(index)", kind: index == 1 ? .conflict : .finding, repo: repo, severity: index == 1 ? .high : .medium)
            item.title = titles[index % titles.count]
            item.repoName = repo
            return item
        }
    }

    @Test("calm: every repository quiet, no top items")
    func calm() async {
        let model = await loaded([F.repo("telltale"), F.repo("edge-proxy")], summaries: [F.summary("telltale")], focus: "telltale", today: F.today(needs: 0))
        #expect(model.glyph == .calm)
        #expect(model.briefing.phase == .ready)
        #expect(model.briefing.items.isEmpty)
        await snap(panel(model), named: "calm", size: Self.panelSize)
    }

    @Test("needs you: count, the live session line and the top item")
    func needsYou() async {
        let live = LiveSessionRef(sessionID: "s", agent: "Claude Code", docsTouched: 2)
        let model = await loaded(
            [F.repo("telltale", health: .needsYou, needs: 3, top: Self.top, live: live), F.repo("edge-proxy")],
            summaries: [F.summary("telltale")], focus: "telltale", queue: Self.queue(3)
        )
        #expect(model.glyph == .needsYou)
        #expect(model.briefing.items.count == 3)
        await snap(panel(model), named: "needs-you", size: Self.panelSize)
        await snap(panel(model, differentiate: true), named: "needs-you-dwc", size: Self.panelSize, modes: [.light])
    }

    @Test("drifting: a broken source of truth or agent file")
    func drifting() async {
        let model = await loaded(
            [F.repo("telltale", health: .needsYou, needs: 3, top: Self.top), F.repo("helm-ios", health: .drifting, top: Self.conflict), F.repo("edge-proxy")],
            summaries: [F.summary("telltale")], focus: "telltale", queue: Self.queue(7)
        )
        #expect(model.glyph == .drifting)
        #expect(model.briefing.items.count == 5)
        #expect(model.briefing.moreLine != nil)
        await snap(panel(model), named: "drifting", size: Self.panelSize)
    }

    @Test("checking: Today has not answered yet, the sentence says so")
    func checking() async {
        var settling = F.today()
        settling.settling = true
        let model = await loaded([F.repo("telltale", health: .needsYou, needs: 3)], summaries: [F.summary("telltale")], focus: "telltale", queue: Self.queue(2), today: settling)
        #expect(model.briefing.phase == .checking)
        await snap(panel(model), named: "checking", size: Self.panelSize)
    }

    @Test("offline: the helper is not answering, the sentence says Plumb isn't connected")
    func offline() async {
        let model = await loaded([F.repo("telltale", health: .needsYou, needs: 3)], summaries: [F.summary("telltale")], focus: "telltale", queue: Self.queue(3))
        // The helper stopped answering: the panel's task starts the model again when it draws, so the connection says it.
        let connection = ConnectionModel()
        connection.reconnector = { nil }
        connection.apply(.stopped(.refused(code: 4403, reason: "forbidden")))
        model.connection = connection
        await snap(panel(model), named: "offline", size: Self.panelSize)
    }

    @Test("paused: Watching paused with Resume")
    func paused() async {
        let model = await loaded([F.repo("telltale", health: .paused, state: .paused), F.repo("helm-ios", health: .paused, state: .paused)])
        #expect(model.glyph == .paused)
        #expect(model.isWatchingPaused)
        await snap(panel(model), named: "paused", size: Self.panelSize)
    }

    @Test("empty: no repositories yet")
    func empty() async {
        let model = await loaded([])
        #expect(model.isEmpty)
        await snap(panel(model), named: "empty", size: Self.panelSize)
    }

    @Test("lost access: the row names the repository, says what to check and offers Show in Finder")
    func lostAccess() async {
        let model = await loaded([F.repo("telltale"), F.repo("old-repo", health: .lostAccess, state: .missing, root: "/Volumes/Archive/old-repo")], summaries: [F.summary("telltale")], focus: "telltale")
        await snap(panel(model), named: "lost-access", size: Self.panelSize)
        await snap(panel(model, differentiate: true), named: "lost-access-dwc", size: Self.panelSize, modes: [.light])
    }

    @Test("the four plumb.bob glyph states, template-tinted for the light and dark menu bar")
    func glyphs() async {
        let fixtures: [(String, [RepoRow])] = [
            ("calm", [F.repo("a")]),
            ("needs-you", [F.repo("a", health: .needsYou, needs: 2)]),
            ("drifting", [F.repo("a", health: .drifting)]),
            ("paused", [F.repo("a", health: .paused, state: .paused)]),
        ]
        var models: [MenuBarModel] = []
        for (_, repos) in fixtures {
            models.append(await loaded(repos))
        }
        let size = CGSize(width: Self.glyphSize.width * 4, height: Self.glyphSize.height)
        let row = HStack(spacing: 0) {
            ForEach(Array(models.enumerated()), id: \.offset) {
                MenuBarGlyph(model: $0.element)
                    .scaleEffect(2.5)
                    .frame(width: Self.glyphSize.width, height: Self.glyphSize.height)
            }
        }
        .foregroundStyle(Color.ds.labelPrimary)
        .frame(width: size.width, height: size.height)
        .background(Color.ds.bgRaised)
        await snap(row, named: "glyphs-calm-needs-you-drifting-paused", size: size)
    }
}

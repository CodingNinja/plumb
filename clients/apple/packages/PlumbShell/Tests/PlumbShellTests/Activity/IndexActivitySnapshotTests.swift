import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// Snapshots of the indexing activity popover (b2-22), light and dark: indexing (with a determinate stage and with the
/// brief's example), idle, stopped with a plain reason, paused, folder missing, not connected, several repositories and
/// a pseudo-localised long string. The popover is drawn at its real width on the system popover background.
@Suite("Index activity: snapshots")
@MainActor
struct IndexActivitySnapshotTests {
    private typealias F = ActivityFixtures
    private static let modes: [DSSnapshotMode] = [.light, .dark]

    private func content(_ state: IndexActivityContent.State) -> some View {
        IndexActivityContent(state: state, now: F.now)
            .background(.regularMaterial)
            .background(Color(nsColor: .windowBackgroundColor))
    }

    private func sections(_ repos: [IndexActivityRepo], focus: String? = "telltale") -> IndexActivityContent.State {
        .sections(IndexActivityPresenter.sections(repos: repos, focus: focus, now: F.now))
    }

    private func snap(_ state: IndexActivityContent.State, named name: String, height: CGFloat, testName: String = #function, line: UInt = #line) async {
        let size = CGSize(width: IndexActivityContent.width, height: height)
        for mode in Self.modes {
            ShellSnapshot.assert(
                content(state).frame(width: size.width, height: size.height, alignment: .top),
                named: name, size: size, modes: [mode], testName: testName, line: line
            )
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    /// The inline checklist the sidebar footer grows during a big run, at the sidebar's ideal width on the bar material.
    private func inline(_ repo: IndexActivityRepo, named name: String, height: CGFloat, testName: String = #function, line: UInt = #line) async {
        let stages = IndexActivityPresenter.section(repo, showsName: false, now: F.now).stages
        let size = CGSize(width: SidebarMetrics.idealWidth, height: height)
        for mode in Self.modes {
            ShellSnapshot.assert(
                IndexActivityStages(stages: stages, now: F.now)
                    .background(.bar).background(Color(nsColor: .windowBackgroundColor))
                    .frame(width: size.width, height: size.height, alignment: .top),
                named: name, size: size, modes: [mode], testName: testName, line: line
            )
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    @Test("running with a known total: a spinner, 1,240 of 4,310 files, a bar and its time; the others wait")
    func runningKnownTotal() async {
        await inline(F.reading(), named: "inline-known", height: 190)
    }

    @Test("running with no total, nothing moved for 25 s: 1,240 commits so far and 'Still working'")
    func runningStillWorking() async {
        await inline(F.stalled(), named: "inline-still-working", height: 190)
    }

    @Test("checking: 6 of 14 checks, the other worktrees waiting")
    func checking() async {
        await inline(F.indexing(), named: "inline-checking", height: 240)
    }

    @Test("finished: every stage done with its count and time")
    func finished() async {
        var repo = F.indexing()
        repo.stages = repo.stages.map { stage in
            var s = stage
            s.status = .done
            s.count = max(s.count, 14)
            s.startedAt = F.ago(100)
            s.finishedAt = F.ago(60)
            return s
        }
        await inline(repo, named: "inline-finished", height: 200)
    }

    @Test("the log popover while indexing: lines roll up, the live line ticks")
    func logIndexing() async {
        await snap(sections([F.indexing()]), named: "log-indexing", height: 360)
        await snap(sections([F.stalled()]), named: "log-still-working", height: 250)
    }

    @Test("a long log shows its newest lines at the bottom (it follows the end)")
    func logScrolled() async {
        await snap(sections([F.longLog()]), named: "log-long", height: 460)
    }

    @Test("idle: up to date with its log, and never indexed")
    func idle() async {
        await snap(sections([F.idle()]), named: "idle", height: 330)
        await snap(sections([IndexActivityRepo(repoID: "telltale", name: "telltale", state: .idle, stages: [], events: [])]), named: "not-indexed", height: 160)
    }

    @Test("problems say why in plain words: stopped, paused, folder missing, not connected, unavailable")
    func problems() async {
        await snap(sections([F.stopped()]), named: "stopped", height: 340)
        await snap(sections([F.paused()]), named: "paused", height: 250)
        await snap(sections([F.offline()]), named: "offline", height: 200)
        await snap(.disconnected, named: "disconnected", height: 100)
        await snap(.unavailable, named: "unavailable", height: 120)
        await snap(.loading, named: "loading", height: 60)
    }

    @Test("several repositories indexing: one block each, the window's first")
    func several() async {
        await snap(sections([F.reading(id: "a", name: "telltale"), F.indexing(id: "b", name: "plumb")], focus: "b"), named: "several", height: 560)
    }

    @Test("a long string does not clip: stage titles wrap")
    func longStrings() async {
        var repo = F.indexing()
        repo.stages[3] = F.stage(
            "checking", "Checking the long-named default branch of this very large repository", .running, done: 6, total: 14,
            unit: "checks", startedAgo: 100, movedAgo: 30
        )
        await inline(repo, named: "inline-long", height: 280)
    }

    // MARK: In the sidebar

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

    /// The real sidebar while a big run is on: the stages sit between the rows and the bar, pushing the rows up.
    private func sidebar(_ repo: IndexActivityRepo) async -> SidebarView {
        var summary = MenuBarFixtures.summary("telltale")
        summary.index = IndexFooter(activity: .indexing, done: 1240, total: 4310)
        let backend = MenuBarTestBackend(repos: [MenuBarFixtures.repo("telltale")], today: MenuBarFixtures.today(), summaries: [summary])
        let connection = ConnectionModel()
        connection.apply(.connected(Self.welcome))
        let window = WindowModel(
            route: WindowRoute(repo: .repo(id: "telltale")),
            defaults: UserDefaults(suiteName: "plumb.activity.snap.\(UUID().uuidString)") ?? .standard
        )
        let activity = IndexActivityModel(reader: ActivityReader([repo]), focusRepoID: { "telltale" }, now: { F.now })
        let model = SidebarModel(window: window, backend: backend, connection: connection, activity: activity)
        model.start()
        activity.refresh()
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while clock.now < deadline, model.summary == nil || model.repos.isEmpty || !activity.inlineLatched {
            try? await Task.sleep(for: .milliseconds(10))
        }
        model.stop()
        return SidebarView(model: model)
    }

    @Test("in the sidebar: a big run grows the stages above the bar; the rows stay readable above it")
    func inSidebar() async {
        let size = CGSize(width: SidebarMetrics.idealWidth, height: 640)
        let view = await sidebar(F.reading())
        for mode in Self.modes {
            ShellSnapshot.assert(view.frame(width: size.width, height: size.height), named: "sidebar-inline", size: size, modes: [mode])
            try? await Task.sleep(for: .milliseconds(40))
        }
    }
}

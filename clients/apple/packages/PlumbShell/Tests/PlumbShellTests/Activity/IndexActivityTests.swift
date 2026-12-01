import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// The indexing activity popover's model and presenter (b2-22): which block each state gets, what a stage row says in
/// each status, and when the model asks the daemon again.
@Suite("Index activity")
@MainActor
struct IndexActivityTests {
    private typealias F = ActivityFixtures

    private func sections(_ repos: [IndexActivityRepo], focus: String? = "telltale") -> [IndexActivitySection] {
        IndexActivityPresenter.sections(repos: repos, focus: focus, now: F.now)
    }

    // MARK: Presenter: states

    @Test("indexing: the checklist with a glyph per status, counts, times and the right bar")
    func indexing() throws {
        let section = try #require(sections([F.indexing()]).first)
        #expect(section.kind == .indexing)
        #expect(section.elapsed == .since(F.ago(130)))
        #expect(section.stages.map(\.glyph) == [.done, .done, .done, .running, .waiting])
        #expect(section.stages.map(\.id) == ["history", "files", "documents", "checking", "others"])
        // A finished stage carries its fixed time; the running one counts up from its start; a waiting one has none.
        #expect(section.stages[0].elapsed == .fixed(12))
        #expect(section.stages[3].elapsed == .since(F.ago(100)))
        #expect(section.stages[4].elapsed == .none)
        #expect(section.stages[0].detail == nil)
        // The running stage is alive: its count and a bar (6 of 14 checks), not a bare label.
        #expect(section.stages[3].live?.hasPrefix("6 of 14") == true)
        #expect(abs((section.stages[3].fraction ?? 0) - 6.0 / 14.0) < 0.0001)
        #expect(section.stages[3].count == nil, "a running stage shows its count on the live line, not on the right")
        #expect(section.large)
        #expect(section.running?.id == "checking")
    }

    @Test("the log keeps the daemon's order (newest last), the ids of lines that update in place, and which lines are live")
    func log() throws {
        let section = try #require(sections([F.indexing()]).first)
        #expect(section.log.count == 10)
        #expect(section.log.first?.text == "Started indexing" && section.log.last?.text == "Checked 6 of 14 checks in main")
        #expect(section.log.last?.id == "checking.progress" && section.log.last?.live == true)
        #expect(section.log.filter(\.live).count == 1)
        #expect(Set(section.log.map(\.id)).count == section.log.count, "ids are unique, so a row updates in place")
        let plain = IndexActivityLogView(lines: section.log, now: F.now).plainText.split(separator: "\n")
        #expect(plain.count == 10 && plain.last?.contains("Checked 6 of 14 checks in main · ") == true, "the copy has the ticking time of a live line")
    }

    @Test("a count that has not moved for 10 s says it is still working, with what; a moving one does not")
    func stillWorking() throws {
        let stalled = try #require(sections([F.stalled()]).first?.running)
        #expect(stalled.live?.contains("1,240") == true && stalled.fraction == nil, "no total: a count so far, no bar")
        #expect(stalled.stillWorking?.contains("reading history") == true, "\(String(describing: stalled.stillWorking))")
        let moving = try #require(sections([F.reading()]).first?.running)
        #expect(moving.stillWorking == nil && moving.live?.hasPrefix("1,240 of 4,310") == true)
        #expect(moving.fraction != nil)
    }

    @Test("an estimate shows only when the model has a steady one, and never next to 'still working'")
    func etaShown() throws {
        let steady = IndexActivityPresenter.sections(repos: [F.reading()], focus: "telltale", now: F.now) { _, _ in 130 }
        #expect(try #require(steady.first?.running).eta?.contains("2") == true)
        let none = IndexActivityPresenter.sections(repos: [F.reading()], focus: "telltale", now: F.now)
        #expect(try #require(none.first?.running).eta == nil)
        let stalled = IndexActivityPresenter.sections(repos: [F.stalled()], focus: "telltale", now: F.now) { _, _ in 130 }
        #expect(try #require(stalled.first?.running).eta == nil)
        #expect(IndexActivityPresenter.etaText(3) == nil && IndexActivityPresenter.etaText(40) != nil)
    }

    @Test("a stage that counts shows a determinate bar and 'x of y'; the bar never passes full")
    func determinate() throws {
        let section = try #require(sections([F.reading()]).first)
        let files = try #require(section.stages.first { $0.id == "files" })
        #expect(abs((files.fraction ?? 0) - 1240.0 / 4310.0) < 0.0001)
        #expect(files.glyph == .running)
        let over = F.stage("files", "Reading files", .running, done: 90, total: 50)
        #expect(IndexActivityPresenter.stage(over).fraction == 1)
        let unknown = F.stage("history", "Reading history", .running, done: 500, total: 0, unit: "commits")
        #expect(IndexActivityPresenter.stage(unknown).fraction == nil)
    }

    @Test("idle: up to date with when it was last indexed, no checklist, the recent events")
    func idle() throws {
        let section = try #require(sections([F.idle()]).first)
        #expect(section.kind == .upToDate)
        #expect(section.stages.isEmpty)
        #expect(section.elapsed == .none)
        #expect(section.log.last?.text == "Finished indexing" && !section.large)
        let note = try #require(section.note)
        #expect(note.contains("·"), "last indexed and how long the run took: \(note)")
    }

    @Test("a repository never indexed is 'not indexed yet', not 'up to date'")
    func neverIndexed() throws {
        let fresh = IndexActivityRepo(repoID: "telltale", name: "telltale", state: .idle, stages: [], events: [])
        #expect(try #require(sections([fresh]).first).kind == .notIndexed)
    }

    @Test("paused, stopped and offline say why in the daemon's plain words; stopped keeps the stage that stopped")
    func problems() throws {
        let paused = try #require(sections([F.paused()]).first)
        #expect(paused.kind == .paused && paused.note == F.paused().reason && paused.stages.isEmpty)
        let offline = try #require(sections([F.offline()]).first)
        #expect(offline.kind == .offline && offline.note == F.offline().reason)
        let stopped = try #require(sections([F.stopped()]).first)
        #expect(stopped.kind == .stopped && stopped.note == F.stopped().reason)
        #expect(stopped.stages.map(\.glyph) == [.done, .failed, .waiting])
    }

    @Test("a stage row reads as one VoiceOver sentence: title, status, count, time")
    func spoken() {
        let done = IndexActivityPresenter.stage(F.stage("history", "Read history", .done, count: 2171, unit: "commits", took: 12))
        #expect(done.spoken.hasPrefix("Read history, "))
        #expect(done.spoken.contains("2") && done.spoken.split(separator: ",").count >= 3, "\(done.spoken)")
        let waiting = IndexActivityPresenter.stage(F.stage("others", "Other worktrees", .waiting, count: 85))
        #expect(waiting.count != nil && waiting.elapsed == .none)
    }

    @Test("a unit the app has no words for is shown as the daemon sent it; no unit shows the bare number")
    func units() {
        #expect(IndexActivityPresenter.unitCount(3, unit: "snapshots").hasSuffix("snapshots"))
        #expect(!IndexActivityPresenter.unitCount(3, unit: nil).contains(" "))
    }

    @Test("an unknown stage id is shown by its title: new stages need no client change")
    func unknownStage() {
        let row = IndexActivityPresenter.stage(F.stage("brand_new", "Counting beans", .running, done: 1, total: 4))
        #expect(row.title == "Counting beans" && row.glyph == .running)
    }

    // MARK: Presenter: which repositories

    @Test("one block per repository that is indexing, the window's repository first")
    func severalRepos() {
        let all = sections([F.idle(id: "a", name: "a"), F.indexing(id: "b", name: "b"), F.indexing(id: "c", name: "c")], focus: "c")
        #expect(all.map(\.id) == ["c", "b"])
        let namesShown = all.map(\.showsName)
        #expect(!namesShown.contains(false))
    }

    @Test("a window on one repository always shows it, even when idle; a single block does not repeat the name")
    func focused() throws {
        let only = sections([F.idle(id: "a", name: "a"), F.indexing(id: "b", name: "b")], focus: "a")
        #expect(only.map(\.id) == ["a", "b"])
        let single = sections([F.idle(id: "a", name: "a"), F.idle(id: "b", name: "b")], focus: "a")
        #expect(single.map(\.id) == ["a"] && single[0].showsName == false)
    }

    @Test("in All repositories with nothing indexing, every repository has its line")
    func allRepositories() {
        let all = sections([F.idle(id: "a", name: "a"), F.paused(id: "b", name: "b")], focus: nil)
        #expect(all.map(\.id) == ["a", "b"])
    }

    // MARK: Model

    private func wait(_ model: IndexActivityModel, until done: @MainActor () -> Bool) async {
        let deadline = ContinuousClock.now + .seconds(30)
        while ContinuousClock.now < deadline, !done() { try? await Task.sleep(for: .milliseconds(5)) }
        _ = model
    }

    @Test("opening asks the daemon, and the answer is what the popover shows")
    func opensAndLoads() async {
        let reader = ActivityReader([F.indexing()])
        let model = IndexActivityModel(reader: reader, focusRepoID: { "telltale" })
        #expect(model.phase == .loading)
        model.toggle()
        #expect(model.isPresented)
        await wait(model) { model.phase == .loaded }
        #expect(model.phase == .loaded && reader.asks == 1)
        #expect(model.sections(now: F.now).first?.kind == .indexing)
        model.toggle()
        #expect(!model.isPresented)
    }

    @Test("progress asks again, a burst of it folds into a few asks, closed or open")
    func refreshesOnProgress() async {
        let reader = ActivityReader([F.reading()])
        let model = IndexActivityModel(reader: reader, focusRepoID: { "telltale" })
        model.progressMoved()
        await wait(model) { reader.asks == 1 }
        #expect(reader.asks == 1, "closed: the inline panel still needs fresh numbers")
        model.isPresented = true
        await wait(model) { model.phase == .loaded }
        let before = reader.asks
        reader.set([F.indexing()])
        for _ in 0 ..< 10 { model.progressMoved() }
        await wait(model) { model.sections(now: F.now).first?.stages.count == 5 }
        #expect(model.sections(now: F.now).first?.stages.count == 5)
        #expect(reader.asks - before <= 4, "ten events are a few asks, not ten: \(reader.asks - before)")
    }

    @Test("a failed ask keeps what is shown; with nothing shown yet it says unavailable, and Try Again asks again")
    func failures() async {
        let reader = ActivityReader([])
        reader.fail(true)
        let model = IndexActivityModel(reader: reader, focusRepoID: { "telltale" })
        model.isPresented = true
        await wait(model) { model.phase == .unavailable }
        #expect(model.phase == .unavailable)
        reader.fail(false)
        reader.set([F.indexing()])
        model.refresh()
        await wait(model) { model.phase == .loaded }
        #expect(model.phase == .loaded)
        reader.fail(true)
        model.refresh()
        await wait(model) { reader.asks >= 3 }
        try? await Task.sleep(for: .milliseconds(50))
        #expect(model.phase == .loaded, "old data stays when a later ask fails")
    }

    @Test("a backend that cannot answer index.activity gives unavailable, not a crash")
    func noReader() {
        let model = IndexActivityModel(reader: nil)
        model.isPresented = true
        #expect(model.phase == .unavailable)
    }

    @Test("not connected is its own state, whatever data the model holds")
    func disconnected() {
        let model = IndexActivityModel(reader: nil, isOffline: { true })
        #expect(model.isDisconnected)
    }

    // MARK: Footer and menu

    @Test("the footer opens the popover; so does the menu command's toggle; the sidebar forwards progress to it")
    func footerOpens() async throws {
        let reader = ActivityReader([F.indexing()])
        let activity = IndexActivityModel(reader: reader, focusRepoID: { "telltale" })
        let backend = MenuBarTestBackend(repos: [MenuBarFixtures.repo("telltale")], today: MenuBarFixtures.today(), summaries: [MenuBarFixtures.summary("telltale")])
        let window = WindowModel(
            route: WindowRoute(repo: .repo(id: "telltale")),
            defaults: UserDefaults(suiteName: "plumb.activity.\(UUID().uuidString)") ?? .standard
        )
        let sidebar = SidebarModel(window: window, backend: backend, activity: activity)
        #expect(!sidebar.activity.isPresented)
        SidebarFooterView(model: sidebar).openActivity()
        #expect(sidebar.activity.isPresented)
        await wait(activity) { activity.phase == .loaded }
        #expect(activity.phase == .loaded)
        SidebarFooterView(model: sidebar).openActivity()
        #expect(!sidebar.activity.isPresented, "a second click closes it")
    }
}

extension IndexActivityTests {
    @Test("a first index (or one the daemon calls large) earns the inline panel; it stays until the run ends")
    func inlinePanel() async {
        let reader = ActivityReader([F.indexing()])
        let model = IndexActivityModel(reader: reader, focusRepoID: { "telltale" })
        #expect(model.inlineSection(now: F.now) == nil)
        model.refresh()
        await wait(model) { model.inlineLatched }
        #expect(model.inlineSection(now: F.now)?.running?.id == "checking")
        // The run is still going but no longer says large: the panel does not flicker closed.
        var small = F.indexing()
        small.large = false
        reader.set([small])
        model.refresh()
        await wait(model) { reader.asks >= 2 }
        try? await Task.sleep(for: .milliseconds(50))
        #expect(model.inlineLatched)
        reader.set([F.idle()])
        model.refresh()
        await wait(model) { !model.inlineLatched }
        #expect(model.inlineSection(now: F.now) == nil, "the panel collapses back to the slim bar when the work is done")
    }

    @Test("a small update keeps the slim bar")
    func smallUpdate() async {
        var small = F.reading()
        small.large = false
        let reader = ActivityReader([small])
        let model = IndexActivityModel(reader: reader, focusRepoID: { "telltale" })
        model.refresh()
        await wait(model) { model.phase == .loaded }
        #expect(!model.inlineLatched && model.inlineSection(now: F.now) == nil)
    }

    @Test("not connected: no inline panel, whatever was loaded before")
    func inlineNeedsConnection() async {
        let offline = OfflineBox()
        let reader = ActivityReader([F.indexing()])
        let model = IndexActivityModel(reader: reader, focusRepoID: { "telltale" }, isOffline: { offline.value })
        model.refresh()
        await wait(model) { model.inlineLatched }
        offline.value = true
        #expect(model.inlineSection(now: F.now) == nil)
    }
}

@MainActor final class OfflineBox { var value = false }

/// The estimate: said only when the rate has been steady, never jumpy.
@Suite("Index activity: estimate")
struct IndexActivityEstimatorTests {
    private let t0 = Date(timeIntervalSince1970: 1_000_000)

    private func record(_ estimator: inout IndexActivityEstimator, _ points: [(TimeInterval, Int64)]) {
        for (dt, done) in points { estimator.record(key: "k", done: done, at: t0.addingTimeInterval(dt)) }
    }

    @Test("a steady rate gives a remaining time")
    func steady() {
        var e = IndexActivityEstimator()
        record(&e, [(0, 0), (2, 200), (4, 400), (6, 600), (8, 800), (10, 1000)])
        let left = e.remaining(key: "k", done: 1000, total: 3000, now: t0.addingTimeInterval(10.5))
        #expect(left != nil && abs((left ?? 0) - 20) < 1)
    }

    @Test("too few samples, too short a span, or nothing left says nothing")
    func notYet() {
        var e = IndexActivityEstimator()
        record(&e, [(0, 0), (1, 100), (2, 200)])
        #expect(e.remaining(key: "k", done: 200, total: 3000, now: t0.addingTimeInterval(2)) == nil)
        record(&e, [(3, 300), (4, 400)])
        #expect(e.remaining(key: "k", done: 400, total: 3000, now: t0.addingTimeInterval(4)) == nil, "under 6 s")
        record(&e, [(8, 800)])
        #expect(e.remaining(key: "k", done: 800, total: 800, now: t0.addingTimeInterval(8)) == nil, "done")
    }

    @Test("a jumpy rate says nothing; a count that stands still says nothing; a new tier starts over")
    func unsteady() {
        var e = IndexActivityEstimator()
        record(&e, [(0, 0), (1, 10), (2, 20), (3, 30), (4, 40), (5, 1000), (7, 2000), (8, 3000)])
        #expect(e.remaining(key: "k", done: 3000, total: 9000, now: t0.addingTimeInterval(8)) == nil)
        var s = IndexActivityEstimator()
        record(&s, [(0, 0), (2, 200), (4, 400), (6, 600), (8, 800)])
        #expect(s.remaining(key: "k", done: 800, total: 3000, now: t0.addingTimeInterval(8)) != nil)
        #expect(s.remaining(key: "k", done: 800, total: 3000, now: t0.addingTimeInterval(30)) == nil, "no movement for 10 s")
        s.record(key: "k", done: 5, at: t0.addingTimeInterval(31))
        #expect(s.remaining(key: "k", done: 5, total: 3000, now: t0.addingTimeInterval(31)) == nil, "a count that went back starts the window again")
    }
}

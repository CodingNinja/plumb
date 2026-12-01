import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import Synchronization
import Testing

private typealias F = MenuBarFixtures

@MainActor
private func eventually(_ condition: @MainActor () -> Bool) async -> Bool {
    let deadline = ContinuousClock.now + .seconds(30)
    while ContinuousClock.now < deadline {
        if condition() { return true }
        try? await Task.sleep(for: .milliseconds(10))
    }
    return condition()
}

@MainActor
private func make(
    _ repos: [RepoRow], summaries: [ReposSummary] = [], focus: String? = nil
) async -> (MenuBarModel, MenuBarTestBackend) {
    let backend = MenuBarTestBackend(repos: repos, today: F.today(), summaries: summaries)
    let model = MenuBarModel(
        backend: backend, clock: FixedClock(F.now), writeMeta: WriteMetaFactory(makeID: { "id" }),
        focusedRepoID: focus, locale: Locale(identifier: "en_US")
    )
    model.start()
    _ = await eventually { model.reposLoaded && model.today != nil }
    return (model, backend)
}

private func text(_ resource: LocalizedStringResource?) -> String? {
    resource.map { var r = $0; r.locale = Locale(identifier: "en_US"); return String(localized: r) }
}

@MainActor
@Suite("MenuBarModel")
struct MenuBarModelTests {
    @Test("glyph aggregation truth table", arguments: [
        ([RepoRow](), MenuBarGlyphState.calm),
        ([F.repo("a")], .calm),
        ([F.repo("a", health: .needsYou, needs: 2)], .needsYou),
        ([F.repo("a", health: .needsYou, needs: 2), F.repo("b")], .needsYou),
        ([F.repo("a", health: .drifting), F.repo("b", health: .needsYou, needs: 1)], .drifting),
        ([F.repo("a", health: .drifting), F.repo("b", health: .paused, state: .paused)], .drifting),
        ([F.repo("a", health: .paused, state: .paused)], .paused),
        ([F.repo("a", health: .paused, state: .paused), F.repo("b", health: .paused, state: .paused)], .paused),
        ([F.repo("a", health: .paused, state: .paused), F.repo("b")], .calm),
        ([F.repo("a", health: .paused, state: .paused), F.repo("b", health: .needsYou, needs: 1)], .needsYou),
        ([F.repo("a", health: .lostAccess, state: .missing)], .calm),
    ])
    func glyph(repos: [RepoRow], expected: MenuBarGlyphState) {
        #expect(MenuBarModel.glyph(for: repos) == expected)
    }

    @Test("every state has its own template symbol")
    func symbols() {
        #expect(MenuBarGlyphState.allCases.map(\.symbolName)
            == ["plumb.bob", "plumb.bob.tilted", "plumb.bob.tilted.dot", "plumb.bob.paused"])
    }

    @Test("rows, headline and stats from fixtures with a fixed clock")
    func rowsAndStats() async throws {
        let top = TodayItemRef(itemID: "i1", kind: .finding, title: "ENGINE_ARCH refs deleted code")
        let repos = [
            F.repo("telltale", health: .needsYou, needs: 3, top: top, live: LiveSessionRef(sessionID: "s", agent: "Claude Code", docsTouched: 2)),
            F.repo("helm-ios", health: .drifting),
            F.repo("edge-proxy"),
            F.repo("old", health: .lostAccess, state: .missing),
        ]
        let (model, _) = await make(repos, summaries: [F.summary("telltale")], focus: "telltale")
        #expect(await eventually { model.stats != nil })
        #expect(model.glyph == .drifting)
        #expect(model.needsYouCount == 3)
        #expect(text(model.glyphLabel) == "Plumb, may be out of date, 3 items need a look")
        #expect(text(model.headline)?.hasPrefix("Today · 3 things need a look. · 9 things that needed a look fixed themselves overnight.") == true)

        let rows = model.rows
        #expect(rows.map(\.name) == ["telltale", "helm-ios", "edge-proxy", "old"])
        #expect(text(rows[0].stateWord) == "Needs a look")
        #expect(text(rows[0].liveLine) == "Claude Code live · 2 docs touched")
        #expect(rows[0].topItem == .init(itemID: "i1", title: "ENGINE_ARCH refs deleted code"))
        #expect(text(rows[1].stateWord) == "May be out of date")
        #expect(text(rows[2].stateWord) == "Up to date")
        #expect(rows[3].lostAccess)
        #expect(text(rows[3].accessibilityLabel) == "Lost access to old")

        #expect(text(model.stats?.counts) == "148 docs · 4 need a look · 0 broken links")
        #expect(text(model.stats?.status) == "Last indexed 2 minutes ago · iPad connected")
    }

    @Test("stats follow the focused repository and drop the companion when none is connected")
    func focusSwitch() async throws {
        let (model, backend) = await make(
            [F.repo("a"), F.repo("b")],
            summaries: [F.summary("a"), F.summary("b", docs: 1, review: 1, broken: 2, indexedAgo: 3600, companion: nil)],
            focus: "a"
        )
        #expect(await eventually { model.stats != nil })
        #expect(text(model.stats?.counts) == "148 docs · 4 need a look · 0 broken links")
        model.focusedRepoID = "b"
        #expect(await eventually { text(model.stats?.counts) == "1 doc · 1 needs a look · 2 broken links" })
        #expect(text(model.stats?.status) == "Last indexed 1 hour ago")
        #expect(backend.isSubscribed("summary.b"))
    }

    @Test("an unknown focus falls back to the first repository")
    func focusFallback() async {
        let (model, _) = await make([F.repo("a"), F.repo("b")], summaries: [F.summary("a")], focus: "gone")
        #expect(model.focusedRepo?.repoID == "a")
        #expect(await eventually { model.stats != nil })
    }

    @Test("topic events add, update and remove rows; a reset waits for the next snapshot")
    func events() async {
        let (model, backend) = await make([F.repo("a")])
        backend.push(.event(.repoAddedV1(F.repo("b", health: .needsYou, needs: 1))), to: "repos")
        #expect(await eventually { model.rows.count == 2 })
        #expect(model.glyph == .needsYou)
        backend.push(.event(.repoUpdatedV1(F.repo("b", health: .calm))), to: "repos")
        #expect(await eventually { model.glyph == .calm })
        backend.push(.reset(SubResetReason(rawValue: "gap")), to: "repos")
        backend.push(.event(.repoRemovedV1(RepoRemoved(repoID: "a"))), to: "repos")
        try? await Task.sleep(for: .milliseconds(50))
        #expect(model.rows.count == 2)
        backend.push(.snapshot(.repos(ReposListResult(repos: [F.repo("c")], meta: F.meta))), to: "repos")
        #expect(await eventually { model.rows.map(\.name) == ["c"] })
    }

    @Test("setWatching sends the repository and one new idempotency key per intent")
    func setWatching() async {
        let counter = Mutex(0)
        let backend = MenuBarTestBackend(repos: [F.repo("a"), F.repo("b")], today: F.today())
        let model = MenuBarModel(
            backend: backend, clock: FixedClock(F.now),
            writeMeta: WriteMetaFactory(makeID: { counter.withLock { $0 += 1; return "\($0)" } })
        )
        await model.setWatching(paused: true)
        await model.setWatching(paused: false, repoID: "b")
        let calls = backend.watching
        #expect(calls.map(\.paused) == [true, false])
        #expect(calls.map(\.repoID) == [nil, "b"])
        #expect(calls[0].meta.idempotencyKey == "ik-1")
        #expect(calls[1].meta.idempotencyKey == "ik-2")
        #expect(calls[1].meta.repoID == "b")
        #expect(model.watchingError == nil)
    }

    @Test("toggleWatching pauses all, then resumes all when everything is paused")
    func toggle() async {
        let (model, backend) = await make([F.repo("a")])
        await model.toggleWatching()
        #expect(backend.watching.last?.paused == true)
        backend.push(.event(.repoUpdatedV1(F.repo("a", health: .paused, state: .paused))), to: "repos")
        #expect(await eventually { model.isWatchingPaused })
        await model.toggleWatching()
        #expect(backend.watching.last?.paused == false)
        #expect(backend.watching.last?.repoID == nil)
    }

    @Test("a failed write is kept for the panel and cleared by the next success")
    func watchingFailure() async {
        let (model, backend) = await make([F.repo("a")])
        backend.failWatching(true)
        await model.setWatching(paused: true)
        #expect(model.watchingError != nil)
        backend.failWatching(false)
        await model.setWatching(paused: true)
        #expect(model.watchingError == nil)
    }

    @Test("empty and paused states")
    func emptyAndPaused() async {
        let (empty, _) = await make([])
        #expect(empty.isEmpty)
        #expect(empty.glyph == .calm)
        let (paused, _) = await make([F.repo("a", health: .paused, state: .paused), F.repo("b", health: .paused, state: .paused)])
        #expect(!paused.isEmpty)
        #expect(paused.isWatchingPaused)
        #expect(paused.glyph == .paused)
        #expect(text(paused.glyphLabel) == "Plumb, watching paused")
        #expect(paused.rows.map(\.isPaused) == [true, true])
    }

    @Test("calm label and a single item")
    func labels() async {
        let (calm, _) = await make([F.repo("a")])
        #expect(text(calm.glyphLabel) == "Plumb, up to date")
        let (one, _) = await make([F.repo("a", health: .needsYou, needs: 1)])
        #expect(text(one.glyphLabel) == "Plumb, 1 item needs a look")
    }

    @Test("keyboard: arrows move, return opens Today, right arrow opens the top item, lost access is skipped")
    func keyboard() async {
        let top = TodayItemRef(itemID: "i1", kind: .finding, title: "T")
        let (model, _) = await make([
            F.repo("a", health: .needsYou, needs: 1, top: top), F.repo("lost", health: .lostAccess), F.repo("b"),
        ])
        let opened = Mutex<[MenuBarRoute]>([])
        let opening = MenuBarOpening { route in opened.withLock { $0.append(route) } }
        #expect(!model.openSelected(using: opening))
        model.moveSelection(1)
        #expect(model.selectedRowID == "a")
        model.moveSelection(1)
        #expect(model.selectedRowID == "b")
        model.moveSelection(1)
        #expect(model.selectedRowID == "b")
        model.moveSelection(-5)
        #expect(model.selectedRowID == "a")
        #expect(model.openSelected(using: opening))
        #expect(model.openSelectedTopItem(using: opening))
        model.moveSelection(1)
        #expect(!model.openSelectedTopItem(using: opening))
        #expect(opened.withLock { $0 } == [.today(.repo(id: "a")), .item(repoID: "a", itemID: "i1")])
    }
}

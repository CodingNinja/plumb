import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private let repo = "r_9776797959db"

private func scope(_ kind: ScopeKind, _ name: String? = nil, commit: String? = nil) -> Scope {
    Scope(repoID: repo, kind: kind, name: name, commit: commit)
}

private func row(_ kind: ScopeKind, _ name: String, agent: String? = nil, docs: Int64? = nil, conflicts: Int64 = 0) -> ScopeRow {
    ScopeRow(
        scope: scope(kind, name),
        label: name,
        agent: agent,
        notInMain: docs.map { NotInMain(docs: $0, conflicts: conflicts, findings: 0) }
    )
}

private func result(_ rows: [ScopeRow], next: String? = nil, dirty: Int64 = 3) -> ScopesListResult {
    ScopesListResult(
        current: scope(.default, "main"), defaultBranch: "main", workingTreeDirty: dirty, scopes: rows, nextCursor: next,
        meta: ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
    )
}

/// Records every request and answers from `answer`.
private final class Requests: @unchecked Sendable {
    private let lock = NSLock()
    private var log: [ScopesListParams] = []
    let answer: @Sendable (ScopesListParams) -> ScopesListResult

    init(_ answer: @escaping @Sendable (ScopesListParams) -> ScopesListResult) { self.answer = answer }

    var params: [ScopesListParams] { lock.withLock { log } }

    var fetch: ScopeModel.Fetch {
        { [self] p in
            lock.withLock { log.append(p) }
            return answer(p)
        }
    }
}

@MainActor
private func makeWindow(_ route: WindowRoute = WindowRoute(repo: .repo(id: repo))) -> WindowModel {
    WindowModel(route: route, defaults: UserDefaults(suiteName: "plumb.scope.tests.\(UUID().uuidString)") ?? .standard)
}

private func mergedRow(_ name: String) -> ScopeRow {
    ScopeRow(scope: scope(.worktree, "/w/\(name)"), label: name, state: .merged)
}

@MainActor
@Suite("ScopeModel")
struct ScopeModelTests {
    @Test("merged worktrees are their own section, after the live ones, and cannot be chosen")
    func mergedRows() async {
        let requests = Requests { _ in
            result([row(.default, "main"), row(.worktree, "wt-live", docs: 1), mergedRow("wt-old-1"), mergedRow("wt-old-2")])
        }
        let window = makeWindow()
        let model = ScopeModel(window: window, fetch: requests.fetch)
        await model.reload()
        #expect(model.worktrees.map(\.label) == ["wt-live"])
        #expect(model.mergedWorktrees.map(\.label) == ["wt-old-1", "wt-old-2"])
        #expect(model.branches.map(\.label) == ["main"])
        #expect(ScopeModel.isMerged(mergedRow("x")))
        #expect(!ScopeModel.isMerged(row(.worktree, "wt-live")))

        model.select(mergedRow("wt-old-1"))
        #expect(window.scope == .defaultBranch)
        model.select(row(.worktree, "wt-live"))
        #expect(window.scope == .worktree(name: "wt-live"))
    }

    @Test("a merged row's title says there is nothing new in it")
    func mergedTitle() throws {
        try #require(ShellText.isCompiled(table: "Scope"), "run through make test-shell, which compiles the catalogs")
        #expect(ScopeModel.rowTitle(mergedRow("wt-old")) == "wt-old · merged, nothing new")
    }

    @Test("a row still indexing says so, after what differs, and can be chosen")
    func indexingTitle() async throws {
        let indexing = ScopeRow(scope: scope(.branch, "feature"), label: "feature", notInMain: NotInMain(docs: 2, conflicts: 0, findings: 0), state: .indexing)
        #expect(ScopeModel.isIndexing(indexing))
        #expect(!ScopeModel.isMerged(indexing))
        let window = makeWindow()
        let model = ScopeModel(window: window, fetch: Requests { _ in result([row(.default, "main"), indexing]) }.fetch)
        await model.reload()
        model.select(indexing)
        #expect(window.scope == ScopeSelection(indexing.scope))
        try #require(ShellText.isCompiled(table: "Scope"), "run through make test-shell, which compiles the catalogs")
        #expect(ScopeModel.rowTitle(indexing) == "feature · +2 docs · Reading…")
    }

    @Test("rows are ordered worktrees (agent first), branches (default first) and tags; empty sections stay empty")
    func ordering() async {
        let requests = Requests { _ in
            result([
                row(.branch, "feature/a", docs: 1),
                row(.worktree, "wt-human"),
                row(.default, "main"),
                row(.worktree, "wt-agent", agent: "Claude Code", docs: 3),
            ])
        }
        let model = ScopeModel(window: makeWindow(), fetch: requests.fetch)
        await model.reload()
        #expect(model.worktrees.map(\.label) == ["wt-agent", "wt-human"])
        #expect(model.branches.map(\.label) == ["main", "feature/a"])
        #expect(model.tags.isEmpty)
        #expect(model.defaultBranch == "main")
        #expect(model.workingTreeDirty == 3)
        #expect(requests.params.first?.cursor == nil)
        #expect(requests.params.first?.query == nil)
    }

    @Test("pages follow the cursor, a query restarts from the first page, and a stale answer is dropped")
    func paging() async {
        let requests = Requests { p in
            switch (p.query, p.cursor) {
            case (nil, nil): result([row(.default, "main"), row(.branch, "b1")], next: "c1")
            case (nil, "c1"?): result([row(.branch, "b1"), row(.branch, "b2")])
            case ("v1"?, nil): result([scopeTag("v1.0")])
            default: result([])
            }
        }
        let model = ScopeModel(window: makeWindow(), fetch: requests.fetch)
        await model.reload()
        #expect(model.hasMore)
        await model.loadMore()
        #expect(model.rows.map(\.label) == ["main", "b1", "b2"])
        #expect(!model.hasMore)
        await model.loadMore()
        #expect(requests.params.count == 2)

        await model.search(" v1 ")
        #expect(requests.params.last?.query == "v1")
        #expect(requests.params.last?.cursor == nil)
        #expect(model.tags.map(\.label) == ["v1.0"])
        #expect(model.branches.isEmpty)
    }

    @Test("Not yet in main copy: typed plurals, parts omitted when zero")
    func notInMain() throws {
        try #require(ShellText.isCompiled(table: "Scope"), "run through make test-shell, which compiles the catalogs")
        func text(_ docs: Int64, _ conflicts: Int64) -> String? {
            ScopeModel.notInMainText(NotInMain(docs: docs, conflicts: conflicts, findings: 9))
        }
        #expect(text(2, 1) == "+2 docs · 1 conflict")
        #expect(text(1, 2) == "+1 doc · 2 conflicts")
        #expect(text(3, 0) == "+3 docs")
        #expect(text(0, 1) == "1 conflict")
        #expect(text(0, 0) == nil)
        #expect(ScopeModel.notInMainText(nil) == nil)
        #expect(ScopeModel.rowTitle(row(.worktree, "wt", agent: "Claude Code", docs: 2, conflicts: 1)) == "wt · Claude Code · +2 docs · 1 conflict")
        #expect(ScopeModel.rowTitle(row(.default, "main")) == "main")
    }

    @Test("selecting a row sets the window's scope; a commit or tag is a past snapshot; a non-default scope tints")
    func switching() async {
        let window = makeWindow()
        let model = ScopeModel(window: window, fetch: Requests { _ in result([]) }.fetch)
        #expect(!model.isNonDefault)
        #expect(!model.isPast)

        model.select(row(.branch, "feature/a"))
        #expect(window.scope == .branch(name: "feature/a"))
        #expect(model.isNonDefault)
        #expect(!model.isPast)
        #expect(model.isCurrent(row(.branch, "feature/a")))

        model.select(scopeTag("v1.0"))
        #expect(window.scope == .commit(id: "abc1234def", tag: "v1.0"))
        #expect(model.isPast)
        #expect(model.isNonDefault)

        model.selectDefault()
        #expect(window.scope == .defaultBranch)
        #expect(!model.isNonDefault)
        #expect(!model.isPast)
    }

    @Test("the pill title and the open hook")
    func pill() async throws {
        try #require(ShellText.isCompiled(table: "Scope"), "run through make test-shell, which compiles the catalogs")
        let window = makeWindow()
        let model = ScopeModel(window: window, fetch: Requests { _ in result([row(.default, "main")]) }.fetch)
        model.repoName = "Telltale"
        await model.reload()
        // qa-08 (SCP-01, SCP-06): the pill is a short title, the scope and its uncommitted count, without the repository
        // name (the sidebar header already shows it) and without glyphs; VoiceOver hears "Scope" with the scope as value.
        #expect(model.pillTitle == "main · 3 uncommitted")
        #expect(model.pillAccessibilityLabel == "Scope")
        #expect(model.pillAccessibilityValue == "main, 3 uncommitted changes")
        window.setScope(.branch(name: "feature/a"))
        #expect(model.pillTitle == "feature/a")
        #expect(model.pillAccessibilityValue == "feature/a")

        #expect(!model.isPickerPresented)
        model.open()
        #expect(model.isPickerPresented)
        model.closePicker()
        #expect(!model.isPickerPresented)
    }

    @Test("All repositories has no scope: nothing loads and open does nothing")
    func allRepositories() async {
        let requests = Requests { _ in result([row(.default, "main")]) }
        let model = ScopeModel(window: makeWindow(WindowRoute(repo: .all)), fetch: requests.fetch)
        await model.reload()
        #expect(requests.params.isEmpty)
        #expect(model.rows.isEmpty)
        model.open()
        #expect(!model.isPickerPresented)
        #expect(!model.isNonDefault)
    }

    @Test("a failed load keeps the rows and reports the error")
    func failure() async {
        let box = Requests { _ in result([row(.default, "main")]) }
        let flag = Flag()
        let model = ScopeModel(window: makeWindow()) { p in
            if flag.value { throw ShellError(client: CancellationError()) }
            return try await box.fetch(p)
        }
        await model.reload()
        flag.value = true
        await model.reload()
        #expect(model.error != nil)
        #expect(model.rows.count == 1)
    }

    @Test("the demo fixtures load through the backend initializer")
    func fixtures() async throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2))
        let model = ScopeModel(window: makeWindow(), backend: backend)
        await model.reload()
        #expect(model.error == nil)
        #expect(model.worktrees.map(\.label) == ["telltale-wt-can"])
        #expect(model.branches.first?.label == "main")
        #expect(model.tags.isEmpty)
        #expect(model.workingTreeDirty == 3)
    }
}

private final class Flag: @unchecked Sendable {
    private let lock = NSLock()
    private var stored = false
    var value: Bool {
        get { lock.withLock { stored } }
        set { lock.withLock { stored = newValue } }
    }
}

private func scopeTag(_ name: String) -> ScopeRow {
    ScopeRow(scope: scope(.commit, name, commit: "abc1234def"), label: name)
}

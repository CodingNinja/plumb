import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private let repo = "r_9776797959db"

private func scope(_ kind: ScopeKind, _ name: String) -> Scope {
    Scope(repoID: repo, kind: kind, name: name, commit: nil)
}

private func row(_ kind: ScopeKind, _ name: String) -> ScopeRow {
    ScopeRow(scope: scope(kind, name), label: name)
}

private func page(_ rows: [ScopeRow], next: String?, dirty: Int64 = 3) -> ScopesListResult {
    ScopesListResult(
        current: scope(.default, "main"), defaultBranch: "main", workingTreeDirty: dirty, scopes: rows, nextCursor: next,
        meta: ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
    )
}

/// A daemon with `pages` pages of two branches each; records every request.
private final class Pages: @unchecked Sendable {
    private let lock = NSLock()
    private var log: [ScopesListParams] = []
    let pages: Int

    init(pages: Int) { self.pages = pages }

    var params: [ScopesListParams] { lock.withLock { log } }

    var fetch: ScopeModel.Fetch {
        { [self] p in
            lock.withLock { log.append(p) }
            let index = p.cursor.flatMap { Int($0) } ?? 0
            let rows = (0 ..< 2).map { row(index == 0 && $0 == 0 ? .default : .branch, "b\(index)-\($0)") }
            return page(rows, next: index + 1 < pages ? "\(index + 1)" : nil)
        }
    }
}

@MainActor
private func makeWindow() -> WindowModel {
    WindowModel(route: WindowRoute(repo: .repo(id: repo)), defaults: UserDefaults(suiteName: "plumb.qa08.\(UUID().uuidString)") ?? .standard)
}

@MainActor
@Suite("qa-08: scope menu and picker")
struct Qa08ScopeTests {
    @Test("SCP-03: the menu loads every page up to its cap, and says so when it stops short")
    func menuLoadsAllPages() async {
        let all = Pages(pages: 3)
        let menu = ScopeModel(window: makeWindow(), pageCap: 8, fetch: all.fetch)
        await menu.reload()
        #expect(menu.rows.count == 6)
        #expect(!menu.isTruncated)
        #expect(all.params.count == 3)

        let long = Pages(pages: 20)
        let capped = ScopeModel(window: makeWindow(), pageCap: 8, fetch: long.fetch)
        await capped.reload()
        #expect(long.params.count == 8)
        #expect(capped.rows.count == 16)
        #expect(capped.isTruncated)
    }

    @Test("SCP-03: a failed load leaves the error for the menu to show, and Try Again reloads")
    func menuError() async {
        let fail = FailFlag()
        let model = ScopeModel(window: makeWindow(), pageCap: 8) { _ in
            if fail.on { throw ShellError(client: URLError(.notConnectedToInternet)) }
            return page([row(.default, "main")], next: nil)
        }
        await model.reload()
        #expect(model.error != nil)
        #expect(model.rows.isEmpty)
        fail.on = false
        await model.reload()
        #expect(model.error == nil)
        #expect(model.rows.count == 1)
    }

    @Test("SCP-04: the picker has its own rows and filter; typing in it never touches the menu")
    func pickerIsSeparate() async {
        let daemon = Pages(pages: 3)
        let menu = ScopeModel(window: makeWindow(), pageCap: 8, fetch: daemon.fetch)
        await menu.reload()
        let before = menu.rows.map(\.scope)

        let picker = menu.makePickerModel()
        await picker.search("b1")
        #expect(picker.query == "b1")
        #expect(picker.rows.count == 2)
        #expect(menu.query.isEmpty)
        #expect(menu.rows.map(\.scope) == before)

        // Closing the picker (the menu's flag) does not reload the menu: no flicker.
        let requests = daemon.params.count
        menu.open()
        menu.closePicker()
        try? await Task.sleep(for: .milliseconds(50))
        #expect(daemon.params.count == requests)
    }

    @Test("SCP-05: the picker follows one page and pages on scroll")
    func pickerPages() async {
        let daemon = Pages(pages: 3)
        let picker = ScopeModel(window: makeWindow(), pageCap: 8, fetch: daemon.fetch).makePickerModel()
        await picker.reload()
        #expect(picker.rows.count == 2)
        #expect(picker.hasMore)
        await picker.loadMore()
        #expect(picker.rows.count == 4)
    }

    @Test("SCP-06: the pill reads like a short title, with no glyphs in the text")
    func pillTitle() async throws {
        try #require(ShellText.isCompiled(table: "Scope"), "run through make test-shell, which compiles the catalogs")
        let window = makeWindow()
        let model = ScopeModel(window: window, pageCap: 1) { _ in page([row(.default, "main")], next: nil) }
        await model.reload()
        #expect(model.pillTitle == "main · 3 uncommitted")
        #expect(!model.pillTitle.contains("▸") && !model.pillTitle.contains("●"))
        window.setScope(.branch(name: "feature/a"))
        #expect(model.pillTitle == "feature/a")
    }

    @Test("SCP-01: VoiceOver gets a name, a value and a hint for the pill")
    func pillAccessibility() async throws {
        try #require(ShellText.isCompiled(table: "Scope"), "run through make test-shell, which compiles the catalogs")
        let model = ScopeModel(window: makeWindow(), pageCap: 1) { _ in page([row(.default, "main")], next: nil) }
        await model.reload()
        #expect(model.pillAccessibilityLabel == "Scope")
        #expect(model.pillAccessibilityValue == "main, 3 uncommitted changes")
        #expect(model.pillHelp.contains("main"))
        #expect(String(localized: ShellText.scope("scope.pill.hint")) == "Choose a branch, copy or tag to look at")
    }
}

private final class FailFlag: @unchecked Sendable {
    var on = true
}

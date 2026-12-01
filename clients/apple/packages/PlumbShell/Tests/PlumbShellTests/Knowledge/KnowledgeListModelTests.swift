import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization
import Testing

private typealias F = LibraryFixtures

/// A scripted fetch: pages by cursor, with a count of calls and an optional failure.
private final class Script: Sendable {
    private struct State {
        var pages: [String?: ListPage<DecisionRow>]
        var failure: ShellError?
        var cursors: [String?] = []
    }

    private let state: Mutex<State>

    init(_ pages: [String?: ListPage<DecisionRow>]) {
        state = Mutex(State(pages: pages))
    }

    var cursors: [String?] { state.withLock { $0.cursors } }

    func fail(_ error: ShellError?) {
        state.withLock { $0.failure = error }
    }

    var fetch: KnowledgeListModel<DecisionRow>.Fetch {
        { [self] cursor in
            try state.withLock { state in
                state.cursors.append(cursor)
                if let failure = state.failure { throw failure }
                guard let page = state.pages[cursor] else {
                    throw ShellError(plumbCode: .notFound, messageKey: "error.not_found.cursor", retryable: false)
                }
                return page
            }
        }
    }
}

private func decision(_ key: String, title: String = "T") -> DecisionRow {
    DecisionRow(key: key, title: title, status: "accepted", sourceKind: "adr", basis: .observed)
}

@MainActor
private func started(_ script: Script, backend: LibraryTestBackend = LibraryTestBackend()) async -> KnowledgeListModel<DecisionRow> {
    let model = KnowledgeListModel(repoID: F.scope.repoID, backend: backend, retryClock: ImmediateClock(), fetch: script.fetch)
    model.start()
    _ = await eventually { model.phase != .loading }
    return model
}

@MainActor
@Suite("Knowledge list model")
struct KnowledgeListModelTests {
    @Test("the first page loads without a cursor and keeps the next one")
    func firstPage() async {
        let script = Script([nil: ListPage(rows: [decision("adr:1"), decision("adr:2")], next: "p2")])
        let model = await started(script)
        #expect(model.phase == .ready)
        #expect(model.entries.map(\.row.key) == ["adr:1", "adr:2"])
        #expect(model.hasMore)
        #expect(script.cursors == [nil])
        model.stop()
    }

    @Test("an empty first page that says the index is still reading shows progress, and a filled one clears it")
    func indexing() async {
        let script = Script([nil: ListPage(rows: [], next: nil, indexing: KnowledgeIndexing(done: 3, total: 10))])
        let model = await started(script)
        #expect(model.phase == .ready)
        #expect(model.indexing == KnowledgeIndexing(done: 3, total: 10))
        try? await model.loadFirstPage()
        #expect(model.indexing != nil)
        model.stop()
        let filled = await started(Script([nil: ListPage(rows: [decision("adr:1")], next: nil, indexing: KnowledgeIndexing(done: 3, total: 10))]))
        #expect(filled.indexing == nil, "rows on screen are never replaced by the indexing note")
        filled.stop()
    }

    @Test("loadMore appends the next page once; rows with the same key keep distinct ids")
    func loadMore() async {
        let script = Script([
            nil: ListPage(rows: [decision("adr:1", title: "A")], next: "p2"),
            "p2": ListPage(rows: [decision("adr:1", title: "B")], next: nil),
        ])
        let model = await started(script)
        await model.loadMore()
        #expect(model.entries.map(\.row.title) == ["A", "B"])
        #expect(Set(model.entries.map(\.id)).count == 2)
        #expect(!model.hasMore)
        await model.loadMore()
        #expect(script.cursors == [nil, "p2"], "no request once there is no cursor")
        model.stop()
    }

    @Test("a failed later page keeps the list and reports the failure")
    func moreFails() async {
        let script = Script([nil: ListPage(rows: [decision("adr:1")], next: "p2")])
        let model = await started(script)
        let failure = ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.connectionLost, retryable: true)
        script.fail(failure)
        await model.loadMore()
        #expect(model.moreFailure == failure)
        #expect(model.entries.count == 1)
        #expect(model.hasMore)
        model.stop()
    }

    @Test("a first load that keeps failing shows the error, and Retry loads again")
    func firstLoadFails() async {
        let script = Script([nil: ListPage(rows: [decision("adr:1")], next: nil)])
        let failure = ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.connectionLost, retryable: true)
        script.fail(failure)
        let model = await started(script)
        #expect(await eventually(120) { model.phase == .failed(failure) })
        script.fail(nil)
        model.retry()
        #expect(await eventually { model.phase == .ready && model.entries.count == 1 })
        model.stop()
    }

    @Test("an empty list is ready with no entries")
    func empty() async {
        let model = await started(Script([nil: ListPage(rows: [], next: nil)]))
        #expect(model.phase == .ready)
        #expect(model.entries.isEmpty)
        model.stop()
    }

    @Test("the Agent Context lists page like the others, and a backend without them shows a failure")
    func agentContextLists() async {
        let rule = DirectiveRow(key: "k", docUID: "d", line: 3, text: "Never use npm.", modality: "must_not", agents: ["*"], isAbsolute: true)
        let pages: [String?: ListPage<DirectiveRow>] = [nil: ListPage(rows: [rule], next: "p2"), "p2": ListPage(rows: [rule], next: nil)]
        let backend = LibraryTestBackend()
        let model = KnowledgeListModel<DirectiveRow>(repoID: F.scope.repoID, backend: backend, retryClock: ImmediateClock()) { pages[$0]! }
        model.start()
        _ = await eventually { model.phase == .ready }
        await model.loadMore()
        #expect(model.entries.count == 2)
        #expect(Set(model.entries.map(\.id)).count == 2)
        model.stop()
        for fetch in [KnowledgeFetch.directives(scope: F.scope, backend: backend)] {
            let unavailable = KnowledgeListModel(repoID: F.scope.repoID, backend: backend, retryClock: ImmediateClock(), fetch: fetch)
            unavailable.start()
            #expect(await eventually(120) { if case .failed = unavailable.phase { true } else { false } })
            unavailable.stop()
        }
        await #expect(throws: ShellError.self) { _ = try await KnowledgeFetch.stacks(scope: F.scope, backend: backend)(nil) }
    }

    @Test("a backend that predates the list ops answers unavailable, which the screen shows as a failure")
    func unavailableBackend() async {
        let backend = LibraryTestBackend()
        let fetch = KnowledgeFetch.systems(scope: F.scope, backend: backend)
        let model = KnowledgeListModel(repoID: F.scope.repoID, backend: backend, retryClock: ImmediateClock(), fetch: fetch)
        model.start()
        #expect(await eventually(120) { if case .failed = model.phase { true } else { false } })
        model.stop()
    }
}

@Suite("Knowledge text")
struct KnowledgeTextTests {
    @Test("open strings read as words, unknown ones are kept")
    func words() {
        #expect(KnowledgeText.words("open_question") == "Open question")
        #expect(KnowledgeText.words("accepted") == "Accepted")
        #expect(KnowledgeText.words("brand_new_kind") == "Brand new kind")
        #expect(KnowledgeText.words("") == "")
    }

    @Test("place joins the path and the line, and is empty without a path")
    func place() {
        #expect(KnowledgeText.place(path: "docs/a.md", line: 12) == "docs/a.md:12")
        #expect(KnowledgeText.place(path: "docs/a.md", line: nil) == "docs/a.md")
        #expect(KnowledgeText.place(path: nil, line: 3) == "")
        #expect(KnowledgeText.place(path: "", line: 3) == "")
    }

    @Test("the extractor reads as who found it, never as an engine id, and AI only for AI (KNW-03)")
    func extractor() {
        #expect(KnowledgeText.extractor("rule:madr-options@1") == "Found automatically")
        #expect(KnowledgeText.extractor("agent") == "Registered by an AI assistant")
        #expect(KnowledgeText.extractor("ai:ideas.extract@3") == "Suggested by on-device AI")
    }

    @Test("the agents and folders of Agent Context read as plain words")
    func agentContextText() {
        #expect(KnowledgeText.agents(["*"]) == "All AI assistants")
        #expect(KnowledgeText.agents(["claude", "cursor_rules"]) == "Claude, Cursor rules")
        #expect(KnowledgeText.folder("") == "Repository root")
        #expect(KnowledgeText.folder("backend/api") == "backend/api")
    }

    @Test("only the five listed rows have a basic list screen")
    func rows() {
        #expect(SidebarDestination.systems.hasBasicListScreen)
        #expect(SidebarDestination.decisions.hasBasicListScreen)
        #expect(SidebarDestination.ideas.hasBasicListScreen)
        #expect(SidebarDestination.findings(nil).hasBasicListScreen)
        #expect(!SidebarDestination.findings(.conflicts).hasBasicListScreen)
        #expect(SidebarDestination.agentContext.hasBasicListScreen)
        #expect(!SidebarDestination.agents.hasBasicListScreen)
    }
}

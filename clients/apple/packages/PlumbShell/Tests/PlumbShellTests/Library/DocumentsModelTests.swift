import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = LibraryFixtures

@MainActor
private func started(_ backend: LibraryTestBackend) async -> DocumentsModel {
    let model = DocumentsModel(scope: F.scope, backend: backend)
    model.start()
    _ = await eventually { model.phase != .loading && backend.isSubscribed(.documentsList) }
    return model
}

@MainActor
@Suite("Documents model")
struct DocumentsModelTests {
    @Test("loads every row in path order and follows the topic")
    func loads() async {
        let backend = LibraryTestBackend(documents: F.documents([F.row("b.md"), F.row("a.md"), F.row("docs/10.md"), F.row("docs/9.md")]))
        let model = await started(backend)
        #expect(model.phase == .ready)
        #expect(model.rows.map(\.path) == ["a.md", "b.md", "docs/9.md", "docs/10.md"], "numeric-aware path order")
        #expect(backend.isSubscribed(.documentsList))
        model.stop()
    }

    @Test("an empty repository is ready with no rows")
    func empty() async {
        let model = await started(LibraryTestBackend())
        #expect(model.phase == .ready)
        #expect(model.rows.isEmpty)
        #expect(!model.hasEngineColumns)
        model.stop()
    }

    @Test("a failed load shows the error and Retry loads again")
    func failureAndRetry() async {
        let backend = LibraryTestBackend()
        let failure = ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.connectionLost, retryable: true)
        backend.setDocuments(.failure(failure))
        let model = DocumentsModel(scope: F.scope, backend: backend, retryClock: ImmediateClock())
        model.start()
        #expect(await eventually(120) { model.phase == .failed(failure) })
        #expect(backend.documentsCalls == DocumentsModel.automaticRetries + 1)
        backend.setDocuments(.success(F.documents([F.row("a.md")])))
        model.retry()
        #expect(await eventually { model.phase == .ready && model.rows.count == 1 })
        model.stop()
    }

    @Test("a first load that fails while the daemon is still indexing is retried quietly, not shown as an error")
    func retriesQuietly() async {
        let backend = LibraryTestBackend()
        backend.setDocuments(.failure(ShellError(plumbCode: .notFound, messageKey: "error.not_found", retryable: false)))
        let clock = ManualClock()
        let model = DocumentsModel(scope: F.scope, backend: backend, retryClock: clock)
        model.start()
        #expect(await settle(clock) { backend.documentsCalls >= 2 })
        #expect(model.phase == .loading)
        backend.setDocuments(.success(F.documents([F.row("a.md")])))
        #expect(await settle(clock, 120) { model.phase == .ready && model.rows.count == 1 })
        model.stop()
    }

    @Test("document.listed adds and replaces a row, document.removed drops it")
    func events() async {
        let backend = LibraryTestBackend(documents: F.documents([F.row("a.md"), F.row("c.md")]))
        let model = await started(backend)
        backend.push(.event(.documentListedV1(F.row("b.md"))), to: .documentsList)
        #expect(await eventually { model.rows.map(\.path) == ["a.md", "b.md", "c.md"] })
        backend.push(.event(.documentListedV1(F.row("a.md", title: "Renamed title"))), to: .documentsList)
        #expect(await eventually { model.rows.first?.title == "Renamed title" })
        #expect(model.rows.count == 3)
        backend.push(.event(.documentRemovedV1(DocumentDeleted(docUID: "d_b.md", commit: "c1"))), to: .documentsList)
        #expect(await eventually { model.rows.map(\.path) == ["a.md", "c.md"] })
        model.stop()
    }

    @Test("a reset keeps the rows, marks them stale, ignores deltas, and the next snapshot replaces them")
    func reset() async {
        let backend = LibraryTestBackend(documents: F.documents([F.row("a.md")]))
        let model = await started(backend)
        backend.push(.reset(SubResetReason(rawValue: "gap")), to: .documentsList)
        #expect(await eventually { model.isStale })
        backend.push(.event(.documentListedV1(F.row("late.md"))), to: .documentsList)
        backend.push(.snapshot(.documentsList(F.documents([F.row("x.md"), F.row("y.md")], meta: F.meta(2)))), to: .documentsList)
        #expect(await eventually { !model.isStale && model.rows.map(\.path) == ["x.md", "y.md"] })
        model.stop()
    }

    @Test("a snapshot with the loaded meta changes nothing; a paged snapshot reloads the whole list")
    func snapshots() async {
        let backend = LibraryTestBackend(documents: F.documents([F.row("a.md")]))
        let model = await started(backend)
        let calls = backend.documentsCalls
        backend.push(.snapshot(.documentsList(F.documents([F.row("other.md")]))), to: .documentsList)
        try? await Task.sleep(for: .milliseconds(50))
        #expect(model.rows.map(\.path) == ["a.md"])
        backend.setDocuments(.success(F.documents([F.row("a.md"), F.row("b.md")], meta: F.meta(3))))
        backend.push(.snapshot(.documentsList(F.documents([F.row("a.md")], meta: F.meta(3), next: "more"))), to: .documentsList)
        #expect(await eventually { model.rows.count == 2 })
        #expect(backend.documentsCalls == calls + 1)
        model.stop()
    }

    @Test("when the daemon's index run for this repository ends, the list is read again; another repository's run changes nothing")
    func indexIdle() async {
        let backend = LibraryTestBackend(documents: F.documents([F.row("a.md")]))
        let model = await started(backend)
        _ = await eventually { backend.isSubscribed(.indexProgress) }
        backend.setDocuments(.success(F.documents([F.row("a.md"), F.row("b.md")], meta: F.meta(2))))
        backend.push(.event(.indexIdleV1(IndexIdle(repoID: "r_other"))), to: .indexProgress)
        try? await Task.sleep(for: .milliseconds(50))
        #expect(model.rows.count == 1)
        backend.push(.event(.indexIdleV1(IndexIdle(repoID: "r_1"))), to: .indexProgress)
        #expect(await eventually { model.rows.count == 2 })
        model.stop()
    }

    @Test("engine columns appear only when a row carries a computed value")
    func engineColumns() async {
        var plain = F.row("a.md")
        plain.intent = .unknown
        let model = await started(LibraryTestBackend(documents: F.documents([plain])))
        #expect(!model.hasEngineColumns)
        var computed = F.row("b.md")
        computed.freshness = FreshnessBand(rawValue: "fresh")
        model.apply(.documentListedV1(computed))
        #expect(model.hasEngineColumns)
        #expect(model.rows.last?.freshnessText == "fresh")
        #expect(model.rows.first?.intentText == "", "unknown shows nothing, never a made-up value")
        model.stop()
    }

    @Test("opening a row asks the reader for that document; an unknown id asks for nothing")
    func opening() async {
        let model = await started(LibraryTestBackend(documents: F.documents([F.row("README.md", uid: "d_readme")])))
        #expect(model.openRequest(for: "d_readme") == DocumentOpening.Request(repoID: "r_1", docUID: "d_readme", path: "README.md"))
        #expect(model.openRequest(for: "d_gone") == nil)
        model.stop()
    }

    @Test("a file kind this client does not know is just a row")
    func unknownKind() async {
        let model = await started(LibraryTestBackend(documents: F.documents([F.row("a.zzz", kind: "hologram")])))
        #expect(model.rows.first?.kind == "hologram")
        model.stop()
    }
}

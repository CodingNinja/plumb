import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private extension Trait where Self == ConditionTrait {
    static var realDaemon: Self {
        .enabled(if: ShellDemoDaemon.isRealAvailable, Comment(rawValue: ShellDemoDaemon.realUnavailableReason))
    }
}

/// The Documents and Timeline models against a real `plumbd -mode standalone` on a temporary copy of
/// fixtures/entropy-small/telltale (make test-shell-real). Deadlines are 30 s and return as soon as the condition
/// holds (lessons 9 and 10).
@MainActor
@Suite("Real: Documents and Timeline", .timeLimit(.minutes(5)), .realDaemon)
struct RealLibraryTests {
    private func start() async throws -> (ShellDemoDaemon, Scope) {
        let fixture = try #require(ShellDemoDaemon.realFixture)
        let daemon = try await ShellDemoDaemon.startStandalone(fixture: fixture)
        // The one repository registered at start; it may need a moment to appear.
        var repo: RepoRow?
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while repo == nil, clock.now < deadline {
            repo = try await daemon.backend.reposList(ReposListParams()).repos.first
            if repo == nil {
                try await Task.sleep(for: .milliseconds(50))
            }
        }
        let scope = try Scope(repoID: #require(repo).repoID, kind: .default)
        // The first index of the copy takes a few seconds; documents.list answers not_found until it is done.
        var indexed = false
        while !indexed, clock.now < deadline {
            do {
                _ = try await daemon.backend.documentsList(DocumentsListParams(scope: scope, limit: 1))
                indexed = true
            } catch {
                try await Task.sleep(for: .milliseconds(200))
            }
        }
        try #require(indexed, "the repository was not indexed within 30 s")
        return (daemon, scope)
    }

    @Test("the Documents model lists the repository's Markdown documents")
    func documents() async throws {
        let (daemon, scope) = try await start()
        defer { Task { await daemon.stop() } }
        let model = DocumentsModel(scope: scope, backend: daemon.backend)
        model.start()
        #expect(await eventually(30) { model.phase == .ready && model.rows.contains { $0.path == "README.md" } })
        #expect(model.rows.allSatisfy { !$0.docUID.isEmpty && !$0.path.isEmpty })
        #expect(model.rows.map(\.path) == DocumentsModel.ordered(model.rows).map(\.path))
        model.stop()
    }

    @Test("opening README.md fetches a render page with blocks")
    func opening() async throws {
        let (daemon, scope) = try await start()
        defer { Task { await daemon.stop() } }
        let model = DocumentsModel(scope: scope, backend: daemon.backend)
        model.start()
        #expect(await eventually(30) { model.openRequest(for: model.rows.first { $0.path == "README.md" }?.docUID ?? "") != nil })
        model.stop()
        let readme = try #require(model.rows.first { $0.path == "README.md" })
        let request = try #require(model.openRequest(for: readme.docUID))
        #expect(request.repoID == scope.repoID)
        #expect(request.path == "README.md")
        // What the reader does with that request: documents.render of the same document.
        let page = try await daemon.backend.client.api.documentsRender(DocumentsRenderParams(
            scope: scope, docUID: request.docUID, meta: RequestMeta(repoID: scope.repoID, traceID: "real-open")
        ))
        #expect(!page.blocks.isEmpty)
    }

    @Test("the Timeline model has at least one commit entry")
    func timeline() async throws {
        let (daemon, scope) = try await start()
        defer { Task { await daemon.stop() } }
        let model = TimelineModel(scope: scope, backend: daemon.backend)
        model.start()
        #expect(await eventually(30) { model.phase == .ready && model.entries.contains { $0.kind == "commit" } })
        let commit = model.entries.first { $0.kind == "commit" }
        #expect(commit?.commit?.oid.isEmpty == false)
        let sections = TimelineSections.build(model.entries, calendar: .current)
        #expect(!sections.isEmpty)
        model.stop()
    }
}

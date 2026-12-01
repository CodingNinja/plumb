import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = LibraryFixtures

private extension Trait where Self == ConditionTrait {
    static var demoDaemon: Self {
        .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason))
    }
}

@Suite("Library backend answers")
struct LibraryBackendTests {
    @Test("a backend that predates the screens answers the two reads with unavailable, never a crash")
    func defaults() async throws {
        struct Old: ShellBackend {
            func reposList(_: ReposListParams) async throws -> ReposListResult {
                throw ShellError.stopped
            }

            func reposSummary(_: ReposSummaryParams) async throws -> ReposSummary {
                throw ShellError.stopped
            }

            func reposReconcile(_: ReposReconcileParams) async throws -> ReconcileResult {
                throw ShellError.stopped
            }

            func reposSetWatching(_: ReposSetWatchingParams) async throws -> WatchingResult {
                throw ShellError.stopped
            }

            func scopesList(_: ScopesListParams) async throws -> ScopesListResult {
                throw ShellError.stopped
            }

            func todayGet(_: TodayGetParams) async throws -> TodaySummary {
                throw ShellError.stopped
            }

            func todayList(_: TodayListParams) async throws -> TodayListResult {
                throw ShellError.stopped
            }

            func todayAck(_: TodayAckParams) async throws -> JudgmentResult {
                throw ShellError.stopped
            }

            func findingsList(_: FindingsListParams) async throws -> FindingsListResult {
                throw ShellError.stopped
            }

            func findingsGet(_: FindingsGetParams) async throws -> FindingDetail {
                throw ShellError.stopped
            }

            func findingsSetState(_: FindingsSetStateParams) async throws -> JudgmentResult {
                throw ShellError.stopped
            }

            func judgmentsUndo(_: JudgmentsUndoParams) async throws -> JudgmentResult {
                throw ShellError.stopped
            }

            func documentsAnnotate(_: DocumentsAnnotateParams) async throws -> JudgmentResult {
                throw ShellError.stopped
            }

            func subscribe(_: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
                AsyncThrowingStream { $0.finish() }
            }
        }
        await #expect(throws: ShellError.self) { try await Old().documentsList(DocumentsListParams(scope: F.scope)) }
        await #expect(throws: ShellError.self) { try await Old().timelineList(TimelineListParams(scope: F.scope)) }
    }

    @Test("the topics name the generated params")
    func topics() {
        #expect(ShellTopic.documentsList(F.scope).topic == .documentsList)
        #expect(ShellTopic.repoChanges(F.scope).topic == .repoChanges)
        #expect(ShellTopic.documentsList(F.scope).params == .documentsList(DocumentsListTopicParams(scope: F.scope)))
        #expect(ShellTopic.repoChanges(F.scope).params == .repoChanges(TimelineTopicParams(scope: F.scope)))
    }

    @Test("the fixture backend serves stubbed lists and their topic snapshots")
    func fixtureBackend() async throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate())
        backend.stubDocuments(F.documents([F.row("a.md")]))
        backend.stubTimeline(F.timeline([F.entry("c1")]))
        #expect(try await backend.documentsList(DocumentsListParams(scope: F.scope)).items.count == 1)
        #expect(try await backend.timelineList(TimelineListParams(scope: F.scope)).entries.count == 1)
        for try await update in backend.subscribe(.documentsList(F.scope)) {
            guard case let .snapshot(.documentsList(result)) = update else { Issue.record("not a documents snapshot"); break }
            #expect(result.items.map(\.path) == ["a.md"])
            break
        }
        for try await update in backend.subscribe(.repoChanges(F.scope)) {
            guard case let .snapshot(.repoChanges(result)) = update else { Issue.record("not a timeline snapshot"); break }
            #expect(result.entries.map(\.entryID) == ["c1"])
            break
        }
    }

    @MainActor
    @Test("the Documents and Timeline models over plumbd -mode demo", .timeLimit(.minutes(5)), .demoDaemon)
    func demoDaemon() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend
        let telltale = try #require(await backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
        let scope = Scope(repoID: telltale.repoID, kind: .default)

        let documents = DocumentsModel(scope: scope, backend: backend)
        documents.start()
        #expect(await eventually { documents.phase == .ready && documents.rows.contains { $0.path == "README.md" } })
        documents.stop()

        let timeline = TimelineModel(scope: scope, backend: backend)
        timeline.start()
        #expect(await eventually { timeline.phase == .ready && timeline.entries.contains { $0.kind == "commit" } })
        timeline.stop()
    }
}

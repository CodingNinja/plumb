import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private actor Feed {
    private(set) var updates: [ShellTopicUpdate] = []
    func add(_ update: ShellTopicUpdate) {
        updates.append(update)
    }
}

private func eventually(_ condition: @Sendable () async -> Bool) async -> Bool {
    let deadline = ContinuousClock.now + .seconds(30)
    while ContinuousClock.now < deadline {
        if await condition() {
            return true
        }
        try? await Task.sleep(for: .milliseconds(10))
    }
    return await condition()
}

@Suite("FixtureShellBackend")
struct FixtureShellBackendTests {
    private func makeBackend(clock: any Clock<Duration> = ManualClock()) throws -> FixtureShellBackend {
        try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: clock, eventInterval: .seconds(2))
    }

    @Test("a read is answered by method and params, whatever the _meta says")
    func readsMatchByParams() async throws {
        let backend = try makeBackend()
        let meta = RequestMeta(traceID: "tr-1")
        let all = try await backend.reposList(ReposListParams(meta: meta))
        #expect(all.repos.map(\.name).contains("telltale"))
        let tell = try #require(all.repos.first { $0.name == "telltale" })
        let page = try await backend.todayList(TodayListParams(repoID: tell.repoID, section: .needsYou, limit: 50))
        #expect(!page.items.isEmpty)
    }

    @Test("a read without a fixture fails and is remembered")
    func missingFixtureFails() async throws {
        let backend = try makeBackend()
        await #expect(throws: FixtureError.self) {
            _ = try await backend.todayList(TodayListParams(repoID: "r_nobody", section: .needsYou, limit: 7))
        }
        #expect(backend.missingFixtures.count == 1)
    }

    @Test("an exported error answer throws the ShellError of its plumb_code")
    func errorAnswers() async throws {
        let backend = try makeBackend()
        do {
            _ = try await backend.scopesList(ScopesListParams(repoID: "r_missing"))
            Issue.record("scopes.list for an unknown repository must throw")
        } catch let error as ShellError {
            #expect(error.plumbCode == .notFound)
            #expect(error.messageKey == "error.not_found.repo")
        }
    }

    @Test("writes are recorded with their params, and fail without a stubbed answer")
    func writesAreRecorded() async throws {
        let backend = try makeBackend()
        let factory = WriteMetaFactory()
        let params = FindingsSetStateParams(findingIds: ["f_1"], state: .dismissed, extent: .item, meta: factory.newWrite(repoID: "r_1"))
        await #expect(throws: FixtureError.noWriteAnswer(method: PlumbMethod.findingsSetState)) {
            _ = try await backend.findingsSetState(params)
        }
        backend.stubJudgment(JudgmentResult(judgmentID: "j_1", applied: []))
        let result = try await backend.findingsSetState(params)
        #expect(result.judgmentID == "j_1")
        #expect(backend.writes == [.findingsSetState(params), .findingsSetState(params)])
    }

    @Test("a topic yields its snapshot at once and one event per interval of the injected clock")
    func replayFollowsTheClock() async throws {
        let clock = ManualClock()
        let backend = try makeBackend(clock: clock)
        let feed = Feed()
        let reader = Task {
            for try await update in backend.subscribe(.indexProgress(repoID: nil)) {
                await feed.add(update)
            }
        }
        defer { reader.cancel() }
        #expect(await eventually { await feed.updates.count == 1 })
        guard case .snapshot(.indexProgress) = try #require(await feed.updates.first) else {
            Issue.record("the first update is not an index.progress snapshot")
            return
        }
        #expect(await eventually { clock.sleepers == 1 })
        clock.advance(by: .seconds(2))
        #expect(await eventually { await feed.updates.count == 2 })
        guard case .event(.indexProgressV1) = await feed.updates[1] else {
            Issue.record("the second update is not index.progress.v1")
            return
        }
        clock.advance(by: .seconds(1))
        try await Task.sleep(for: .milliseconds(50))
        #expect(await feed.updates.count == 2)
    }

    @Test("today for a repository without a script is its today.get snapshot and no events")
    func todayWithoutScript() async throws {
        let backend = try makeBackend()
        let repos = try await backend.reposList(ReposListParams())
        let other = try #require(repos.repos.first { $0.name == "helm-ios" })
        var iterator = backend.subscribe(.today(repoID: other.repoID)).makeAsyncIterator()
        guard case let .snapshot(.today(summary)) = try await iterator.next() else {
            Issue.record("expected a today snapshot")
            return
        }
        #expect(summary.repoID == other.repoID)
    }

    @Test("a topic with no script and no read answer fails")
    func noScriptFails() async throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), scripts: [:])
        var iterator = backend.subscribe(.notifications).makeAsyncIterator()
        await #expect(throws: FixtureError.self) { _ = try await iterator.next() }
    }
}

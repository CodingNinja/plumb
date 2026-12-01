import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = LibraryFixtures

@MainActor
private func started(_ backend: LibraryTestBackend) async -> TimelineModel {
    let model = TimelineModel(scope: F.scope, backend: backend)
    model.start()
    _ = await eventually { model.phase != .loading && backend.isSubscribed(.repoChanges) }
    return model
}

@MainActor
@Suite("Timeline model")
struct TimelineModelTests {
    private func at(_ seconds: TimeInterval) -> Date {
        F.day.addingTimeInterval(seconds)
    }

    @Test("loads the first page with an explicit limit and keeps its cursor")
    func firstPage() async {
        let backend = LibraryTestBackend(timeline: F.timeline([F.entry("c2"), F.entry("c1")], next: "p2"))
        let model = await started(backend)
        #expect(model.phase == .ready)
        #expect(model.entries.map(\.entryID) == ["c2", "c1"])
        #expect(model.hasMore)
        #expect(backend.timelineCalls.first?.limit == TimelineModel.pageLimit)
        #expect(backend.timelineCalls.first?.cursor == nil)
        model.stop()
    }

    @Test("loadMore appends the next page once, without repeating entries")
    func loadMore() async {
        let backend = LibraryTestBackend(timeline: F.timeline([F.entry("c2"), F.entry("c1")], next: "p2"))
        backend.setTimeline(F.timeline([F.entry("c1"), F.entry("c0")]), cursor: "p2")
        let model = await started(backend)
        await model.loadMore()
        #expect(model.entries.map(\.entryID) == ["c2", "c1", "c0"])
        #expect(!model.hasMore)
        await model.loadMore()
        #expect(backend.timelineCalls.count == 2, "no request once there is no cursor")
        model.stop()
    }

    @Test("a failed page keeps the list and reports the failure")
    func moreFails() async {
        let backend = LibraryTestBackend(timeline: F.timeline([F.entry("c1")], next: "p2"))
        let model = await started(backend)
        let failure = ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.connectionLost, retryable: true)
        backend.failTimeline(failure)
        await model.loadMore()
        #expect(model.moreFailure == failure)
        #expect(model.entries.count == 1)
        #expect(model.hasMore)
        model.stop()
    }

    @Test("a failed first load shows the error and Retry loads again")
    func failureAndRetry() async {
        let backend = LibraryTestBackend(timeline: F.timeline([F.entry("c1")]))
        let failure = ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.connectionLost, retryable: true)
        backend.failTimeline(failure)
        let model = TimelineModel(scope: F.scope, backend: backend, retryClock: ImmediateClock())
        model.start()
        #expect(await eventually(120) { model.phase == .failed(failure) })
        backend.failTimeline(nil)
        model.retry()
        #expect(await eventually { model.phase == .ready && model.entries.count == 1 })
        model.stop()
    }

    @Test("a first load that fails while the daemon is still indexing is retried quietly, not shown as an error")
    func retriesQuietly() async {
        let backend = LibraryTestBackend(timeline: F.timeline([F.entry("c1")]))
        backend.failTimeline(ShellError(plumbCode: .notFound, messageKey: "error.not_found", retryable: false))
        let clock = ManualClock()
        let model = TimelineModel(scope: F.scope, backend: backend, retryClock: clock)
        model.start()
        #expect(await settle(clock) { backend.timelineCalls.count >= 2 })
        #expect(model.phase == .loading)
        backend.failTimeline(nil)
        #expect(await settle(clock, 120) { model.phase == .ready && model.entries.count == 1 })
        model.stop()
    }

    @Test("when the daemon's index run for this repository ends, the first page is read again")
    func indexIdle() async {
        let backend = LibraryTestBackend(timeline: F.timeline([]))
        let model = await started(backend)
        _ = await eventually { backend.isSubscribed(.indexProgress) }
        #expect(model.entries.isEmpty)
        backend.setTimeline(F.timeline([F.entry("c1")], meta: F.meta(2)))
        backend.push(.event(.indexIdleV1(IndexIdle(repoID: "r_1"))), to: .indexProgress)
        #expect(await eventually { model.entries.map(\.entryID) == ["c1"] })
        model.stop()
    }

    @Test("timeline.entry.added puts a new entry in time order and replaces one with the same id")
    func events() async {
        let backend = LibraryTestBackend(timeline: F.timeline([F.entry("c2", at: at(-100)), F.entry("c1", at: at(-200))]))
        let model = await started(backend)
        backend.push(.event(.timelineEntryAddedV1(F.entry("c3", at: at(0)))), to: .repoChanges)
        #expect(await eventually { model.entries.map(\.entryID) == ["c3", "c2", "c1"] })
        backend.push(.event(.timelineEntryAddedV1(F.entry("c2", at: at(-100), subject: "Reworded"))), to: .repoChanges)
        #expect(await eventually { model.entries.first { $0.entryID == "c2" }?.commit?.subject == "Reworded" })
        #expect(model.entries.count == 3)
        model.stop()
    }

    @Test("a reset keeps the entries and the next snapshot replaces them")
    func reset() async {
        let backend = LibraryTestBackend(timeline: F.timeline([F.entry("c1")]))
        let model = await started(backend)
        backend.push(.reset(SubResetReason(rawValue: "gap")), to: .repoChanges)
        #expect(await eventually { model.isStale })
        #expect(model.entries.count == 1)
        backend.push(.snapshot(.repoChanges(F.timeline([F.entry("n2"), F.entry("n1")], meta: F.meta(2)))), to: .repoChanges)
        #expect(await eventually { !model.isStale && model.entries.map(\.entryID) == ["n2", "n1"] })
        model.stop()
    }

    @Test("an entry opens its first document that still exists; a deleted document opens nothing")
    func opening() async {
        let entry = F.entry("c1", docs: [F.change("gone.md", .deleted), F.change("kept.md", .modified)])
        let model = await started(LibraryTestBackend(timeline: F.timeline([entry])))
        #expect(model.openRequest(for: .entry(entry))?.path == "kept.md")
        #expect(model.openRequest(for: .doc(entryID: "c1", change: F.change("gone.md", .deleted))) == nil)
        let request = model.openRequest(for: .doc(entryID: "c1", change: F.change("kept.md")))
        #expect(request == DocumentOpening.Request(repoID: "r_1", docUID: "d_kept.md", path: "kept.md"))
        #expect(model.openRequest(for: .entry(F.entry("c0"))) == nil, "an entry without documents opens nothing")
        model.stop()
    }
}

import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// b2-16: not indexed yet is its own state, not "can't find".
@Suite("Indexing state")
@MainActor
struct IndexingStateTests {
    private static let repo = "01890a5d-ac96-774b-bcce-b302099a8057"

    private func rpc(_ code: PlumbCode, details: [String: String]? = nil) -> PlumbClientError {
        .rpc(RPCError(
            code: -32000, message: "raw",
            data: ErrorData(plumbCode: code, messageKey: "error.\(code.rawValue)", retryable: code == .indexing, details: details)
        ))
    }

    private var indexing: PlumbClientError {
        rpc(.indexing, details: ["repo_id": Self.repo, "phase": "parse", "done": "412", "total": "2300"])
    }

    private func meta(indexing: IndexProgress?) -> ResultMeta {
        ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: indexing != nil, indexing: indexing)
    }

    @Test func theIndexingCodeMapsToTheIndexingKindWithItsProgress() {
        let error = ReaderError(indexing)
        #expect(error.kind == .indexing)
        #expect(error.indexProgress == IndexProgress(repoID: Self.repo, phase: .parse, done: 412, total: 2300))
        #expect(ReaderError(rpc(.notFound)).indexProgress == nil)
        #expect(error.message == "Still indexing this repository. This appears when it\u{2019}s done.")
    }

    @Test func aLoaderThatFailsWithIndexingShowsTheIndexingState() async {
        let failure = indexing
        let loader = PagedLoader<Int, Void> { _ in throw failure }
        await loader.load()
        #expect(loader.indexingProgress?.done == 412)
    }

    @Test func anEmptyFirstPageWhileTheFirstIndexRunsShowsTheIndexingState() async {
        let progress = IndexProgress(repoID: Self.repo, phase: .derive, done: 0, total: 0)
        let meta = meta(indexing: progress)
        let loader = PagedLoader<Int, Void> { _ in LoaderPage(items: [], nextCursor: nil, version: nil, info: (), indexing: meta.indexing) }
        await loader.load()
        #expect(loader.indexingProgress == progress)
    }

    @Test func realNotFoundRowsAndARealEmptyListKeepTheirOwnStates() async {
        let notFound = rpc(.notFound)
        let failing = PagedLoader<Int, Void> { _ in throw notFound }
        await failing.load()
        #expect(failing.indexingProgress == nil)
        #expect(failing.error?.kind == .notFound)

        let progress = IndexProgress(repoID: Self.repo, phase: .parse, done: 1, total: 2)
        let rows = PagedLoader<Int, Void> { _ in LoaderPage(items: [1], nextCursor: nil, version: nil, info: (), indexing: progress) }
        await rows.load()
        #expect(rows.indexingProgress == nil)

        let empty = PagedLoader<Int, Void> { _ in LoaderPage(items: [], nextCursor: nil, version: nil, info: ()) }
        await empty.load()
        #expect(empty.indexingProgress == nil)
    }

    @Test func refreshKeepsTheIndexingStateUntilTheNewAnswerLands() async {
        let failure = indexing
        let calls = Counter()
        let loader = PagedLoader<Int, Void> { _ in
            if await calls.next() == 1 { throw failure }
            return LoaderPage(items: [7], nextCursor: nil, version: nil, info: ())
        }
        await loader.load()
        #expect(loader.indexingProgress != nil)
        await loader.refresh()
        #expect(loader.indexingProgress == nil)
        #expect(loader.items == [7])
        #expect(loader.error == nil)
    }

    @Test func theCopyCountsFilesWithGroupedDigitsAndABarOnlyWithCounts() {
        let en = Locale(identifier: "en_US")
        let counted = ReaderIndexingModel(IndexProgress(repoID: Self.repo, phase: .parse, done: 412, total: 2300), appears: ReaderIndexingText.links, locale: en)
        #expect(counted.title == "Still indexing this repository.")
        #expect(counted.count == "412 of 2,300 files")
        #expect(counted.appears == "Links appear when it\u{2019}s done.")
        #expect(counted.fraction.map { abs($0 - 412.0 / 2300.0) < 1e-9 } == true)
        let uncounted = ReaderIndexingModel(IndexProgress(repoID: Self.repo, phase: .derive, done: 0, total: 0), appears: ReaderIndexingText.links, locale: en)
        #expect(uncounted.count == nil)
        #expect(uncounted.fraction == nil)
        let over = ReaderIndexingModel(IndexProgress(repoID: Self.repo, phase: .parse, done: 9, total: 3), appears: "", locale: en)
        #expect(over.fraction == 1)
    }

    @Test func indexProgressUpdatesSayRunningOrFinishedForTheRepository() {
        let run = IndexProgress(repoID: Self.repo, phase: .parse, done: 5, total: 9)
        let other = IndexProgress(repoID: "other", phase: .parse, done: 1, total: 2)
        let snap = { (running: [IndexProgress]) in
            PlumbSubscriptionUpdate.snapshot(SubscribeResult(sub: "s", cursor: "c", snapshot: .indexProgress(IndexProgressSnapshot(running: running))))
        }
        let event = { (data: EventData) in PlumbSubscriptionUpdate.event(SubEventParams(sub: "s", seq: 1, cursor: "c", data: data)) }
        #expect(ReaderIndexFollow.step(snap([other, run]), repoID: Self.repo) == .running(run))
        #expect(ReaderIndexFollow.step(snap([other]), repoID: Self.repo) == .finished)
        #expect(ReaderIndexFollow.step(event(.indexProgressV1(run)), repoID: Self.repo) == .running(run))
        #expect(ReaderIndexFollow.step(event(.indexProgressV1(other)), repoID: Self.repo) == nil)
        #expect(ReaderIndexFollow.step(event(.indexIdleV1(IndexIdle(repoID: Self.repo))), repoID: Self.repo) == .finished)
    }
}

private actor Counter {
    private var value = 0
    func next() -> Int {
        value += 1
        return value
    }
}

import Foundation
import PlumbClient
@testable import PlumbShell
import Synchronization

/// Index activity as the daemon answers it, for the model, presenter and snapshot tests (b2-22).
enum ActivityFixtures {
    /// Fixed clock of every test here: 2026-11-27 10:00:00 UTC.
    static let now = Date(timeIntervalSince1970: 1_795_860_000)

    static func ago(_ seconds: TimeInterval) -> Date { now.addingTimeInterval(-seconds) }

    static func stage(
        _ id: String, _ title: String, _ status: IndexStageStatus, done: Int64 = 0, total: Int64 = 0, count: Int64 = 0,
        unit: String? = nil, detail: String? = nil, took: TimeInterval? = nil, startedAgo: TimeInterval? = nil,
        movedAgo: TimeInterval? = nil
    ) -> IndexActivityStage {
        let started = startedAgo.map { ago($0) }
        return IndexActivityStage(
            id: id, title: title, detail: detail, status: status, done: done, total: total, count: count, unit: unit,
            startedAt: started, movedAt: status == .running ? ago(movedAgo ?? 1) : nil,
            finishedAt: status == .done ? started.flatMap { s in took.map { s.addingTimeInterval($0) } } : nil
        )
    }

    static func line(_ id: String?, _ text: String, _ secondsAgo: TimeInterval, live: Bool = false) -> IndexActivityEvent {
        IndexActivityEvent(id: id, at: ago(secondsAgo), text: text, live: live ? true : nil)
    }

    /// A first index: history, files and documents done, the default branch being checked (6 of 14 checks), 85 other
    /// worktrees waiting, and a log that rolled up to a handful of lines.
    static func indexing(id: String = "telltale", name: String = "telltale") -> IndexActivityRepo {
        IndexActivityRepo(
            repoID: id, name: name, state: .indexing, startedAt: ago(130), large: true, stages: [
                stage("history", "Read history", .done, count: 2171, unit: "commits", took: 12, startedAgo: 130),
                stage("files", "Read files", .done, count: 2300, unit: "files", took: 14, startedAgo: 118),
                stage("documents", "Found documents", .done, count: 196, unit: "documents", took: 2, startedAgo: 104),
                stage("checking", "Checking main", .running, done: 6, total: 14, unit: "checks", startedAgo: 100, movedAgo: 3),
                stage("others", "Other worktrees", .waiting, count: 85),
            ],
            events: [
                line(nil, "Started indexing", 130),
                line("history.start", "Reading history…", 130),
                line("history.progress", "Read 2,171 commits · 12 s", 130),
                line("files.start", "Reading 2,300 files in 3 branches and worktrees…", 118),
                line("files.progress", "Read 2,300 files · 14 s", 118),
                line("documents.start", "Finding documents…", 104),
                line("documents.progress", "Found 196 documents · 2 s", 104),
                line(nil, "Skipped 66 merged worktrees", 100),
                line("checking.start", "Checking main…", 100),
                line("checking.progress", "Checked 6 of 14 checks in main", 100, live: true),
            ]
        )
    }

    /// Reading files with a known total: a determinate bar.
    static func reading(id: String = "telltale", name: String = "telltale") -> IndexActivityRepo {
        IndexActivityRepo(
            repoID: id, name: name, state: .indexing, startedAt: ago(40), large: true, stages: [
                stage("history", "Read history", .done, count: 2171, unit: "commits", took: 12, startedAgo: 40),
                stage("files", "Reading files", .running, done: 1240, total: 4310, unit: "files", startedAgo: 28, movedAgo: 1),
                stage("documents", "Find documents", .waiting),
                stage("checking", "Check main", .waiting),
            ],
            events: [
                line(nil, "Started indexing", 40),
                line("history.start", "Reading history…", 40),
                line("history.progress", "Read 2,171 commits · 12 s", 40),
                line("files.start", "Reading 4,310 files in 3 branches and worktrees…", 28),
                line("files.progress", "Read 1,240 of 4,310 files", 28, live: true),
            ]
        )
    }

    /// The total is not known and nothing has moved for 25 s: "1,240 commits so far", "Still working".
    static func stalled(id: String = "telltale", name: String = "telltale") -> IndexActivityRepo {
        IndexActivityRepo(
            repoID: id, name: name, state: .indexing, startedAt: ago(95), large: true, stages: [
                stage("history", "Reading history", .running, done: 1240, unit: "commits", startedAgo: 95, movedAgo: 25),
                stage("files", "Read files", .waiting),
                stage("documents", "Find documents", .waiting),
                stage("checking", "Check main", .waiting),
            ],
            events: [
                line(nil, "Started indexing", 95),
                line("history.start", "Reading history…", 95),
                line("history.progress", "Read 1,240 commits so far", 95, live: true),
            ]
        )
    }

    /// A long console: 30 lines, the newest at the bottom.
    static func longLog(id: String = "telltale", name: String = "telltale") -> IndexActivityRepo {
        var repo = indexing(id: id, name: name)
        repo.events = (0 ..< 29).map { n in line(nil, "Findings for worktree-\(n + 1) are ready", Double(200 - n * 6)) }
            + [line("checking.progress", "Checked 3 of 85 other worktrees", 5, live: true)]
        return repo
    }

    static func idle(id: String = "telltale", name: String = "telltale") -> IndexActivityRepo {
        IndexActivityRepo(
            repoID: id, name: name, state: .idle, startedAt: ago(5 * 60 + 12), finishedAt: ago(120), lastIndexedAt: ago(120),
            stages: [stage("history", "Read history", .done, count: 2171, unit: "commits", took: 12, startedAgo: 300)],
            events: [
                line(nil, "Started indexing", 5 * 60 + 12),
                line("history.start", "Reading history…", 5 * 60 + 12),
                line("history.progress", "Read 2,171 commits · 12 s", 5 * 60 + 12),
                line("files.progress", "Read 2,300 files · 14 s", 290),
                line(nil, "Findings for main are ready", 200),
                line(nil, "Skipped 66 merged worktrees", 180),
                line(nil, "Finished indexing", 120),
            ]
        )
    }

    static func stopped(id: String = "telltale", name: String = "telltale") -> IndexActivityRepo {
        IndexActivityRepo(
            repoID: id, name: name, state: .failed,
            reason: "Indexing stopped before it finished. Plumb will try again when the files change.",
            startedAt: ago(90), finishedAt: ago(30), lastIndexedAt: ago(3600), stages: [
                stage("history", "Read history", .done, count: 2171, unit: "commits", took: 12, startedAgo: 90),
                IndexActivityStage(
                    id: "files", title: "Reading files", status: .failed, done: 412, total: 2300, count: 0, unit: "files",
                    startedAt: ago(78), finishedAt: nil
                ),
                stage("documents", "Find documents", .waiting),
            ],
            events: [
                line(nil, "Started indexing", 90),
                line(nil, "Indexing stopped before it finished", 30),
            ]
        )
    }

    static func paused(id: String = "telltale", name: String = "telltale") -> IndexActivityRepo {
        IndexActivityRepo(
            repoID: id, name: name, state: .paused,
            reason: "Watching is paused, so new changes are not picked up. Resume it from the Plumb menu.",
            lastIndexedAt: ago(900), stages: [], events: [line(nil, "Watching paused", 600)]
        )
    }

    static func offline(id: String = "telltale", name: String = "telltale") -> IndexActivityRepo {
        IndexActivityRepo(
            repoID: id, name: name, state: .offline,
            reason: "Plumb can't find this folder. Check that it is still there and that its drive is connected.",
            lastIndexedAt: ago(86_400), stages: [], events: []
        )
    }
}

/// Answers `index.activity` from a list the test sets; counts the asks.
final class ActivityReader: IndexActivityReading, Sendable {
    private struct State {
        var repos: [IndexActivityRepo]
        var asks = 0
        var failing = false
    }

    private let state: Mutex<State>

    init(_ repos: [IndexActivityRepo]) { state = Mutex(State(repos: repos)) }

    var asks: Int { state.withLock { $0.asks } }

    func set(_ repos: [IndexActivityRepo]) { state.withLock { $0.repos = repos } }

    func fail(_ failing: Bool) { state.withLock { $0.failing = failing } }

    func indexActivity(_: IndexActivityParams) async throws -> IndexActivityResult {
        let (repos, failing) = state.withLock { state -> ([IndexActivityRepo], Bool) in
            state.asks += 1
            return (state.repos, state.failing)
        }
        if failing { throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: true) }
        return IndexActivityResult(
            repos: repos, meta: ResultMeta(snapshotID: "activity@1", generation: 1, indexedAt: ActivityFixtures.now, stale: false)
        )
    }
}

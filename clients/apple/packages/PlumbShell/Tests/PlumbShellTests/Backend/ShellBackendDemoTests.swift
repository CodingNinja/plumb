import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

/// Everything one subscription delivered, for polling assertions.
private actor Feed {
    private(set) var updates: [ShellTopicUpdate] = []
    private var task: Task<Void, Never>?

    func start(_ stream: AsyncThrowingStream<ShellTopicUpdate, any Error>) {
        task = Task {
            do {
                for try await update in stream {
                    updates.append(update)
                }
            } catch {}
        }
    }

    func stop() {
        task?.cancel()
    }

    var snapshots: Int { updates.filter {
        if case .snapshot = $0 {
            true
        } else {
            false
        }
    }.count }
    var events: [EventData] { updates.compactMap {
        if case let .event(data) = $0 {
            data
        } else {
            nil
        }
    } }
    var resets: Int { updates.filter {
        if case .reset = $0 {
            true
        } else {
            false
        }
    }.count }

    func removed(_ reason: TodayRemovalReason) -> [String] {
        events.compactMap {
            if case let .todayItemRemovedV1(item) = $0, item.reason == reason {
                item.itemID
            } else {
                nil
            }
        }
    }

    func added() -> [String] {
        events.compactMap {
            if case let .todayItemAddedV1(item) = $0 {
                item.itemID
            } else {
                nil
            }
        }
    }
}

private func eventually(_ seconds: Double = 30, isolation _: isolated (any Actor)? = #isolation, _ condition: () async -> Bool) async -> Bool {
    let clock = ContinuousClock()
    let deadline = clock.now + .milliseconds(Int(seconds * 1000))
    while clock.now < deadline {
        if await condition() {
            return true
        }
        try? await Task.sleep(for: .milliseconds(20))
    }
    return await condition()
}

private extension Trait where Self == ConditionTrait {
    static var demoDaemon: Self {
        .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason))
    }
}

/// The shell backend through the real PlumbClient against `plumbd -mode demo`.
@Suite("Shell backend demo", .serialized, .timeLimit(.minutes(5)), .demoDaemon)
struct ShellBackendDemoTests {
    private let factory = WriteMetaFactory()

    private func telltale(_ backend: PlumbClientShellBackend) async throws -> RepoRow {
        try #require(await backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
    }

    private func scope(_ repo: RepoRow) -> Scope {
        Scope(repoID: repo.repoID, kind: .default, name: repo.defaultBranch ?? "main")
    }

    /// The last finding items of NEEDS YOU: the demo timer resolves one of the first confirmed ones at step 12.
    private func lastFindingItems(_ backend: PlumbClientShellBackend, _ repo: RepoRow, count: Int) async throws -> [TodayItem] {
        let page = try await backend.todayList(TodayListParams(repoID: repo.repoID, section: .needsYou, limit: 200))
        return Array(page.items.filter { $0.findingID != nil }.suffix(count))
    }

    @Test("every shell op once, decoded to its generated type")
    func everyOp() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend

        let repos = try await backend.reposList(ReposListParams())
        #expect(Set(repos.repos.map(\.name)) == ["telltale", "helm-ios", "edge-proxy", "empty-notes", "telltale-shallow"])
        let tell = try #require(repos.repos.first { $0.name == "telltale" })
        let summary = try await backend.reposSummary(ReposSummaryParams(scope: scope(tell)))
        #expect(summary.counts.today == 13)
        let scopes = try await backend.scopesList(ScopesListParams(repoID: tell.repoID))
        #expect(scopes.scopes.contains { $0.label == "feature/can-decoder" })
        let today = try await backend.todayGet(TodayGetParams(repoID: tell.repoID))
        #expect(today.needsYouCount == 13)
        let items = try await backend.todayList(TodayListParams(repoID: tell.repoID, section: .needsYou, limit: 5))
        #expect(Int64(items.items.count) == today.needsYouCount, "limit 5 pages are followed to the end")
        #expect(items.nextCursor == nil)
        let findings = try await backend.findingsList(FindingsListParams(scope: scope(tell), limit: 10))
        #expect(!findings.findings.isEmpty)
        let judged = try await lastFindingItems(backend, tell, count: 2)
        let detail = try await backend.findingsGet(FindingsGetParams(findingID: #require(judged[0].findingID)))
        #expect(!detail.evidence.isEmpty)

        let set = try await backend.findingsSetState(FindingsSetStateParams(
            findingIds: [#require(judged[0].findingID)], state: .dismissed, extent: .item, meta: factory.newWrite(repoID: tell.repoID)
        ))
        let undone = try await backend.judgmentsUndo(JudgmentsUndoParams(judgmentID: set.judgmentID, meta: factory.newWrite(repoID: tell.repoID)))
        #expect(undone.judgmentID == set.judgmentID)
        let ack = try await backend.todayAck(TodayAckParams(itemIds: [judged[1].itemID], mode: .done, meta: factory.newWrite(repoID: tell.repoID)))
        #expect(!ack.judgmentID.isEmpty)
        let subject = try #require(detail.finding.subject)
        let annotated = try await backend.documentsAnnotate(DocumentsAnnotateParams(
            docUID: subject.docUID, action: .keepClassification, meta: factory.newWrite(repoID: tell.repoID)
        ))
        #expect(!annotated.judgmentID.isEmpty)
        let reconcile = try await backend.reposReconcile(ReposReconcileParams(repoID: tell.repoID, meta: factory.newWrite(repoID: tell.repoID)))
        #expect(!reconcile.jobID.isEmpty)
        let paused = try await backend.reposSetWatching(ReposSetWatchingParams(repoID: tell.repoID, paused: true, meta: factory.newWrite(repoID: tell.repoID)))
        #expect(paused.paused)
        #expect(paused.repoIds == [tell.repoID])
        let resumed = try await backend.reposSetWatching(ReposSetWatchingParams(
            repoID: tell.repoID,
            paused: false,
            meta: factory.newWrite(repoID: tell.repoID)
        ))
        #expect(!resumed.paused)
        await daemon.stop()
    }

    @Test("each topic delivers its snapshot, then one event")
    func topics() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .every(.milliseconds(100)))
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend
        let tell = try await telltale(backend)

        // Topics the timer moves on its own.
        for topic in [ShellTopic.indexProgress(repoID: nil), .agentsActivity(repoID: nil), .notifications] {
            let feed = Feed()
            await feed.start(backend.subscribe(topic))
            #expect(await eventually { await feed.snapshots == 1 }, "\(topic) snapshot")
            #expect(await eventually { await !feed.events.isEmpty }, "\(topic) event")
            await feed.stop()
        }

        // Topics a write moves.
        let repos = Feed(), summary = Feed(), todayFeed = Feed()
        await repos.start(backend.subscribe(.repos))
        await summary.start(backend.subscribe(.reposSummary(scope(tell))))
        await todayFeed.start(backend.subscribe(.today(repoID: tell.repoID)))
        #expect(await eventually {
            let counts = await [repos.snapshots, summary.snapshots, todayFeed.snapshots]
            return counts == [1, 1, 1]
        })
        let item = try #require(await lastFindingItems(backend, tell, count: 1).first)
        _ = try await backend.findingsSetState(FindingsSetStateParams(
            findingIds: [#require(item.findingID)], state: .dismissed, extent: .item, meta: factory.newWrite(repoID: tell.repoID)
        ))
        _ = try await backend.reposSetWatching(ReposSetWatchingParams(repoID: tell.repoID, paused: true, meta: factory.newWrite(repoID: tell.repoID)))
        #expect(await eventually { await !todayFeed.events.isEmpty }, "today event")
        #expect(await eventually { await !summary.events.isEmpty }, "repos.summary event")
        #expect(await eventually { await !repos.events.isEmpty }, "repos event")
        for feed in [repos, summary, todayFeed] {
            await feed.stop()
        }
        await daemon.stop()
    }

    @Test("a triage and its undo publish removed then added")
    func triageThenUndo() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend
        let tell = try await telltale(backend)
        let feed = Feed()
        await feed.start(backend.subscribe(.today(repoID: tell.repoID)))
        #expect(await eventually { await feed.snapshots == 1 })
        let item = try #require(await lastFindingItems(backend, tell, count: 1).first)

        let judgment = try await backend.findingsSetState(FindingsSetStateParams(
            findingIds: [#require(item.findingID)], state: .dismissed, extent: .item, meta: factory.newWrite(repoID: tell.repoID)
        ))
        #expect(await eventually { await feed.removed(.judged) == [item.itemID] })
        _ = try await backend.judgmentsUndo(JudgmentsUndoParams(judgmentID: judgment.judgmentID, meta: factory.newWrite(repoID: tell.repoID)))
        #expect(await eventually { await feed.added() == [item.itemID] })
        let order = await feed.events.compactMap { event -> String? in
            switch event {
            case .todayItemRemovedV1: "removed"
            case .todayItemAddedV1: "added"
            default: nil
            }
        }
        #expect(order == ["removed", "added"])
        await feed.stop()
        await daemon.stop()
    }

    @Test("the same idempotency key twice applies once")
    func idempotency() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend
        let tell = try await telltale(backend)
        let feed = Feed()
        await feed.start(backend.subscribe(.today(repoID: tell.repoID)))
        #expect(await eventually { await feed.snapshots == 1 })
        let before = try await backend.todayGet(TodayGetParams(repoID: tell.repoID)).needsYouCount
        let item = try #require(await lastFindingItems(backend, tell, count: 1).first)

        let params = try FindingsSetStateParams(
            findingIds: [#require(item.findingID)], state: .dismissed, extent: .item, meta: factory.newWrite(repoID: tell.repoID)
        )
        let first = try await backend.findingsSetState(params)
        let second = try await backend.findingsSetState(params)
        #expect(second.judgmentID == first.judgmentID, "the replay returns the first answer")
        #expect(try await backend.todayGet(TodayGetParams(repoID: tell.repoID)).needsYouCount == before - 1)
        #expect(await eventually { await feed.removed(.judged) == [item.itemID] })
        try await Task.sleep(for: .milliseconds(200))
        #expect(await feed.removed(.judged).count == 1, "one removal event, not two")
        await feed.stop()
        await daemon.stop()
    }

    @Test("-demo-fail today.list=unavailable is an honest, retryable ShellError")
    func honestError() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off, failures: ["today.list=unavailable"])
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend
        let tell = try await telltale(backend)
        do {
            _ = try await backend.todayList(TodayListParams(repoID: tell.repoID, section: .needsYou, limit: 50))
            Issue.record("today.list must fail under -demo-fail")
        } catch let error as ShellError {
            #expect(error.plumbCode == .unavailable)
            #expect(!error.messageKey.isEmpty)
            #expect(!error.messageKey.hasPrefix("client."), "the daemon answered; this is not a client fault")
            #expect(error.retryable)
        }
        #expect(try await backend.todayGet(TodayGetParams(repoID: tell.repoID)).needsYouCount == 13, "other ops still work")
        await daemon.stop()
    }

    @Test("SIGTERM then a new daemon: the connection model reconnects and the subscription resets or resumes")
    @MainActor
    func reconnect() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend
        let tell = try await telltale(backend)
        let model = ConnectionModel()
        await model.observe(backend.connectionStates())
        let feed = Feed()
        await feed.start(backend.subscribe(.today(repoID: tell.repoID)))
        #expect(await eventually { await feed.snapshots == 1 })
        #expect(await eventually { model.status == .connected })

        await daemon.terminateDaemon()
        #expect(await eventually { model.isOffline }, "the model notices the daemon is gone")
        try await daemon.restartDaemon()
        #expect(await eventually(30) { model.status == .connected }, "the client reconnects by itself")
        // A fresh daemon has no memory of the old subscription: the stream says so with a reset and a new snapshot.
        #expect(await eventually(30) { await feed.snapshots == 2 })
        #expect(await feed.resets >= 1)
        let updates = await feed.updates
        let secondSnapshot = try #require(updates.indices.last {
            if case .snapshot = updates[$0] {
                true
            } else {
                false
            }
        })
        #expect(secondSnapshot > 0)
        guard case .reset = updates[secondSnapshot - 1] else {
            Issue.record("the second snapshot is not preceded by a reset")
            return
        }
        // The new session works.
        #expect(try await backend.todayGet(TodayGetParams(repoID: tell.repoID)).needsYouCount == 13)
        model.stopObserving()
        await feed.stop()
        await daemon.stop()
    }
}

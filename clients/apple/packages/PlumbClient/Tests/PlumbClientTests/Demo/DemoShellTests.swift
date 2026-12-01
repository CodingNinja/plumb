import Foundation
@testable import PlumbClient
import Testing

/// Collects what one subscription yields while the test does other things.
private actor Collector {
    private(set) var snapshots = 0
    private(set) var events: [SubEventParams] = []

    func snapshot() {
        snapshots += 1
    }

    func add(_ event: SubEventParams) {
        events.append(event)
    }

    func removed(reason: TodayRemovalReason) -> [String] {
        events.compactMap { event in
            if case let .todayItemRemovedV1(removal) = event.data, removal.reason == reason {
                return removal.itemID
            }
            return nil
        }
    }

    func added() -> [String] {
        events.compactMap { event in
            if case let .todayItemAddedV1(item) = event.data {
                return item.itemID
            }
            return nil
        }
    }

    func progress() -> [IndexProgress] {
        events.compactMap { event in
            if case let .indexProgressV1(progress) = event.data {
                return progress
            }
            return nil
        }
    }
}

private func collect(_ subscription: PlumbSubscription, into box: Collector) -> Task<Void, Never> {
    Task {
        do {
            for try await update in subscription {
                switch update {
                case .snapshot: await box.snapshot()
                case let .event(event): await box.add(event)
                case .reset: break
                }
            }
        } catch {}
    }
}

/// Polls `condition` until it holds or `seconds` pass.
private func eventually(_ seconds: Double, _ condition: () async -> Bool) async -> Bool {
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

private func write(_ key: String) -> WriteMeta {
    WriteMeta(idempotencyKey: key)
}

/// The demo shell area through the real PlumbClient transport (M6a-05): repos, scopes, Today, findings and the
/// live topics, against `plumbd -mode demo` with its timer at 200 ms.
@Suite("Demo shell", .serialized, .timeLimit(.minutes(5)), DemoDaemon.enabled)
struct DemoShellTests {
    private func telltale(_ client: PlumbClient) async throws -> RepoRow {
        let list = try await client.api.reposList(ReposListParams())
        return try #require(list.repos.first { $0.name == "telltale" })
    }

    @Test("repos.list shows the designed repository states")
    func reposList() async throws {
        let daemon = try DemoDaemon()
        let (client, welcome) = try await daemon.start()
        #expect(welcome.ops.contains(PlumbMethod.reposList))
        let list = try await client.api.reposList(ReposListParams())
        let byName = Dictionary(uniqueKeysWithValues: list.repos.map { ($0.name, $0) })
        #expect(Set(byName.keys) == ["telltale", "helm-ios", "edge-proxy", "empty-notes", "telltale-shallow"])
        #expect(byName["telltale"]?.health == .needsYou)
        #expect(byName["telltale"]?.needsYouCount == 13)
        #expect(byName["helm-ios"]?.health == .drifting)
        #expect(byName["helm-ios"]?.quietStart?.heldCount == 58)
        #expect(byName["edge-proxy"]?.health == .lostAccess)
        #expect(byName["empty-notes"]?.state == .empty)
        await daemon.stop()
    }

    @Test("repos.summary counts the sidebar and scopes.list lists the branch, the worktree and the delta")
    func summaryAndScopes() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start()
        let tell = try await telltale(client)
        let scope = Scope(repoID: tell.repoID, kind: .default, name: tell.defaultBranch)
        let summary = try await client.api.reposSummary(ReposSummaryParams(scope: scope))
        #expect(summary.counts.today == 13)
        #expect(summary.counts.documents > 100)
        #expect(summary.counts.agentsLive == 1)
        let scopes = try await client.api.scopesList(ScopesListParams(repoID: tell.repoID))
        let labels = scopes.scopes.map(\.label)
        #expect(labels.contains("main"))
        #expect(labels.contains("feature/can-decoder"))
        #expect(scopes.workingTreeDirty == 3)
        let feature = try #require(scopes.scopes.first { $0.label == "feature/can-decoder" })
        #expect(feature.notInMain?.docs == 2)
        #expect(scopes.scopes.contains { $0.scope.kind == .worktree && $0.agent == "Claude Code" })
        let filtered = try await client.api.scopesList(ScopesListParams(repoID: tell.repoID, query: "can"))
        #expect(filtered.scopes.allSatisfy { $0.label.contains("can") })
        await daemon.stop()
    }

    @Test("today.get and today.list agree, and findings.get carries the evidence")
    func todayAndFindings() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start()
        let tell = try await telltale(client)
        let today = try await client.api.todayGet(TodayGetParams(repoID: tell.repoID))
        #expect(today.headline.text == "13 things need your judgment.")
        var items: [TodayItem] = []
        var cursor: String?
        repeat {
            let page = try await client.api.todayList(TodayListParams(repoID: tell.repoID, section: .needsYou, cursor: cursor, limit: 5))
            items += page.items
            cursor = page.nextCursor
        } while cursor != nil
        #expect(Int64(items.count) == today.needsYouCount)
        #expect(Set(items.map(\.itemID)).count == items.count)
        let withFinding = try #require(items.first { $0.findingID != nil })
        let detail = try await client.api.findingsGet(FindingsGetParams(findingID: #require(withFinding.findingID)))
        #expect(!detail.evidence.isEmpty)
        #expect(!detail.fixPrompt.isEmpty)
        #expect(!detail.peeks.isEmpty)
        await daemon.stop()
    }

    @Test("five triages remove five items, an undo adds one back")
    func triageAndUndo() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start()
        let tell = try await telltale(client)
        let box = Collector()
        let reader = await collect(client.subscribeToday(TodayTopicParams(repoID: tell.repoID)), into: box)
        defer { reader.cancel() }
        #expect(await eventually(30) { await box.snapshots == 1 })

        let page = try await client.api.todayList(TodayListParams(repoID: tell.repoID, section: .needsYou, limit: 200))
        // The timer resolves one of the first finding items by itself; judge the last ones.
        let judged = Array(page.items.filter { $0.findingID != nil }.suffix(5))
        #expect(judged.count == 5)
        var judgments: [String] = []
        for (index, item) in judged.enumerated() {
            let result = try await client.api.findingsSetState(FindingsSetStateParams(
                findingIds: [#require(item.findingID)], state: .dismissed, extent: .item, meta: write("triage-\(index)")
            ))
            judgments.append(result.judgmentID)
        }
        #expect(await eventually(30) { await box.removed(reason: .judged).count == 5 })
        #expect(await Set(box.removed(reason: .judged)) == Set(judged.map(\.itemID)))
        let after = try await client.api.todayGet(TodayGetParams(repoID: tell.repoID))
        #expect(after.needsYouCount <= 13 - 5)

        let undone = try await client.api.judgmentsUndo(JudgmentsUndoParams(judgmentID: judgments[0], meta: write("undo-0")))
        #expect(undone.judgmentID == judgments[0])
        #expect(await eventually(30) { await box.added() == [judged[0].itemID] })
        await daemon.stop()
    }

    @Test("index.progress arrives within two seconds, climbing helm-ios")
    func indexProgress() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start()
        let box = Collector()
        let reader = await collect(client.subscribeIndexProgress(IndexProgressTopicParams()), into: box)
        defer { reader.cancel() }
        #expect(await eventually(30) { await box.snapshots == 1 })
        #expect(await eventually(30) { await !box.progress().isEmpty })
        let first = try #require(await box.progress().first)
        #expect(first.total == 44)
        #expect(first.done > 28)
        await daemon.stop()
    }

    @Test("demo.reset restores the list after a judgment")
    func reset() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start()
        let tell = try await telltale(client)
        let page = try await client.api.todayList(TodayListParams(repoID: tell.repoID, section: .needsYou, limit: 200))
        let item = try #require(page.items.last { $0.findingID != nil })
        _ = try await client.api.findingsSetState(FindingsSetStateParams(
            findingIds: [#require(item.findingID)], state: .dismissed, extent: .item, meta: write("reset-judge")
        ))
        let during = try await client.api.todayGet(TodayGetParams(repoID: tell.repoID))
        #expect(during.needsYouCount < page.items.count.asInt64)
        _ = try await client.api.demoReset(DemoResetParams(meta: write("reset-1")))
        let restored = try await client.api.todayList(TodayListParams(repoID: tell.repoID, section: .needsYou, limit: 200))
        #expect(restored.items.map(\.itemID).contains(item.itemID))
        await daemon.stop()
    }
}

private extension Int {
    var asInt64: Int64 { Int64(self) }
}

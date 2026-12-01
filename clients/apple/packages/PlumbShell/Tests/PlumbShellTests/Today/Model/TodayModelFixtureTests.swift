import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private let telltale = "r_9776797959db"

/// TodayModel over the committed demo exports (`fixtures-demo/responses/shell`, `events/shell/today/triage.jsonl`).
@MainActor
@Suite("TodayModel on fixtures")
struct TodayModelFixtureTests {
    /// Only the today script runs, so the clock has exactly one sleeper: the topic waiting for its next event.
    private func makeModel(_ clock: ManualClock) throws -> TodayModel {
        let backend = try FixtureShellBackend(
            fixtures: DemoFixtures.locate(), clock: clock, eventInterval: .seconds(2),
            scripts: [Topic.today.rawValue: "today/triage.jsonl"]
        )
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        return TodayModel(repoID: telltale, backend: backend, clock: FixedClock(Date(timeIntervalSince1970: 1_761_209_400)), defaults: defaults)
    }

    @Test("the telltale header and queue are what the export says")
    func header() async throws {
        let model = try makeModel(ManualClock())
        model.start()
        #expect(await eventually { model.phase == .ready })
        #expect(model.needsYou.count == 13)
        #expect(model.progress == 13)
        #expect(model.laterCount == 12)
        #expect(model.chips?.sessions == 2)
        #expect(model.aiFootnoteKey == nil)
        #expect(model.quietStartBanners.isEmpty)
        #expect(model.summary?.headline.template == .mostlyInPlumb)
        // Sessions group first in the export; no receipt names its items, so every row stays in queue order.
        #expect(model.focusOrder == model.needsYou.map(\.itemID))
        model.stop()
    }

    @Test("the attention budget as sent: at most 5 non-Critical/High new items per repository and day in NEEDS YOU")
    func attentionBudget() async throws {
        let model = try makeModel(ManualClock())
        model.start()
        #expect(await eventually { model.phase == .ready })
        let limit = model.summary?.quietStart.first?.dailyLimit ?? 5
        var perDay: [String: Int] = [:]
        for item in model.needsYou where item.severity != .critical && item.severity != .high && item.kind != .sessionReceipt {
            let day = item.createdAt.formatted(.iso8601.year().month().day())
            perDay["\(item.repoID) \(day)", default: 0] += 1
        }
        #expect(!perDay.isEmpty)
        #expect(perDay.values.allSatisfy { Int64($0) <= limit })
        // LATER is counted, never hidden: its items load when expanded and every one is a finding the user can still reach.
        await model.expandLater()
        #expect(model.later.items.count == model.laterCount)
        model.stop()
    }

    @Test("the replayed triage script: a removal, then the summary, move the progress 13 -> 12")
    func replay() async throws {
        let clock = ManualClock()
        let model = try makeModel(clock)
        model.start()
        #expect(await eventually { model.phase == .ready && clock.sleepers >= 1 })
        #expect(model.needsYou.contains { $0.itemID == "i_86c3cb7902ad" })
        clock.advance(by: .seconds(2))
        #expect(await eventually { !model.needsYou.contains { $0.itemID == "i_86c3cb7902ad" } })
        #expect(model.progress == 12, "the removal already advanced the progress")
        #expect(await eventually { clock.sleepers >= 1 })
        clock.advance(by: .seconds(2))
        #expect(await eventually { model.summary?.headline.counts["needs_you"] == 12 })
        #expect(model.progress == 12)
        #expect(model.progressStart == 13)
        model.stop()
    }

    @Test("an empty repository shows overview modules and the quiet-start banner with zero held")
    func emptyRepo() async throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2))
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        let model = TodayModel(repoID: "r_fdde05ab68e7", backend: backend, clock: FixedClock(Date(timeIntervalSince1970: 1_761_209_400)), defaults: defaults)
        model.start()
        #expect(await eventually { model.phase == .ready })
        #expect(model.needsYou.isEmpty)
        #expect(model.showsOverview)
        #expect(model.quietStartBanners.map(\.heldCount) == [0])
        model.stop()
    }

    @Test("a repository whose index is gone reads 'Snapshot from' its last index", ShellTextTrait.compiled)
    func missingRepo() async throws {
        let backend = try FixtureShellBackend(
            fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2),
            scripts: [Topic.repos.rawValue: "repos/pause.jsonl"]
        )
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        let model = TodayModel(repoID: nil, backend: backend, clock: FixedClock(Date(timeIntervalSince1970: 1_761_209_400)), defaults: defaults)
        model.start()
        #expect(await eventually { !model.missingRepos.isEmpty })
        let row = try #require(model.missingRepos.first { $0.name == "edge-proxy" })
        var caption = try #require(model.snapshotCaption(row, locale: Locale(identifier: "en_US")))
        caption.locale = Locale(identifier: "en_US")
        #expect(String(localized: caption).hasPrefix("Snapshot from "))
        model.stop()
    }
}

enum ShellTextTrait {
    static let compiled = ConditionTrait.enabled(if: ShellText.isCompiled(table: "Today"), "catalogs are compiled by make test-shell")
}

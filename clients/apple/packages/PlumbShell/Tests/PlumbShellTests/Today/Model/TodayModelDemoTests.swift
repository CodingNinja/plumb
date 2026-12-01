import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private extension Trait where Self == ConditionTrait {
    static var demoDaemon: Self {
        .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason))
    }
}

/// TodayModel against the real PlumbClient and `plumbd -mode demo`.
@MainActor
@Suite("TodayModel demo", .serialized, .timeLimit(.minutes(5)), .demoDaemon)
struct TodayModelDemoTests {
    private let factory = WriteMetaFactory()

    private func model(_ daemon: ShellDemoDaemon, repoID: String?, timeout: any Clock<Duration> = ContinuousClock()) -> TodayModel {
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        return TodayModel(
            repoID: repoID, backend: daemon.backend, clock: FixedClock(Date(timeIntervalSince1970: 1_761_209_400)),
            defaults: defaults, timeoutClock: timeout
        )
    }

    private func telltale(_ daemon: ShellDemoDaemon) async throws -> RepoRow {
        try #require(await daemon.backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
    }

    @Test("all repositories: banners for both quiet-start repositories, AI off footnote, the attention budget")
    func allRepositories() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let model = model(daemon, repoID: nil)
        model.start()
        #expect(await eventually(30) { model.phase == .ready })
        #expect(model.needsYou.count == 17)
        #expect(model.quietStartBanners.map(\.repoName).sorted() == ["empty-notes", "helm-ios"])
        #expect(model.quietStartBanners.first { $0.repoName == "helm-ios" }?.heldCount == 58)
        #expect(model.quietStartBanners.first { $0.repoName == "empty-notes" }?.heldCount == 0)
        #expect(model.aiFootnoteKey == "today.ai_off.unsupported_device")
        #expect(model.summary?.headline.template == .drifting)
        var perDay: [String: Int] = [:]
        for item in model.needsYou where item.severity != .critical && item.severity != .high && item.kind != .sessionReceipt {
            perDay["\(item.repoID) \(item.createdAt.formatted(.iso8601.year().month().day()))", default: 0] += 1
        }
        #expect(perDay.values.allSatisfy { $0 <= 5 })
        #expect(model.laterCount == 70, "58 + 12 held items stay counted")
        model.stop()
    }

    @Test("a chip refetches only that kind")
    func chip() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let tell = try await telltale(daemon)
        let model = model(daemon, repoID: tell.repoID)
        model.start()
        #expect(await eventually(30) { model.phase == .ready })
        await model.toggleChip(.sessions)
        #expect(!model.needsYou.isEmpty)
        #expect(model.needsYou.allSatisfy { $0.kind == .sessionReceipt })
        #expect(model.needsYou.count == model.count(of: .sessions))
        await model.toggleChip(.sessions)
        #expect(model.needsYou.count == 13)
        model.stop()
    }

    @Test("a judgment arrives as a removal, then the summary; an undo puts the card back where it was")
    func judgment() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let tell = try await telltale(daemon)
        let model = model(daemon, repoID: tell.repoID)
        model.start()
        #expect(await eventually(30) { model.phase == .ready })
        let before = model.needsYou.map(\.itemID)
        let target = try #require(model.needsYou.last { $0.findingID != nil })
        let judged = try await daemon.backend.findingsSetState(FindingsSetStateParams(
            findingIds: [#require(target.findingID)], state: .dismissed, extent: .item, meta: factory.newWrite(repoID: tell.repoID)
        ))
        #expect(await eventually { !model.needsYou.contains { $0.itemID == target.itemID } })
        #expect(await eventually { model.summary?.needsYouCount == 12 && model.summary?.headline.counts["needs_you"] == 12 })
        #expect(model.progress == 12)
        _ = try await daemon.backend.judgmentsUndo(JudgmentsUndoParams(judgmentID: judged.judgmentID, meta: factory.newWrite(repoID: tell.repoID)))
        #expect(await eventually { model.needsYou.map(\.itemID) == before })
        #expect(await eventually { model.summary?.needsYouCount == 13 })
        model.stop()
    }

    @Test("the step-12 auto-resolve strikes through, leaves and is counted as resolved automatically")
    func autoResolve() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .every(.milliseconds(500)))
        defer { Task { await daemon.stop() } }
        let tell = try await telltale(daemon)
        let timeout = ManualClock()
        let model = model(daemon, repoID: tell.repoID, timeout: timeout)
        model.start()
        #expect(await eventually(30) { model.phase == .ready })
        let start = model.summary?.resolvedWeek.automatic ?? 0
        let isFinding: (String) -> Bool = { id in model.needsYou.first { $0.itemID == id }?.kind == .finding }
        #expect(await eventually(40) { model.resolving.contains(where: isFinding) }, "a finding item enters resolving (step 12)")
        let leaving = model.resolving
        for id in leaving {
            #expect(model.needsYou.contains { $0.itemID == id }, "it stays in place while it fades")
            model.finishResolving(id)
            #expect(!model.needsYou.contains { $0.itemID == id })
        }
        #expect((model.summary?.resolvedWeek.automatic ?? 0) > start)
        model.stop()
    }
}

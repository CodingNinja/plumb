import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

/// Judgment undo on `FixtureShellBackend`: the manager's stacks, the writes, expiry and the toast.
@MainActor
struct UndoHarness {
    let backend: FixtureShellBackend
    let manager = UndoManager()
    let controller: JudgmentUndoController
    let clock = StepClock()
    let timers = ManualClock()
    let sink: AsyncStream<TriageRecord>.Continuation

    init(stubbed: Bool = true) throws {
        backend = try FixtureShellBackend(fixtures: DemoFixtures.locate())
        if stubbed {
            backend.stubJudgment(JudgmentResult(judgmentID: "j_undo", applied: []))
        }
        manager.groupsByEvent = false
        let (records, sink) = AsyncStream.makeStream(of: TriageRecord.self)
        self.sink = sink
        controller = JudgmentUndoController(
            records: records, backend: backend, clock: clock, undoManager: manager,
            writeMeta: WriteMetaFactory(makeID: UndoHarness.counter()), timerClock: timers
        )
    }

    static func counter() -> @Sendable () -> String {
        let count = Recorder<Int>()
        return {
            count.append(1)
            return "u\(count.count)"
        }
    }

    /// 30 seconds after the harness clock's start.
    var window: Date { clock.now().addingTimeInterval(30) }

    func record(
        _ state: FindingJudgment = .confirmed, ids: [String] = ["i_1"], judgment: String = "j_1", until: Date?? = .none
    ) -> TriageRecord {
        let params = FindingsSetStateParams(
            findingIds: ids.map { "f_" + $0 }, state: state, extent: .item, meta: WriteMeta(repoID: "r_1", idempotencyKey: "ik-orig-\(judgment)")
        )
        let end: Date? = until ?? window
        return TriageRecord(
            op: .setState(params), result: JudgmentResult(judgmentID: judgment, applied: [], undoUntil: end), itemIDs: ids
        )
    }

    func undo() async {
        manager.undo()
        await controller.idle()
    }

    func redo() async {
        manager.redo()
        await controller.idle()
    }

    var undoCalls: [JudgmentsUndoParams] {
        backend.writes.compactMap {
            if case let .judgmentsUndo(params) = $0 {
                params
            } else {
                nil
            }
        }
    }

    var setStates: [FindingsSetStateParams] {
        backend.writes.compactMap {
            if case let .findingsSetState(params) = $0 {
                params
            } else {
                nil
            }
        }
    }
}

@MainActor
@Suite("Judgment undo")
struct UndoControllerTests {
    @Test("a result registers one group named for the verb; undo calls judgments.undo with a fresh key")
    func undoOne() async throws {
        let harness = try UndoHarness()
        harness.controller.register(harness.record(.confirmed))
        #expect(harness.manager.canUndo)
        if ShellText.isCompiled(table: "Undo") {
            #expect(harness.manager.undoActionName == "Confirm Problem")
            #expect(harness.manager.undoMenuItemTitle.hasSuffix("Confirm Problem"))
        }
        await harness.undo()
        #expect(harness.undoCalls.map(\.judgmentID) == ["j_1"])
        let key = try #require(harness.undoCalls.first?.meta.idempotencyKey)
        #expect(key != "ik-orig-j_1")
        #expect(harness.manager.canRedo)
        #expect(!harness.manager.canUndo)
    }

    @Test("redo re-issues the original op with a fresh key and undo then targets the new judgment id")
    func redoIssuesAgain() async throws {
        let harness = try UndoHarness()
        let original = harness.record(.dismissed, ids: ["i_7"], judgment: "j_1")
        harness.controller.register(original)
        await harness.undo()
        harness.backend.stubJudgment(JudgmentResult(judgmentID: "j_2", applied: [], undoUntil: harness.window))
        await harness.redo()
        let issued = try #require(harness.setStates.first)
        guard case let .setState(params) = original.op else { return }
        #expect(issued.findingIds == params.findingIds)
        #expect(issued.state == .dismissed)
        #expect(issued.meta.idempotencyKey != params.meta.idempotencyKey)
        #expect(issued.meta.repoID == "r_1")
        #expect(harness.manager.canUndo)
        await harness.undo()
        #expect(harness.undoCalls.map(\.judgmentID) == ["j_1", "j_2"])
        #expect(Set(harness.undoCalls.map(\.meta.idempotencyKey)).count == 2)
    }

    @Test("an undo and redo chain of three: newest first back, oldest first forward, unlimited depth")
    func chain() async throws {
        let harness = try UndoHarness()
        for index in 1 ... 3 {
            harness.controller.register(harness.record(ids: ["i_\(index)"], judgment: "j_\(index)"))
        }
        for _ in 1 ... 3 {
            await harness.undo()
        }
        #expect(harness.undoCalls.map(\.judgmentID) == ["j_3", "j_2", "j_1"])
        #expect(!harness.manager.canUndo)
        harness.backend.stubJudgment(JudgmentResult(judgmentID: "j_again", applied: [], undoUntil: harness.window))
        for _ in 1 ... 3 {
            await harness.redo()
        }
        #expect(harness.setStates.map(\.findingIds) == [["f_i_1"], ["f_i_2"], ["f_i_3"]])
        #expect(harness.manager.levelsOfUndo == 0)
        for index in 4 ... 60 {
            harness.controller.register(harness.record(ids: ["i_\(index)"], judgment: "j_\(index)"))
        }
        #expect(harness.manager.canUndo)
        for _ in 1 ... 60 {
            harness.manager.undo()
        }
        await harness.controller.idle()
        #expect(harness.undoCalls.count == 63)
    }

    @Test("a record on the stream registers a group")
    func fromStream() async throws {
        let harness = try UndoHarness()
        harness.sink.yield(harness.record())
        #expect(await eventually { harness.manager.canUndo })
    }

    @Test("a result already past undo_until registers nothing; one without undo_until has no deadline")
    func deadlines() async throws {
        let harness = try UndoHarness()
        harness.controller.register(harness.record(until: .some(harness.clock.now().addingTimeInterval(-1))))
        #expect(!harness.manager.canUndo)
        harness.controller.register(harness.record(until: .some(nil)))
        #expect(harness.manager.canUndo)
        #expect(harness.timers.sleepers == 0)
        harness.clock.advance(100_000)
        await harness.undo()
        #expect(harness.undoCalls.map(\.judgmentID) == ["j_1"])
    }

    @Test("at undo_until the group is removed and a notice says it can no longer be undone; others stay")
    func expiry() async throws {
        let harness = try UndoHarness()
        harness.controller.register(harness.record(.dismissed, ids: ["i_1"], judgment: "j_1", until: .some(harness.clock.now().addingTimeInterval(10))))
        harness.controller.register(harness.record(.confirmed, ids: ["i_2"], judgment: "j_2", until: .some(harness.clock.now().addingTimeInterval(60))))
        #expect(await eventually { harness.timers.sleepers == 2 })
        harness.timers.advance(by: .seconds(11))
        #expect(await eventually { harness.controller.notice == .expired(.dismiss) })
        if ShellText.isCompiled(table: "Undo"), let notice = harness.controller.notice {
            #expect(String(localized: notice.text) == "That can no longer be undone.")
        }
        await harness.undo()
        #expect(harness.undoCalls.map(\.judgmentID) == ["j_2"], "only the live group remained")
        #expect(!harness.manager.canUndo)
        harness.timers.advance(by: .seconds(60))
        #expect(harness.timers.sleepers == 0, "an undone judgment has no expiry")
    }

    @Test("an undo pressed after undo_until, before the timer ran, writes nothing and says so")
    func lateUndo() async throws {
        let harness = try UndoHarness()
        harness.controller.register(harness.record())
        harness.clock.advance(31)
        await harness.undo()
        #expect(harness.undoCalls.isEmpty)
        #expect(harness.controller.notice == .expired(.confirm))
        #expect(!harness.manager.canUndo && !harness.manager.canRedo)
    }

    @Test("a failed undo leaves the group on the undo stack and shows the failure")
    func failedUndo() async throws {
        let harness = try UndoHarness(stubbed: false)
        harness.controller.register(harness.record())
        await harness.undo()
        guard case .failed = harness.controller.notice else {
            Issue.record("expected a failure notice, got \(String(describing: harness.controller.notice))")
            return
        }
        #expect(harness.manager.canUndo)
        #expect(!harness.manager.canRedo)
    }

    @Test("a batch shows the toast for 3 s on the injected clock; a single judgment shows none")
    func toastLifetime() async throws {
        let harness = try UndoHarness()
        harness.controller.register(harness.record(ids: ["i_1"]))
        #expect(harness.controller.toast == nil)
        let twelve = (1 ... 12).map { "i_\($0)" }
        harness.controller.register(harness.record(.dismissed, ids: twelve, judgment: "j_12"))
        #expect(harness.controller.toast == UndoToast(verb: .dismiss, itemCount: 12))
        if ShellText.isCompiled(table: "Undo"), let toast = harness.controller.toast {
            #expect(String(localized: toast.title) == "Dismiss 12 items")
            #expect(harness.manager.undoActionName == "Dismiss 12 items")
        }
        #expect(await eventually { harness.timers.sleepers >= 1 })
        harness.timers.advance(by: .milliseconds(2900))
        #expect(harness.controller.toast != nil)
        harness.timers.advance(by: .milliseconds(200))
        #expect(await eventually { harness.controller.toast == nil })
    }

    @Test("the toast's Undo is ⌘Z: it undoes the batch and hides the toast; a later judgment replaces it")
    func toastUndo() async throws {
        let harness = try UndoHarness()
        let ids = (1 ... 4).map { "i_\($0)" }
        harness.controller.register(harness.record(.dismissed, ids: ids, judgment: "j_b"))
        harness.controller.undoFromToast()
        await harness.controller.idle()
        #expect(harness.undoCalls.map(\.judgmentID) == ["j_b"])
        #expect(harness.controller.toast == nil)
        harness.controller.register(harness.record(.dismissed, ids: ids, judgment: "j_c"))
        harness.controller.register(harness.record(ids: ["i_9"], judgment: "j_d"))
        #expect(harness.controller.toast == nil, "a newer judgment replaces the toast")
    }
}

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

/// Undo against the real PlumbClient and `plumbd -mode demo`.
@MainActor
@Suite("Undo demo", .serialized, .timeLimit(.minutes(5)), .demoDaemon)
struct UndoDemoTests {
    @Test("five judgments, then five undos restore the exact NEEDS YOU ids and order")
    func fiveThenFive() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let tell = try #require(await daemon.backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
        let clock = StepClock()
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        let model = TodayModel(repoID: tell.repoID, backend: daemon.backend, clock: clock, defaults: defaults)
        let triage = TriageController(
            model: model, backend: daemon.backend, clock: clock, pasteboard: TriagePasteboard { _ in }
        )
        let manager = UndoManager()
        manager.groupsByEvent = false
        let undo = JudgmentUndoController(records: triage.records, backend: daemon.backend, clock: clock, undoManager: manager)
        model.start()
        #expect(await eventually(30) { model.phase == .ready })
        let before = model.needsYou.map(\.itemID)
        let judgeable = model.focusOrder.filter { id in model.needsYou.first { $0.itemID == id }?.quickActions.contains(.dismiss) == true }
        let targets = Array(judgeable.suffix(5))
        try #require(targets.count == 5)
        let keys: [TriageKeyPress] = [
            TriageKeyPress("x"), TriageKeyPress("c"), TriageKeyPress(.deleteBackward),
            TriageKeyPress("e", modifiers: .option), TriageKeyPress("x"),
        ]
        for (id, key) in zip(targets, keys) {
            triage.focus(id)
            clock.advance(1)
            #expect(triage.handle(key), "\(id)")
            await triage.idle()
            #expect(await eventually { !model.needsYou.contains { $0.itemID == id } }, "\(id) leaves Today")
        }
        #expect(await eventually { manager.canUndo && undo.entries.count == 5 })
        #expect(model.needsYou.map(\.itemID) != before)
        for id in targets.reversed() {
            manager.undo()
            await undo.idle()
            #expect(undo.notice == nil)
            #expect(await eventually { model.needsYou.contains { $0.itemID == id } }, "\(id) returns")
        }
        #expect(await eventually { model.needsYou.map(\.itemID) == before }, "same ids in the same order")
        #expect(!manager.canUndo && manager.canRedo)
        model.stop()
    }
}

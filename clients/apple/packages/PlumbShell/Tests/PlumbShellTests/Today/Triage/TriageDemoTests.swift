import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization
import Testing

private extension Trait where Self == ConditionTrait {
    static var demoDaemon: Self {
        .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason))
    }
}

/// Removals seen on the `today` topic, collected off the main actor.
private final class RemovalLog: Sendable {
    private let removed = Mutex<[TodayItemRemoved]>([])

    var items: [TodayItemRemoved] { removed.withLock { $0 } }

    func follow(_ stream: AsyncThrowingStream<ShellTopicUpdate, any Error>) -> Task<Void, Never> {
        Task {
            do {
                for try await update in stream {
                    if case let .event(.todayItemRemovedV1(removal)) = update {
                        removed.withLock { $0.append(removal) }
                    }
                }
            } catch {
                return
            }
        }
    }
}

/// Triage keys against the real PlumbClient and `plumbd -mode demo`.
@MainActor
@Suite("Triage demo", .serialized, .timeLimit(.minutes(5)), .demoDaemon)
struct TriageDemoTests {
    @Test("five cards judged in a row: each leaves with today.item.removed.v1 (judged) and the done line is computed")
    func fiveInARow() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let tell = try #require(await daemon.backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
        let clock = StepClock()
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        let model = TodayModel(repoID: tell.repoID, backend: daemon.backend, clock: clock, defaults: defaults)
        let controller = TriageController(
            model: model, backend: daemon.backend, clock: clock, pasteboard: TriagePasteboard { _ in }
        )
        let log = RemovalLog()
        let follower = log.follow(daemon.backend.subscribe(.today(repoID: tell.repoID)))
        defer { follower.cancel() }
        model.start()
        #expect(await eventually(30) { model.phase == .ready })
        let start = model.progress
        let judgeable = model.focusOrder.filter { id in model.needsYou.first { $0.itemID == id }?.quickActions.contains(.dismiss) == true }
        let targets = Array(judgeable.suffix(5))
        try #require(targets.count == 5)
        let keys: [TriageKeyPress] = [
            TriageKeyPress("x"),
            TriageKeyPress("c"),
            TriageKeyPress(.deleteBackward),
            TriageKeyPress("e", modifiers: .option),
            TriageKeyPress("x")
        ]
        for (id, key) in zip(targets, keys) {
            controller.focus(id)
            clock.advance(6)
            #expect(controller.handle(key), "\(id)")
            await controller.idle()
            #expect(controller.notice == nil)
            #expect(await eventually { !model.needsYou.contains { $0.itemID == id } }, "\(id) leaves Today")
        }
        #expect(await eventually { Set(log.items.map(\.itemID)).isSuperset(of: targets) })
        #expect(log.items.filter { targets.contains($0.itemID) }.allSatisfy { $0.reason == .judged })
        #expect(controller.judgedCount == 5)
        #expect(controller.elapsedSeconds == 24, "from the first judgment to the fifth, 6 s apart")
        #expect(await eventually { model.progress <= start - 5 }, "⌥E may also suppress other findings of that document")
        #expect(controller.doneLine != nil)
        if ShellText.isCompiled(table: "Triage"), let line = controller.doneLine {
            #expect(String(localized: line) == "All done. 5 judged in 24 seconds.")
        }
        model.stop()
    }
}

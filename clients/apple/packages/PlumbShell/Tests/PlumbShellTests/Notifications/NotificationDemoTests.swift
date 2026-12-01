import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

@MainActor
@Suite("Notification delivery demo", .serialized, .timeLimit(.minutes(5)), .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason)))
struct NotificationDemoTests {
    @Test("the first daily summary arrives within the first timer steps and is delivered once")
    func firstSummary() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .every(.milliseconds(50)))
        defer { Task { await daemon.stop() } }
        let sink = RecordingSink()
        let delivery = NotificationDelivery(
            backend: daemon.backend,
            sink: sink,
            authorizing: StubAuthorizer(.granted),
            defaults: uniqueDefaults(),
            clock: MovableClock(Date())
        )
        delivery.start()
        defer { delivery.stop() }

        func summaries() -> [NotificationPosted] {
            sink.delivered.filter { $0.category == .dailySummary }
        }
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while summaries().isEmpty, clock.now < deadline {
            try await Task.sleep(for: .milliseconds(20))
        }
        let first = try #require(summaries().first, "a daily summary reaches the sink")
        // Let more steps and a reconnect-free stretch go by: it is not delivered again.
        try await Task.sleep(for: .seconds(1))
        #expect(summaries().filter { $0.notificationID == first.notificationID }.count == 1)
        let ids = sink.delivered.map(\.notificationID)
        #expect(ids.count == Set(ids).count)
    }
}

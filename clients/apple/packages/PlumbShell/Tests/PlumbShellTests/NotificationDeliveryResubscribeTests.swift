import Foundation
import PlumbClient
@testable import PlumbShell
import Synchronization
import Testing

@MainActor
@Suite("NotificationDelivery resubscribe")
struct NotificationDeliveryResubscribeTests {
    private let t0 = Date(timeIntervalSince1970: 1_800_000_000)
    struct Unavailable: Error {}

    @Test("a dropped or unavailable topic is subscribed again with growing, capped waits; nothing shows twice")
    func resubscribes() async {
        let sink = RecordingSink()
        let waits = Mutex<[TimeInterval]>([])
        let attempts = Mutex(0)
        let n = makeNotification("n_1", at: t0)
        let holder = Mutex<Task<Void, Never>?>(nil)
        let delivery = NotificationDelivery(
            backend: nil, sink: sink, authorizing: StubAuthorizer(.granted), defaults: uniqueDefaults(), clock: MovableClock(t0),
            sleep: { wait in
                let count = waits.withLock { $0.append(wait); return $0.count }
                if count >= 9 { holder.withLock { $0 }?.cancel() }
            }
        )
        let task = Task { @MainActor in
            await delivery.run {
                let attempt = attempts.withLock { $0 += 1; return $0 }
                // The first attempt works for a while (one snapshot), then the connection drops; the others fail at once.
                return attempt == 1 ? scriptedStream([snapshot([n])], thenThrow: Unavailable()) : scriptedStream([], thenThrow: Unavailable())
            }
        }
        holder.withLock { $0 = task }
        await task.value
        #expect(waits.withLock { $0 } == [1, 2, 4, 8, 16, 32, 60, 60, 60])
        #expect(attempts.withLock { $0 } == 9)
        #expect(sink.delivered == [n])
    }

    @Test("the same notification replayed after a reconnect is not shown again")
    func replayAfterReconnect() async {
        let sink = RecordingSink()
        let delivery = NotificationDelivery(
            backend: nil, sink: sink, authorizing: StubAuthorizer(.granted), defaults: uniqueDefaults(), clock: MovableClock(t0)
        )
        let n = makeNotification("n_1", at: t0)
        let m = makeNotification("n_2", at: t0 + 5)
        await delivery.consume(scriptedStream([snapshot([n])], thenThrow: Unavailable()))
        await delivery.consume(scriptedStream([.reset(.overflow), snapshot([n, m])]))
        #expect(sink.delivered == [n, m])
    }
}

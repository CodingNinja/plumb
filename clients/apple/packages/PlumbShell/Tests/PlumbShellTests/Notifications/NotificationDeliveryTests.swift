import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

@MainActor
@Suite("NotificationDelivery")
struct NotificationDeliveryTests {
    private let t0 = Date(timeIntervalSince1970: 1_800_000_000)

    private func make(
        status: NotificationAuthorization = .granted,
        defaults: UserDefaults = uniqueDefaults(),
        clock: MovableClock? = nil
    ) -> (NotificationDelivery, RecordingSink, StubAuthorizer, MovableClock) {
        let sink = RecordingSink()
        let auth = StubAuthorizer(status)
        let clock = clock ?? MovableClock(t0)
        let delivery = NotificationDelivery(backend: nil, sink: sink, authorizing: auth, defaults: defaults, clock: clock)
        return (delivery, sink, auth, clock)
    }

    @Test("an event is delivered once; the same event again and a snapshot that lists it deliver nothing")
    func exactlyOnce() async {
        let (delivery, sink, _, _) = make()
        let n = makeNotification("n_1", at: t0)
        await delivery.handle(posted(n))
        await delivery.handle(posted(n))
        await delivery.handle(.reset(.overflow))
        await delivery.handle(snapshot([n]))
        #expect(sink.delivered == [n])
        #expect(delivery.deliveredCount == 1)
    }

    @Test("a snapshot delivers the ones not seen yet, oldest first, text verbatim")
    func snapshotDelivers() async {
        let (delivery, sink, _, _) = make()
        let a = makeNotification("n_a", at: t0)
        let b = makeNotification("n_b", title: "Plumb · daily summary", repoID: nil, url: "plumb://today", at: t0 + 60)
        await delivery.handle(snapshot([a]))
        await delivery.handle(snapshot([a, b]))
        #expect(sink.delivered.map(\.notificationID) == ["n_a", "n_b"])
        #expect(sink.delivered[1].title == "Plumb · daily summary")
        #expect(sink.delivered[1].body == "body of n_b")
    }

    @Test("the dedupe survives a restart: a new delivery over the same defaults delivers nothing")
    func persisted() async {
        let defaults = uniqueDefaults()
        let n = makeNotification("n_1", at: t0)
        let first = make(defaults: defaults)
        await first.0.handle(snapshot([n]))
        let second = make(defaults: defaults)
        await second.0.handle(snapshot([n]))
        #expect(first.1.delivered.count == 1)
        #expect(second.1.delivered.isEmpty)
    }

    @Test("ids older than 8 days by posted_at are forgotten")
    func prunes() async {
        let defaults = uniqueDefaults()
        let clock = MovableClock(t0)
        let old = makeNotification("n_old", at: t0)
        let (delivery, sink, _, _) = make(defaults: defaults, clock: clock)
        await delivery.handle(posted(old))
        clock.set(t0 + 7 * 24 * 3600)
        await delivery.handle(posted(makeNotification("n_new", at: t0 + 7 * 24 * 3600)))
        let stored = defaults.dictionary(forKey: NotificationDelivery.defaultsKey) as? [String: Double]
        #expect(stored?.keys.sorted() == ["n_new", "n_old"], "7 days: both kept")
        clock.set(t0 + 8 * 24 * 3600 + 1)
        await delivery.handle(posted(makeNotification("n_newer", at: t0 + 8 * 24 * 3600)))
        let pruned = defaults.dictionary(forKey: NotificationDelivery.defaultsKey) as? [String: Double]
        #expect(pruned?.keys.sorted() == ["n_new", "n_newer"])
        #expect(sink.delivered.count == 3)
    }

    @Test("while permission is not granted nothing is delivered, and granting later releases nothing old")
    func permissionGate() async {
        for status in [NotificationAuthorization.notDetermined, .denied] {
            let (delivery, sink, auth, _) = make(status: status)
            await delivery.handle(posted(makeNotification("n_1", at: t0)))
            #expect(sink.delivered.isEmpty)
            #expect(delivery.droppedCount == 1)
            auth.status = .granted
            await delivery.handle(snapshot([makeNotification("n_1", at: t0)]))
            #expect(sink.delivered.isEmpty, "the dropped one is not released by a later grant")
            await delivery.handle(posted(makeNotification("n_2", at: t0 + 1)))
            #expect(sink.delivered.map(\.notificationID) == ["n_2"])
        }
    }

    @Test("a sink that refuses does not break later deliveries and the item is retried on its next arrival")
    func sinkFailure() async {
        let (delivery, sink, _, _) = make()
        sink.failing = true
        await delivery.handle(posted(makeNotification("n_1", at: t0)))
        sink.failing = false
        await delivery.handle(posted(makeNotification("n_1", at: t0)))
        await delivery.handle(posted(makeNotification("n_2", at: t0)))
        #expect(sink.delivered.map(\.notificationID) == ["n_1", "n_2"])
    }

    @Test("an empty snapshot and a reset deliver nothing")
    func ignoresOthers() async {
        let (delivery, sink, _, _) = make()
        await delivery.handle(snapshot([]))
        await delivery.handle(.reset(.cursorExpired))
        #expect(sink.delivered.isEmpty)
    }

    @Test("consume handles a stream to its end")
    func consumes() async {
        let (delivery, sink, _, _) = make()
        let n = makeNotification("n_1", at: t0)
        let stream = AsyncThrowingStream<ShellTopicUpdate, any Error> { continuation in
            continuation.yield(snapshot([n]))
            continuation.yield(posted(n))
            continuation.yield(posted(makeNotification("n_2", at: t0 + 5)))
            continuation.finish()
        }
        await delivery.consume(stream)
        #expect(sink.delivered.map(\.notificationID) == ["n_1", "n_2"])
    }
}

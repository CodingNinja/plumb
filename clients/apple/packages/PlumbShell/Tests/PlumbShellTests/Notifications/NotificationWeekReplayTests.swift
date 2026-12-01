import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

/// The week of notifications the demo daemon posts (fixtures-demo/events/shell/notifications/week.jsonl, format in
/// decisions/m7a-02-week-export.md), replayed on a fixture clock through a fake subscription: a snapshot per day,
/// each post as an event, and a simulated reconnect that replays the day's snapshot. Every assertion is on what
/// the sink was asked to show.
private struct Week {
    struct Quiet: Decodable {
        var repoID: String
        var until: Date
        private enum CodingKeys: String, CodingKey {
            case repoID = "repo_id"
            case until
        }
    }

    struct Header: Decodable {
        var asOf: Date
        var quietStart: [Quiet]
        private enum CodingKeys: String, CodingKey {
            case asOf = "as_of"
            case quietStart = "quiet_start"
        }
    }

    var header: Header
    var notifications: [NotificationPosted]

    init(fixtures: DemoFixtures) throws {
        let data = try fixtures.data("events/shell/notifications/week.jsonl")
        let decoder = PlumbCoding.makeDecoder()
        var lines = data.split(separator: UInt8(ascii: "\n")).map { Data($0) }
        header = try decoder.decode(Header.self, from: lines.removeFirst())
        var list: [NotificationPosted] = []
        for line in lines {
            guard let object = try JSONSerialization.jsonObject(with: line) as? [String: Any], object["notification_id"] != nil else { continue }
            list.append(try decoder.decode(NotificationPosted.self, from: line))
        }
        notifications = list.sorted { $0.postedAt < $1.postedAt }
    }
}

private let utc: Calendar = {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = TimeZone(secondsFromGMT: 0) ?? .gmt
    return calendar
}()

private func day(_ date: Date) -> Date {
    utc.startOfDay(for: date)
}

@MainActor
@Suite("Notification week replay")
struct NotificationWeekReplayTests {
    private struct Replay {
        var delivered: [NotificationPosted]
        var posted: [NotificationPosted]
        var week: Week
    }

    private func replay(defaults: UserDefaults = uniqueDefaults()) async throws -> Replay {
        let week = try Week(fixtures: DemoFixtures.locate())
        let clock = MovableClock(week.header.asOf)
        let sink = RecordingSink()
        let delivery = NotificationDelivery(
            backend: nil, sink: sink, authorizing: StubAuthorizer(.granted), defaults: defaults, clock: clock
        )
        var today: [NotificationPosted] = []
        var currentDay: Date?
        func reconnect() async {
            await delivery.handle(.reset(.cursorExpired))
            await delivery.handle(snapshot(today))
        }
        for (index, notification) in week.notifications.enumerated() {
            let notificationDay = day(notification.postedAt)
            if notificationDay != currentDay {
                if currentDay != nil {
                    await reconnect()
                }
                currentDay = notificationDay
                today = []
                clock.set(max(notificationDay, week.header.asOf))
                await delivery.handle(snapshot([]))
            }
            clock.set(max(notification.postedAt, clock.now()))
            today.append(notification)
            await delivery.handle(posted(notification))
            if index.isMultiple(of: 5) {
                await delivery.handle(posted(notification))
            }
        }
        await reconnect()
        return Replay(delivered: sink.delivered, posted: week.notifications, week: week)
    }

    @Test("the week is seven days of notifications of every kind")
    func weekShape() throws {
        let week = try Week(fixtures: DemoFixtures.locate())
        #expect(week.notifications.count > 20)
        #expect(Set(week.notifications.map(\.category)).isSuperset(of: [.dailySummary, .sourceOfTruthBroken, .sessionDocDebt, .dejaVu]))
        #expect(!week.header.quietStart.isEmpty)
    }

    @Test("what is delivered is exactly what was posted, once each")
    func deliveredEqualsPosted() async throws {
        let result = try await replay()
        let ids = result.delivered.map(\.notificationID)
        #expect(ids.count == Set(ids).count, "zero duplicates")
        #expect(Set(ids) == Set(result.posted.map(\.notificationID)))
        #expect(result.delivered.count == result.posted.count)
        #expect(result.delivered == result.posted, "verbatim and in posted order")
    }

    @Test("the caps hold in what the user sees")
    func caps() async throws {
        let delivered = try await replay().delivered
        let realTime = delivered.filter { $0.category != .dailySummary }

        for (key, list) in Dictionary(grouping: realTime, by: { "\($0.repoID ?? "-") \(day($0.postedAt))" }) {
            #expect(list.count <= 2, "per repo per day: \(key)")
        }
        for (key, list) in Dictionary(grouping: realTime, by: { day($0.postedAt) }) {
            #expect(list.count <= 4, "overall per day: \(key)")
        }
        for (key, list) in Dictionary(grouping: delivered.filter { $0.category == .dailySummary }, by: { day($0.postedAt) }) {
            #expect(list.count <= 1, "one daily summary per day: \(key)")
        }
        for (key, list) in Dictionary(grouping: realTime, by: { "\($0.repoID ?? "-") \($0.title)" }) {
            let times = list.map(\.postedAt).sorted()
            for pair in zip(times, times.dropFirst()) {
                #expect(pair.1.timeIntervalSince(pair.0) >= 3600, "one per rule per repo per hour: \(key)")
            }
        }
    }

    @Test("interruption: only a broken source of truth is active; nothing is time-sensitive")
    func interruption() async throws {
        let delivered = try await replay().delivered
        for notification in delivered {
            #expect(["passive", "active"].contains(notification.interruption.rawValue))
            #expect((notification.interruption == .active) == (notification.category == .sourceOfTruthBroken), "\(notification.notificationID)")
            #expect(NotificationPresentation(notification, canOpenInEditor: true).level == (notification.category == .sourceOfTruthBroken ? .active : .passive))
        }
        #expect(delivered.contains { $0.interruption == .active })
    }

    @Test("a repository in its quiet start only gets category 1")
    func quietStart() async throws {
        let result = try await replay()
        var checked = 0
        for quiet in result.week.header.quietStart {
            for notification in result.delivered where notification.repoID == quiet.repoID && notification.postedAt < quiet.until {
                #expect(notification.category == .sourceOfTruthBroken, "\(notification.notificationID) in \(quiet.repoID)")
                checked += 1
            }
        }
        #expect(checked > 0, "the week does contain a quiet-start repository's notification")
    }

    @Test("a relaunch at the end of the week delivers nothing again")
    func relaunch() async throws {
        let defaults = uniqueDefaults()
        let first = try await replay(defaults: defaults)
        #expect(!first.delivered.isEmpty)
        let last = try #require(first.posted.last)
        let lastDay = first.posted.filter { day($0.postedAt) == day(last.postedAt) }
        let sink = RecordingSink()
        let relaunched = NotificationDelivery(
            backend: nil, sink: sink, authorizing: StubAuthorizer(.granted), defaults: defaults, clock: MovableClock(last.postedAt)
        )
        await relaunched.handle(snapshot(lastDay))
        #expect(sink.delivered.isEmpty)
    }
}

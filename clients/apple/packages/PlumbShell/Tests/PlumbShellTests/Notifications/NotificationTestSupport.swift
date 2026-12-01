import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import Synchronization

/// A clock the test moves.
final class MovableClock: PlumbClock, Sendable {
    private let value: Mutex<Date>
    init(_ start: Date) {
        value = Mutex(start)
    }

    func now() -> Date {
        value.withLock { $0 }
    }

    func set(_ date: Date) {
        value.withLock { $0 = date }
    }
}

@MainActor
final class RecordingSink: NotificationSink {
    private(set) var delivered: [NotificationPosted] = []
    var failing = false

    struct Refused: Error {}

    func deliver(_ notification: NotificationPosted) async throws {
        if failing { throw Refused() }
        delivered.append(notification)
    }
}

@MainActor
final class StubAuthorizer: NotificationAuthorizing {
    var status: NotificationAuthorization
    private(set) var requests = 0
    var grantsOnRequest = true

    init(_ status: NotificationAuthorization) {
        self.status = status
    }

    func authorization() async -> NotificationAuthorization {
        status
    }

    func requestAuthorization() async -> Bool {
        requests += 1
        status = grantsOnRequest ? .granted : .denied
        return grantsOnRequest
    }
}

func uniqueDefaults() -> UserDefaults {
    UserDefaults(suiteName: "plumb.notifications.test.\(UUID().uuidString)") ?? .standard
}

func makeNotification(
    _ id: String,
    category: NotificationCategory = .sessionDocDebt,
    interruption: Interruption = .passive,
    title: String = "telltale · title",
    repoID: String? = "r_1",
    url: String = "plumb://repo/r_1/today",
    docUID: String? = nil,
    at postedAt: Date = Date(timeIntervalSince1970: 1_800_000_000)
) -> NotificationPosted {
    NotificationPosted(
        notificationID: id,
        category: category,
        interruption: interruption,
        title: title,
        body: "body of \(id)",
        target: DeepLink(url: url, repoID: repoID, docUID: docUID),
        repoID: repoID,
        postedAt: postedAt
    )
}

func snapshot(_ list: [NotificationPosted]) -> ShellTopicUpdate {
    .snapshot(.notifications(NotificationsSnapshot(today: list)))
}

func posted(_ notification: NotificationPosted) -> ShellTopicUpdate {
    .event(.notificationPostedV1(notification))
}

/// Records what the notification flow writes to the daemon's settings.
@MainActor
final class RecordingSettings: NotificationSettingsWriting {
    private(set) var enabled: [Bool] = []
    private(set) var muted: [String] = []
    var failing = false

    struct Refused: Error {}

    func setNotificationsEnabled(_ enabled: Bool) async throws {
        if failing { throw Refused() }
        self.enabled.append(enabled)
    }

    func muteRepository(_ repoID: String) async throws {
        if failing { throw Refused() }
        muted.append(repoID)
    }
}

/// A subscription that yields `updates`, then ends the way a dropped connection or an unavailable topic does.
func scriptedStream(_ updates: [ShellTopicUpdate], thenThrow error: (any Error)? = nil) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
    AsyncThrowingStream { continuation in
        for update in updates { continuation.yield(update) }
        if let error { continuation.finish(throwing: error) } else { continuation.finish() }
    }
}

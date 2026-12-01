import Foundation
import Observation
import os
import PlumbClient
import PlumbCore

/// Delivers each `NotificationPosted` the daemon decides to post, exactly once (APP_DESIGN 4.12, AM1 §12 S49).
///
/// The daemon owns the policy (caps, quiet start, interruption level, text); this class never creates, merges,
/// rewrites or re-caps a notification. It only
/// - drops one it already delivered (the topic snapshot's `today` list and every resume replay repeat old ones), by
///   `notification_id`, remembered in the injected defaults and pruned after 8 days by `posted_at`;
/// - drops delivery while the system permission is not granted (Today still holds the items). A dropped one is
///   remembered too, so granting later does not release a burst of old notifications.
@Observable @MainActor
public final class NotificationDelivery {
    /// How long a delivered id is remembered, by `posted_at`.
    public static let retention: TimeInterval = 8 * 24 * 3600
    static let defaultsKey = "plumb.notifications.delivered"

    /// Notifications handed to the sink since launch.
    public private(set) var deliveredCount = 0
    /// Notifications dropped because the permission was not granted.
    public private(set) var droppedCount = 0

    @ObservationIgnored private let backend: (any ShellBackend)?
    @ObservationIgnored private let sink: any NotificationSink
    @ObservationIgnored private let authorizing: any NotificationAuthorizing
    @ObservationIgnored private let defaults: UserDefaults
    @ObservationIgnored private let clock: any PlumbClock
    @ObservationIgnored private let sleep: @Sendable (TimeInterval) async -> Void
    @ObservationIgnored private var task: Task<Void, Never>?
    private static let log = Logger(subsystem: "app.plumb.shell", category: "notifications")

    /// Waits before the next subscribe attempt: 1 s, doubling to a minute (reset by any update that arrives).
    public static let backoff: [TimeInterval] = [1, 2, 4, 8, 16, 32, 60]

    /// - Parameters:
    ///   - backend: nil in tests that feed updates to `consume(_:)` themselves.
    ///   - sleep: how the retry wait passes; tests pass one that returns at once.
    public init(
        backend: (any ShellBackend)?,
        sink: any NotificationSink,
        authorizing: any NotificationAuthorizing,
        defaults: UserDefaults,
        clock: any PlumbClock,
        sleep: @escaping @Sendable (TimeInterval) async -> Void = { try? await Task.sleep(for: .seconds($0)) }
    ) {
        self.sleep = sleep
        self.backend = backend
        self.sink = sink
        self.authorizing = authorizing
        self.defaults = defaults
        self.clock = clock
    }

    isolated deinit {
        task?.cancel()
    }

    /// Subscribes `notifications`. Calling it again restarts the subscription.
    public func start() {
        stop()
        guard let backend else { return }
        task = Task { [weak self] in
            await self?.run { backend.subscribe(.notifications) }
        }
    }

    public func stop() {
        task?.cancel()
        task = nil
    }

    /// Keeps a subscription alive until cancelled. When the topic is unavailable or the connection drops (the stream
    /// throws or finishes) it waits (capped backoff, so a dead service is not hammered) and subscribes again; the new
    /// snapshot is deduplicated by `notification_id`, so nothing is shown twice. Attempts are logged, one line each.
    public func run(subscribe: () -> some AsyncSequence<ShellTopicUpdate, any Error>) async {
        var attempt = 0
        while !Task.isCancelled {
            if await consume(subscribe()) { attempt = 0 }
            if Task.isCancelled { return }
            let wait = Self.backoff[min(attempt, Self.backoff.count - 1)]
            attempt += 1
            Self.log.info("notifications subscription ended; trying again in \(wait, privacy: .public) s")
            await sleep(wait)
        }
    }

    /// Handles one subscription to its end, one update at a time. True when at least one update arrived (the
    /// connection worked, so the next retry starts from the shortest wait).
    @discardableResult
    public func consume(_ updates: some AsyncSequence<ShellTopicUpdate, any Error>) async -> Bool {
        var received = false
        do {
            for try await update in updates {
                received = true
                await handle(update)
            }
        } catch {
            Self.log.error("notifications subscription ended: \(String(describing: error), privacy: .public)")
        }
        return received
    }

    /// A snapshot lists everything posted today (oldest first); an event is one new post. A reset keeps what was
    /// delivered and waits for the snapshot that follows it.
    public func handle(_ update: ShellTopicUpdate) async {
        switch update {
        case let .snapshot(snapshot):
            if case let .notifications(value) = snapshot {
                for notification in value.today {
                    await deliverOnce(notification)
                }
            }
        case let .event(data):
            if case let .notificationPostedV1(notification) = data {
                await deliverOnce(notification)
            }
        case .reset:
            break
        }
    }

    private func deliverOnce(_ notification: NotificationPosted) async {
        var seen = loadSeen()
        let now = clock.now()
        seen = seen.filter { now.timeIntervalSince1970 - $0.value <= Self.retention }
        guard seen[notification.notificationID] == nil else {
            save(seen)
            return
        }
        // Remembered before the system is asked: a crash or a replay never delivers one twice.
        seen[notification.notificationID] = notification.postedAt.timeIntervalSince1970
        save(seen)
        guard await authorizing.authorization() == .granted else {
            droppedCount += 1
            return
        }
        do {
            try await sink.deliver(notification)
            deliveredCount += 1
        } catch {
            // Nothing was shown, so forget the id: the next replay or snapshot retries it.
            var current = loadSeen()
            current[notification.notificationID] = nil
            save(current)
            Self.log.error("notification not shown: \(String(describing: error), privacy: .public)")
        }
    }

    private func loadSeen() -> [String: TimeInterval] {
        defaults.dictionary(forKey: Self.defaultsKey) as? [String: TimeInterval] ?? [:]
    }

    private func save(_ seen: [String: TimeInterval]) {
        defaults.set(seen, forKey: Self.defaultsKey)
    }
}

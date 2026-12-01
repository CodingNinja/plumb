import Foundation
import Observation
import os
import PlumbCore

/// The in-app offer to turn notifications on (APP_DESIGN 4.12): never at launch; from day 2 after first use, Today
/// shows "Want a daily summary at 9:00?" and only an accepted offer asks the system (`[.alert, .sound]`). The 9:00
/// time is the daemon's default; choosing another is Settings (M7c). A dismissal is remembered.
@Observable @MainActor
public final class NotificationPermissionOffer {
    public enum State: Hashable, Sendable {
        /// Not shown: too early, dismissed, or the system already answered.
        case hidden
        /// Today shows the offer.
        case offered
    }

    private static let log = Logger(subsystem: "app.plumb.shell", category: "notifications")
    static let firstUseKey = "plumb.notifications.firstUse"
    static let dismissedKey = "plumb.notifications.offerDismissed"

    public private(set) var state: State = .hidden

    @ObservationIgnored private let authorizing: any NotificationAuthorizing
    @ObservationIgnored private let defaults: UserDefaults
    @ObservationIgnored private let clock: any PlumbClock
    @ObservationIgnored private let calendar: Calendar
    @ObservationIgnored private let settings: (any NotificationSettingsWriting)?

    /// - Parameter settings: where accepting turns notifications on in the daemon (`notifications.enabled`); nil
    ///   where there is no daemon behind the window.
    public init(
        authorizing: any NotificationAuthorizing,
        defaults: UserDefaults,
        clock: any PlumbClock,
        calendar: Calendar = .current,
        settings: (any NotificationSettingsWriting)? = nil
    ) {
        self.settings = settings
        self.authorizing = authorizing
        self.defaults = defaults
        self.clock = clock
        self.calendar = calendar
    }

    /// The offer's words (`Resources/Notifications.xcstrings`); the view is m7a2-04's.
    public static var title: LocalizedStringResource {
        ShellText.resource("notifications.offer.title", table: ShellText.notificationsTable)
    }

    public static var acceptTitle: LocalizedStringResource {
        ShellText.resource("notifications.offer.accept", table: ShellText.notificationsTable)
    }

    public static var dismissTitle: LocalizedStringResource {
        ShellText.resource("notifications.offer.dismiss", table: ShellText.notificationsTable)
    }

    /// The first day the app was used, stored once.
    public var firstUse: Date? {
        defaults.object(forKey: Self.firstUseKey) as? Date
    }

    /// Records the first use if there is none, then recomputes the state. Call at launch and when Today appears.
    public func refresh() async {
        let now = clock.now()
        if firstUse == nil {
            defaults.set(now, forKey: Self.firstUseKey)
        }
        guard let firstUse, !defaults.bool(forKey: Self.dismissedKey), isDayTwo(firstUse: firstUse, now: now) else {
            state = .hidden
            return
        }
        state = await authorizing.authorization() == .notDetermined ? .offered : .hidden
    }

    /// The user accepted: turns notifications on in the daemon (it is off until now) and asks the system. Returns
    /// whether the system granted it.
    @discardableResult
    public func accept() async -> Bool {
        state = .hidden
        do {
            try await settings?.setNotificationsEnabled(true)
        } catch {
            Self.log.error("could not turn notifications on: \(String(describing: error), privacy: .public)")
        }
        return await authorizing.requestAuthorization()
    }

    /// The user said not now; the offer does not come back.
    public func dismiss() {
        defaults.set(true, forKey: Self.dismissedKey)
        state = .hidden
    }

    private func isDayTwo(firstUse: Date, now: Date) -> Bool {
        let days = calendar.dateComponents([.day], from: calendar.startOfDay(for: firstUse), to: calendar.startOfDay(for: now)).day ?? 0
        return days >= 1
    }
}

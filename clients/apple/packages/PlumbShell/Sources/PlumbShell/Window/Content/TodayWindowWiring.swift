import Foundation
import Observation
import PlumbCore
import SwiftUI
import UserNotifications

extension TodayNavigation {
    /// Today's navigation asks, answered by the window. Review now names a repository's held findings: when the
    /// window shows another repository (or All repositories, where Findings is unavailable) it switches to that
    /// repository first, then shows the destination. Findings is a scaffold until M7b, so the filter has no list yet.
    @MainActor
    static func window(_ window: WindowModel) -> TodayNavigation {
        TodayNavigation(
            show: { destination in
                if case let .findings(.some(.heldByQuietStart(repoID))) = destination, window.repo.repoID != repoID {
                    window.select(.repo(id: repoID))
                }
                window.show(destination)
            },
            selectRepo: { repoID in window.select(repoID.map { .repo(id: $0) } ?? .all) }
        )
    }
}

/// What the window's inspector shows for Today: the focused item's card data, pushed by `TodayDestination`.
@Observable @MainActor
final class TodayInspectorFeed {
    private(set) var card: TodayCardData?
    private(set) var extras = TodayCardExtras.none

    func update(from detail: TodayDetailData) {
        if case let .card(card, extras) = detail {
            self.card = card
            self.extras = extras
        } else {
            card = nil
            extras = .none
        }
    }
}

/// The window's inspector column for Today.
struct TodayInspectorHost: View {
    let feed: TodayInspectorFeed

    var body: some View {
        ScrollView { TodayInspectorContent(card: feed.card, extras: feed.extras).padding() }
    }
}

/// The permission side of the system's notification center for the window's offer. It does not take over the
/// notification center's delegate (the app's `UserNotificationsSink` owns that) and touches the center only when
/// asked, so building it needs no app bundle.
@MainActor
final class SystemNotificationAuthorizing: NotificationAuthorizing {
    func authorization() async -> NotificationAuthorization {
        switch await UNUserNotificationCenter.current().notificationSettings().authorizationStatus {
        case .authorized, .provisional, .ephemeral: .granted
        case .denied: .denied
        case .notDetermined: .notDetermined
        @unknown default: .denied
        }
    }

    func requestAuthorization() async -> Bool {
        (try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound])) ?? false
    }
}

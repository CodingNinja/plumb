import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

@MainActor
@Suite("NotificationMute")
struct NotificationMuteTests {
    @Test("the mute action has its own identifier and plain words")
    func actionExists() {
        #expect(NotificationPresentation.Action.muteRepository.rawValue == "plumb.notification.mute-repository")
        #expect(String(localized: ShellText.resource("notifications.action.muteRepository", table: ShellText.notificationsTable)) == "Mute This Repository")
    }

    @Test("the change written for a mute is the repo-scope bool notifications.muted = true")
    func muteChange() {
        let change = BackendNotificationSettings.change(BackendNotificationSettings.mutedKey, true)
        #expect(change.key == "notifications.muted")
        #expect(change.value?.kind == .bool)
        #expect(change.value?.bool == true)
        #expect(BackendNotificationSettings.change(BackendNotificationSettings.enabledKey, true).key == "notifications.enabled")
    }
}

@MainActor
@Suite("NotificationMute demo", .serialized, .timeLimit(.minutes(5)), .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason)))
struct NotificationMuteDemoTests {
    @Test("accepting sets notifications.enabled and muting sets notifications.muted for that repository only")
    func writesReachTheDaemon() async throws {
        let daemon = try await ShellDemoDaemon.start()
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend
        let repos = try await backend.reposList(ReposListParams()).repos
        let tell = try #require(repos.first { $0.name == "telltale" })
        let other = try #require(repos.first { $0.repoID != tell.repoID })
        let writer = BackendNotificationSettings(backend: backend)

        func value(_ key: String, scope: SettingScope, repoID: String? = nil) async throws -> Bool? {
            try await backend.settingsGet(SettingsGetParams(scope: scope, repoID: repoID)).values.first { $0.key == key }?.value.bool
        }
        let offer = NotificationPermissionOffer(authorizing: StubAuthorizer(.notDetermined), defaults: uniqueDefaults(), clock: MovableClock(Date()), settings: writer)
        await offer.accept()
        #expect(try await value("notifications.enabled", scope: .service) == true)

        let otherBefore = try await value("notifications.muted", scope: .repo, repoID: other.repoID)
        try await writer.muteRepository(tell.repoID)
        #expect(try await value("notifications.muted", scope: .repo, repoID: tell.repoID) == true)
        #expect(try await value("notifications.muted", scope: .repo, repoID: other.repoID) == otherBefore)
    }
}

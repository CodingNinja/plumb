import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private extension Trait where Self == ConditionTrait {
    static var demoDaemon: Self {
        .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason))
    }
}

@MainActor
private final class FakeAuthorizing: NotificationAuthorizing {
    var state: NotificationAuthorization
    let answer: Bool
    private(set) var asked = 0
    init(_ state: NotificationAuthorization, answer: Bool = true) { self.state = state; self.answer = answer }
    func authorization() async -> NotificationAuthorization { state }
    func requestAuthorization() async -> Bool {
        asked += 1
        if answer { state = .granted } else { state = .denied }
        return answer
    }
}

/// The Notifications pane's model through the real PlumbClient against `plumbd -mode demo`: each control writes its
/// `notifications.*` key with `settings.update`, and the macOS permission decides which master control shows.
@MainActor
@Suite("NotificationsSettings (demo daemon)", .serialized, .timeLimit(.minutes(5)), .demoDaemon)
struct NotificationsSettingsTests {
    private func make(_ daemon: ShellDemoDaemon, _ auth: FakeAuthorizing, opened: @escaping @MainActor () -> Void = {}) async -> NotificationsSettingsModel {
        let model = NotificationsSettingsModel(backend: daemon.backend, authorizing: auth, openSettings: opened)
        await model.readAll()
        return model
    }

    private func service(_ daemon: ShellDemoDaemon) async throws -> [SettingValue] {
        try await daemon.backend.settingsGet(SettingsGetParams(scope: .service)).values
    }

    @Test("with permission, every control writes its settings key and the daemon reads it back")
    func togglesWriteKeys() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let model = await make(daemon, FakeAuthorizing(.granted))
        #expect(model.phase == .ready)
        #expect(model.enabled == false, "off until the person turns it on")
        #expect(model.summaryMinutes == 9 * 60)
        #expect(model.masterControl == .toggle)

        model.setEnabled(true)
        model.setSummaryMinutes(7 * 60 + 30)
        model.setOnlyIfChanged(false)
        model.setAlert(.dejaVu, on: false)
        let repo = try #require(model.repos.first)
        model.setMuted(repo.id, muted: true)
        await model.settled()
        #expect(model.problem == nil)

        let values = try await service(daemon)
        func value(_ key: String) -> SettingData? { values.first { $0.key == key }?.value }
        func flag(_ key: String) -> Bool? { value(key).map(NotificationsSettingsModel.flag) }
        #expect(value(NotificationsSettingsModel.enabledKey)?.bool == true)
        #expect(value(NotificationsSettingsModel.summaryTimeKey)?.string == "07:30")
        #expect(flag(NotificationsSettingsModel.onlyIfChangedKey) == false)
        #expect(flag(NotificationsSettingsModel.alertDejaVuKey) == false)
        #expect(value(NotificationsSettingsModel.alertSourceOfTruthKey)?.bool == true)
        let repoValues = try await daemon.backend.settingsGet(SettingsGetParams(scope: .repo, repoID: repo.id)).values
        #expect(repoValues.first { $0.key == NotificationsSettingsModel.mutedKey }?.value.bool == true)

        let again = await make(daemon, FakeAuthorizing(.granted))
        #expect(again.enabled && again.summaryMinutes == 450 && !again.onlyIfChanged && again.alerts[.dejaVu] == false)
        #expect(again.repos.first { $0.id == repo.id }?.muted == true)
    }

    @Test("not asked yet: the button asks macOS, and a yes turns notifications on")
    func notAskedThenAllowed() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let auth = FakeAuthorizing(.notDetermined, answer: true)
        let model = await make(daemon, auth)
        #expect(model.masterControl == .turnOn)
        model.masterAction()
        await model.settled()
        #expect(auth.asked == 1)
        #expect(model.permission == .granted && model.enabled && model.isDelivering)
        #expect(try await service(daemon).first { $0.key == NotificationsSettingsModel.enabledKey }?.value.bool == true)
    }

    @Test("not asked yet: a no from macOS leaves the setting off and shows Open System Settings")
    func notAskedThenRefused() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let auth = FakeAuthorizing(.notDetermined, answer: false)
        let model = await make(daemon, auth)
        model.masterAction()
        await model.settled()
        #expect(model.enabled == false && model.masterControl == .openSystemSettings)
        #expect(try await service(daemon).first { $0.key == NotificationsSettingsModel.enabledKey }?.value.bool != true)
    }

    @Test("denied in macOS: no switch, the button opens System Settings, and the setting is never written")
    func denied() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        var opened = 0
        let auth = FakeAuthorizing(.denied)
        let model = await make(daemon, auth, opened: { opened += 1 })
        #expect(model.masterControl == .openSystemSettings)
        model.setEnabled(true)
        await model.settled()
        #expect(model.enabled == false && auth.asked == 0)
        model.masterAction()
        #expect(opened == 1)

        auth.state = .granted
        await model.refreshPermission()
        #expect(model.masterControl == .toggle, "coming back from System Settings shows the switch")
    }
}

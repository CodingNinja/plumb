import Foundation
import Observation
import PlumbClient

/// What Settings › Notifications shows and changes. Every value is plumbd's (`notifications.*` settings); the one thing
/// that is macOS's is the permission to show notifications, which this model reads and, when the person turns the
/// master switch on for the first time, asks for. It keeps no copy of any rule: the caps are fixed in the daemon.
@MainActor
@Observable
final class NotificationsSettingsModel {
    struct RepoChoice: Equatable, Identifiable {
        var id: String
        var name: String
        var muted: Bool
        var locked: Bool
    }

    enum Phase: Equatable {
        case loading
        case ready
        /// Plumb is connected but its background service is older than the app and has no notification settings.
        case needsRestart
        case failed(ShellError)
    }

    /// The three real-time alert kinds, each with its own switch.
    enum Alert: CaseIterable, Identifiable {
        case sourceOfTruth, sessionDocDebt, dejaVu

        var id: Self { self }

        var key: String {
            switch self {
            case .sourceOfTruth: NotificationsSettingsModel.alertSourceOfTruthKey
            case .sessionDocDebt: NotificationsSettingsModel.alertSessionDocDebtKey
            case .dejaVu: NotificationsSettingsModel.alertDejaVuKey
            }
        }

        var textKey: String {
            switch self {
            case .sourceOfTruth: "notif.alert.sourceOfTruth"
            case .sessionDocDebt: "notif.alert.sessionDocDebt"
            case .dejaVu: "notif.alert.dejaVu"
            }
        }
    }

    /// What the master control is, from the switch and macOS's answer.
    enum MasterControl: Equatable {
        /// A switch: macOS allows notifications.
        case toggle
        /// macOS was never asked; the button asks.
        case turnOn
        /// macOS says no; only System Settings can change that.
        case openSystemSettings
    }

    /// The calls the pane makes, so a test can stand in for the daemon and for macOS.
    struct Calls: Sendable {
        var settingsGet: @Sendable (SettingsGetParams) async throws -> SettingsState
        var settingsUpdate: @Sendable (SettingsUpdateParams) async throws -> SettingsUpdateResult
        var reposList: @Sendable () async throws -> ReposListResult

        init(backend: (any ShellBackend)?) {
            settingsGet = { p in
                guard let backend else { throw ShellError.stopped }
                return try await backend.settingsGet(p)
            }
            settingsUpdate = { p in
                guard let backend else { throw ShellError.stopped }
                return try await backend.settingsUpdate(p)
            }
            reposList = {
                guard let backend else { throw ShellError.stopped }
                return try await backend.reposList(ReposListParams())
            }
        }
    }

    nonisolated static let enabledKey = "notifications.enabled"
    nonisolated static let summaryTimeKey = "notifications.summary_time"
    nonisolated static let onlyIfChangedKey = "notifications.summary_only_if_changed"
    nonisolated static let alertSourceOfTruthKey = "notifications.alerts.source_of_truth"
    nonisolated static let alertSessionDocDebtKey = "notifications.alerts.session_doc_debt"
    nonisolated static let alertDejaVuKey = "notifications.alerts.deja_vu"
    nonisolated static let mutedKey = "notifications.muted"

    private(set) var phase: Phase = .loading
    private(set) var enabled = false
    private(set) var enabledLocked = false
    /// Minutes after midnight, local time.
    private(set) var summaryMinutes = 9 * 60
    private(set) var onlyIfChanged = true
    private(set) var alerts: [Alert: Bool] = [.sourceOfTruth: true, .sessionDocDebt: true, .dejaVu: true]
    private(set) var repos: [RepoChoice] = []
    private(set) var permission: NotificationAuthorization = .notDetermined
    /// What went wrong the last time something was changed; cleared by the next change that works.
    private(set) var problem: ShellError?

    @ObservationIgnored private let calls: Calls
    @ObservationIgnored private let authorizing: any NotificationAuthorizing
    @ObservationIgnored private let openSettings: @MainActor () -> Void
    @ObservationIgnored private var revision = ""
    @ObservationIgnored private var repoRevisions: [String: String] = [:]
    @ObservationIgnored private var loading: Task<Void, Never>?
    @ObservationIgnored private var lastWrite: Task<Void, Never>?

    init(calls: Calls, authorizing: any NotificationAuthorizing, openSettings: @escaping @MainActor () -> Void) {
        self.calls = calls
        self.authorizing = authorizing
        self.openSettings = openSettings
    }

    convenience init(backend: (any ShellBackend)?, authorizing: any NotificationAuthorizing, openSettings: @escaping @MainActor () -> Void) {
        self.init(calls: Calls(backend: backend), authorizing: authorizing, openSettings: openSettings)
    }

    /// The model the app uses: macOS's real permission, and System Settings' Notifications page to open.
    static func system(backend: (any ShellBackend)?) -> NotificationsSettingsModel {
        NotificationsSettingsModel(
            backend: backend, authorizing: SystemNotificationAuthorizing(), openSettings: NotificationsSettingsPane.openSystemSettings
        )
    }

    var masterControl: MasterControl {
        switch permission {
        case .denied: .openSystemSettings
        case .notDetermined: .turnOn
        case .granted: .toggle
        }
    }

    /// Whether Plumb will really post: the switch is on and macOS allows it.
    var isDelivering: Bool { enabled && permission == .granted }

    /// The choices under the master switch only matter once it is on.
    var detailsEnabled: Bool { enabled && permission == .granted }

    /// Reads everything; one read at a time.
    func reload() {
        guard loading == nil else { return }
        if phase != .ready { phase = .loading }
        loading = Task {
            defer { loading = nil }
            await readAll()
        }
    }

    /// Reads macOS's answer again (the person may have changed it in System Settings and come back).
    func refreshPermission() async {
        permission = await authorizing.authorization()
    }

    func readAll() async {
        await refreshPermission()
        do {
            let state = try await calls.settingsGet(SettingsGetParams(scope: .service))
            revision = state.revision
            guard let master = state.values.first(where: { $0.key == Self.enabledKey }) else {
                phase = .needsRestart
                return
            }
            func bool(_ key: String, _ fallback: Bool) -> Bool { state.values.first { $0.key == key }.map { Self.flag($0.value) } ?? fallback }
            enabled = Self.flag(master.value)
            enabledLocked = master.locked
            onlyIfChanged = bool(Self.onlyIfChangedKey, true)
            for alert in Alert.allCases { alerts[alert] = bool(alert.key, true) }
            if let time = state.values.first(where: { $0.key == Self.summaryTimeKey })?.value.string, let minutes = Self.minutes(of: time) {
                summaryMinutes = minutes
            }
            let list = try await calls.reposList()
            var choices: [RepoChoice] = []
            for repo in list.repos {
                var muted = false
                var locked = false
                if let s = try? await calls.settingsGet(SettingsGetParams(scope: .repo, repoID: repo.repoID)) {
                    repoRevisions[repo.repoID] = s.revision
                    if let v = s.values.first(where: { $0.key == Self.mutedKey }) {
                        muted = Self.flag(v.value)
                        locked = v.locked
                    }
                }
                choices.append(RepoChoice(id: repo.repoID, name: repo.name, muted: muted, locked: locked))
            }
            repos = choices
            phase = .ready
        } catch let error as ShellError {
            phase = error.isMethodNotFound ? .needsRestart : .failed(error)
        } catch {
            phase = .failed(.stopped)
        }
    }

    // MARK: Changes

    /// The master switch. Turning it on asks macOS first when it was never asked; nothing is written unless macOS
    /// allows notifications, so the switch never claims what is not true.
    func setEnabled(_ on: Bool) {
        queue { [self] in
            if on {
                await refreshPermission()
                if permission == .notDetermined {
                    _ = await authorizing.requestAuthorization()
                    await refreshPermission()
                }
                guard permission == .granted else { return }
            }
            await writeService(Self.enabledKey, SettingData(kind: .bool, bool: on), apply: { $0.enabled = on }, undo: { [previous = enabled] in $0.enabled = previous })
        }
    }

    /// "Turn On…" and "Open System Settings" are both this: the right next step for what macOS said.
    func masterAction() {
        switch masterControl {
        case .turnOn: setEnabled(true)
        case .openSystemSettings: openSettings()
        case .toggle: break
        }
    }

    func setOnlyIfChanged(_ on: Bool) {
        let previous = onlyIfChanged
        queue { [self] in
            await writeService(Self.onlyIfChangedKey, SettingData(kind: .bool, bool: on), apply: { $0.onlyIfChanged = on }, undo: { $0.onlyIfChanged = previous })
        }
    }

    func setSummaryMinutes(_ minutes: Int) {
        let previous = summaryMinutes
        queue { [self] in
            await writeService(Self.summaryTimeKey, SettingData(kind: .time, string: Self.timeString(minutes)), apply: { $0.summaryMinutes = minutes }, undo: { $0.summaryMinutes = previous })
        }
    }

    func setAlert(_ alert: Alert, on: Bool) {
        let previous = alerts[alert] ?? true
        queue { [self] in
            await writeService(alert.key, SettingData(kind: .bool, bool: on), apply: { $0.alerts[alert] = on }, undo: { $0.alerts[alert] = previous })
        }
    }

    func setMuted(_ id: String, muted on: Bool) {
        guard let index = repos.firstIndex(where: { $0.id == id }) else { return }
        let previous = repos[index].muted
        repos[index].muted = on
        queue { [self] in
            do {
                let params = SettingsUpdateParams(
                    scope: .repo, repoID: id,
                    changes: [SettingChange(key: Self.mutedKey, value: SettingData(kind: .bool, bool: on))],
                    ifRevision: repoRevisions[id], meta: WriteMeta(idempotencyKey: UUID().uuidString)
                )
                repoRevisions[id] = try await calls.settingsUpdate(params).settings.revision
                problem = nil
            } catch {
                if let i = repos.firstIndex(where: { $0.id == id }) { repos[i].muted = previous }
                problem = ShellError(client: error)
            }
        }
    }

    /// Changes go to the daemon one after another, each against the revision the last one returned.
    private func queue(_ work: @escaping @MainActor () async -> Void) {
        let before = lastWrite
        lastWrite = Task {
            await before?.value
            await work()
        }
    }

    /// Waits for every change started so far (tests).
    func settled() async { await lastWrite?.value }

    private func writeService(
        _ key: String, _ value: SettingData, apply: (NotificationsSettingsModel) -> Void, undo: (NotificationsSettingsModel) -> Void
    ) async {
        apply(self)
        do {
            let params = SettingsUpdateParams(
                scope: .service, changes: [SettingChange(key: key, value: value)], ifRevision: revision,
                meta: WriteMeta(idempotencyKey: UUID().uuidString)
            )
            revision = try await calls.settingsUpdate(params).settings.revision
            problem = nil
        } catch {
            undo(self)
            problem = ShellError(client: error)
        }
    }

    /// A bool setting off arrives with its `bool` member left out, so a bool-kind value without one is false.
    static func flag(_ value: SettingData) -> Bool { value.bool ?? false }

    // MARK: Time

    static func minutes(of time: String) -> Int? {
        let parts = time.split(separator: ":")
        guard parts.count == 2, let h = Int(parts[0]), let m = Int(parts[1]), (0 ..< 24).contains(h), (0 ..< 60).contains(m) else { return nil }
        return h * 60 + m
    }

    static func timeString(_ minutes: Int) -> String {
        String(format: "%02d:%02d", minutes / 60, minutes % 60)
    }
}

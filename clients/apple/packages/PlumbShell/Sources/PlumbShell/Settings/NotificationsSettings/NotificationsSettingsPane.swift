import AppKit
import PlumbClient
import SwiftUI

/// Settings › Notifications, laid out like System Settings › Notifications: one master switch tied to what macOS
/// allows, the daily summary, the three kinds of alert, the promise about how few there will be, and a mute per
/// repository. Every change applies at once; plumbd owns the values.
struct NotificationsSettingsPane: View {
    @State private var model: NotificationsSettingsModel

    init(model: NotificationsSettingsModel) { _model = State(initialValue: model) }

    static let systemSettingsURL = URL(string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension")!

    @MainActor static func openSystemSettings() { NSWorkspace.shared.open(systemSettingsURL) }

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView.loading(ShellText.notificationsSettings("notif.loading"))
            case let .failed(error):
                StateView.failure(error, title: ShellText.notificationsSettings("notif.failed.title"), retry: { model.reload() })
            case .needsRestart:
                StateView.loading(ShellText.notificationsSettings("notif.needsRestart"))
            case .ready:
                form
            }
        }
        .frame(width: SettingsPaneView.width)
        .settingsPaneHeight()
        .task { model.reload() }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            Task { await model.refreshPermission() }
        }
    }

    private var form: some View {
        Form {
            Section {
                SettingRow(title: ShellText.notificationsSettings("notif.master"), about: masterAbout) { masterControl }
                if let problem = model.problem {
                    Text(problem.copy).font(.callout).foregroundStyle(.secondary)
                }
            }

            Section {
                SettingRow(title: ShellText.notificationsSettings("notif.summary.time"), about: ShellText.notificationsSettings("notif.summary.time.about")) {
                    DatePicker(selection: summaryTime, displayedComponents: .hourAndMinute) {
                        Text(ShellText.notificationsSettings("notif.summary.time"))
                    }
                    .labelsHidden()
                }
                SettingRow(title: ShellText.notificationsSettings("notif.summary.onlyIfChanged"), about: ShellText.notificationsSettings("notif.summary.onlyIfChanged.about")) {
                    Toggle(isOn: Binding(get: { model.onlyIfChanged }, set: { model.setOnlyIfChanged($0) })) {
                        Text(ShellText.notificationsSettings("notif.summary.onlyIfChanged"))
                    }
                    .labelsHidden().toggleStyle(.switch)
                }
            } header: { Text(ShellText.notificationsSettings("notif.section.summary")) }
                .disabled(!model.detailsEnabled)

            Section {
                ForEach(NotificationsSettingsModel.Alert.allCases) { alert in
                    SettingRow(title: ShellText.notificationsSettings(String.LocalizationValue(alert.textKey)), about: ShellText.notificationsSettings(String.LocalizationValue(alert.textKey + ".about"))) {
                        Toggle(isOn: Binding(get: { model.alerts[alert] ?? true }, set: { model.setAlert(alert, on: $0) })) {
                            Text(ShellText.notificationsSettings(String.LocalizationValue(alert.textKey)))
                        }
                        .labelsHidden().toggleStyle(.switch)
                    }
                }
                Text(ShellText.notificationsSettings("notif.caps")).font(.callout).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                Text(ShellText.notificationsSettings("notif.focus")).font(.callout).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            } header: { Text(ShellText.notificationsSettings("notif.section.alerts")) }
                .disabled(!model.detailsEnabled)

            if !model.repos.isEmpty {
                Section {
                    ForEach(model.repos) { repo in
                        Toggle(isOn: Binding(get: { repo.muted }, set: { model.setMuted(repo.id, muted: $0) })) {
                            Text(repo.name)
                        }
                        .disabled(repo.locked)
                        .help(Text(ShellText.notificationsSettings("notif.mute.help")))
                    }
                } header: { Text(ShellText.notificationsSettings("notif.section.mute")) } footer: {
                    Text(ShellText.notificationsSettings("notif.mute.about"))
                }
                .disabled(!model.detailsEnabled)
            }
        }
        .formStyle(.grouped)
    }

    private var summaryTime: Binding<Date> {
        Binding(
            get: {
                let m = model.summaryMinutes
                return Calendar.current.date(bySettingHour: m / 60, minute: m % 60, second: 0, of: Date()) ?? Date()
            },
            set: {
                let c = Calendar.current.dateComponents([.hour, .minute], from: $0)
                model.setSummaryMinutes((c.hour ?? 9) * 60 + (c.minute ?? 0))
            }
        )
    }

    /// Says whether notifications are on, and if not, why and what to do.
    private var masterAbout: LocalizedStringResource {
        switch (model.permission, model.enabled) {
        case (.denied, _): ShellText.notificationsSettings("notif.master.denied")
        case (.notDetermined, _): ShellText.notificationsSettings("notif.master.notAsked")
        case (.granted, true): ShellText.notificationsSettings("notif.master.on")
        case (.granted, false): ShellText.notificationsSettings("notif.master.off")
        }
    }

    @ViewBuilder private var masterControl: some View {
        switch model.masterControl {
        case .toggle:
            Toggle(isOn: Binding(get: { model.enabled }, set: { model.setEnabled($0) })) {
                Text(ShellText.notificationsSettings("notif.master"))
            }
            .labelsHidden().toggleStyle(.switch).disabled(model.enabledLocked)
        case .turnOn:
            Button { model.masterAction() } label: { Text(ShellText.notificationsSettings("notif.master.turnOn")) }
        case .openSystemSettings:
            Button { model.masterAction() } label: { Text(ShellText.notificationsSettings("notif.master.openSystemSettings")) }
        }
    }
}

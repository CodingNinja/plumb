import AppKit
import PlumbClient
import SwiftUI

/// Settings › Advanced: where Plumb keeps things, how often it re-checks, how much it writes to its log, and Reset
/// Plumb… (the one way to start afresh). Every change applies at once; plumbd owns the values. fp-50g mounts it.
struct AdvancedSettingsPane: View {
    @State private var model: AdvancedSettingsModel

    init(model: AdvancedSettingsModel) { _model = State(initialValue: model) }

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView.loading(ShellText.advancedSettings("adv.loading"))
            case let .failed(error):
                StateView.failure(error, title: ShellText.advancedSettings("adv.failed.title"), retry: { model.reload() })
            case .needsRestart:
                StateView.loading(ShellText.advancedSettings("adv.needsRestart"))
            case .ready:
                form
            }
        }
        .frame(width: SettingsPaneView.width)
        .settingsPaneHeight()
        .task { model.reload() }
        .sheet(isPresented: sheetShown) { ResetPlumbSheet(model: model) }
    }

    private var sheetShown: Binding<Bool> {
        Binding(get: { model.reset != .idle }, set: { if !$0 { model.cancelReset() } })
    }

    private var form: some View {
        Form {
            Section {
                if let info = model.info {
                    folderRow(title: "adv.dataDir", about: "adv.dataDir.about", path: info.dataDir)
                    folderRow(title: "adv.log", about: "adv.log.about", path: info.logPath)
                    SettingRow(title: ShellText.advancedSettings("adv.sizes"), about: ShellText.advancedSettings("adv.sizes.about")) {
                        Text(sizes(info)).foregroundStyle(.secondary).textSelection(.enabled)
                    }
                    SettingRow(title: ShellText.advancedSettings("adv.version"), about: ShellText.advancedSettings("adv.version.about")) {
                        Text(info.version).foregroundStyle(.secondary).textSelection(.enabled)
                    }
                } else {
                    Text(ShellText.advancedSettings("adv.infoMissing")).font(.callout).foregroundStyle(.secondary)
                }
            } header: { Text(ShellText.advancedSettings("adv.section.where")) }

            Section {
                SettingRow(title: ShellText.advancedSettings("adv.interval"), about: ShellText.advancedSettings("adv.interval.about")) {
                    Picker(selection: Binding(get: { model.intervalMinutes }, set: { model.setInterval($0) })) {
                        ForEach(model.intervalOptions, id: \.self) { Text(Self.intervalName($0)).tag($0) }
                    } label: { Text(ShellText.advancedSettings("adv.interval")) }
                        .labelsHidden().fixedSize().disabled(model.intervalLocked)
                }
                SettingRow(title: ShellText.advancedSettings("adv.logLevel"), about: ShellText.advancedSettings("adv.logLevel.about")) {
                    Picker(selection: Binding(get: { model.logLevel }, set: { model.setLogLevel($0) })) {
                        ForEach(AdvancedSettingsModel.logLevels, id: \.self) { level in
                            Text(ShellText.advancedSettings(String.LocalizationValue("adv.logLevel.\(level)"))).tag(level)
                        }
                    } label: { Text(ShellText.advancedSettings("adv.logLevel")) }
                        .labelsHidden().fixedSize().disabled(model.logLevelLocked)
                }
                if let problem = model.problem {
                    Text(problem.copy).font(.callout).foregroundStyle(.secondary)
                }
            } header: { Text(ShellText.advancedSettings("adv.section.behaviour")) }

            Section {
                SettingRow(title: ShellText.advancedSettings("adv.reset"), about: ShellText.advancedSettings("adv.reset.about")) {
                    Button(role: .destructive) { model.startReset() } label: { Text(ShellText.advancedSettings("adv.reset.button")) }
                        .disabled(!model.canReset)
                        .help(Text(ShellText.advancedSettings(model.canReset ? "adv.reset.help" : "adv.reset.unavailable")))
                }
            } header: { Text(ShellText.advancedSettings("adv.section.reset")) }
        }
        .formStyle(.grouped)
    }

    private func folderRow(title: String.LocalizationValue, about: String.LocalizationValue, path: String) -> some View {
        SettingRow(title: ShellText.advancedSettings(title), about: ShellText.advancedSettings(about)) {
            HStack {
                Text(Self.shortPath(path)).foregroundStyle(.secondary).lineLimit(1).truncationMode(.middle)
                    .textSelection(.enabled).help(Text(path))
                Button { NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)]) } label: {
                    Text(ShellText.advancedSettings("adv.showInFinder"))
                }
                .help(Text(ShellText.advancedSettings("adv.showInFinder.help")))
            }
        }
    }

    private func sizes(_ info: ServiceInfoResult) -> String {
        let f = ByteCountFormatter()
        f.countStyle = .file
        return String(localized: ShellText.advancedSettings("adv.sizes.value \(f.string(fromByteCount: info.indexBytes)) \(f.string(fromByteCount: info.ledgerBytes))"))
    }

    static func shortPath(_ path: String) -> String { (path as NSString).abbreviatingWithTildeInPath }

    static func intervalName(_ minutes: Int) -> String {
        let f = DateComponentsFormatter()
        f.unitsStyle = .full
        f.allowedUnits = minutes >= 60 && minutes % 60 == 0 ? [.hour] : [.minute]
        return f.string(from: TimeInterval(minutes * 60)) ?? "\(minutes)"
    }
}

/// The Reset Plumb… sheet: a plain question first; the judgments get a second step with a typed word.
private struct ResetPlumbSheet: View {
    @Bindable var model: AdvancedSettingsModel
    @FocusState private var typing: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            switch model.reset {
            case .idle, .asking: asking
            case .confirmingJudgments: confirming
            case .working: working
            case let .done(restart, judgments): done(restart: restart, judgments: judgments)
            case let .failed(error): failed(error)
            }
        }
        .padding(20)
        .frame(width: 420)
        .interactiveDismissDisabled(model.reset == .working)
    }

    private var asking: some View {
        Group {
            Text(ShellText.advancedSettings("reset.title")).font(.headline)
            Text(ShellText.advancedSettings("reset.message")).fixedSize(horizontal: false, vertical: true)
            Toggle(isOn: $model.alsoDeleteJudgments) { Text(ShellText.advancedSettings("reset.judgments")) }
                .help(Text(ShellText.advancedSettings("reset.judgments.help")))
            if model.alsoDeleteJudgments {
                Text(ShellText.advancedSettings("reset.judgments.warning")).font(.callout).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack {
                Spacer()
                Button(role: .cancel) { model.cancelReset() } label: { Text(ShellText.advancedSettings("reset.cancel")) }
                    .keyboardShortcut(.cancelAction)
                Button(role: .destructive) { model.confirmFirstStep() } label: {
                    Text(ShellText.advancedSettings(model.alsoDeleteJudgments ? "reset.continue" : "reset.confirm"))
                }
            }
        }
    }

    private var confirming: some View {
        Group {
            Text(ShellText.advancedSettings("reset.type.title")).font(.headline)
            Text(ShellText.advancedSettings("reset.type.message")).fixedSize(horizontal: false, vertical: true)
            TextField(text: $model.typedConfirmation, prompt: Text(verbatim: AdvancedSettingsModel.confirmWord)) {
                Text(ShellText.advancedSettings("reset.type.field"))
            }
            .focused($typing)
            .onSubmit { model.confirmSecondStep() }
            .onAppear { typing = true }
            HStack {
                Button { model.backToFirstStep() } label: { Text(ShellText.advancedSettings("reset.back")) }
                Spacer()
                Button(role: .cancel) { model.cancelReset() } label: { Text(ShellText.advancedSettings("reset.cancel")) }
                    .keyboardShortcut(.cancelAction)
                Button(role: .destructive) { model.confirmSecondStep() } label: { Text(ShellText.advancedSettings("reset.type.confirm")) }
                    .disabled(!model.confirmationMatches)
            }
        }
    }

    private var working: some View {
        HStack(spacing: 10) {
            ProgressView().controlSize(.small)
            Text(ShellText.advancedSettings("reset.working"))
        }
    }

    private func done(restart: Bool, judgments: Bool) -> some View {
        Group {
            Text(ShellText.advancedSettings("reset.done.title")).font(.headline)
            Text(ShellText.advancedSettings(restart ? "reset.done.restart" : "reset.done.message")).fixedSize(horizontal: false, vertical: true)
            HStack {
                Spacer()
                if restart {
                    Button { NSApp.terminate(nil) } label: { Text(ShellText.advancedSettings("reset.quit")) }
                }
                Button { model.closeResult() } label: { Text(ShellText.advancedSettings("reset.close")) }
                    .keyboardShortcut(.defaultAction)
            }
        }
    }

    private func failed(_ error: ShellError) -> some View {
        Group {
            Text(ShellText.advancedSettings("reset.failed.title")).font(.headline)
            Text(error.copy).fixedSize(horizontal: false, vertical: true)
            HStack {
                Spacer()
                Button(role: .cancel) { model.closeResult() } label: { Text(ShellText.advancedSettings("reset.close")) }
                    .keyboardShortcut(.cancelAction)
                Button { model.startReset() } label: { Text(ShellText.advancedSettings("reset.tryAgain")) }
            }
        }
    }
}

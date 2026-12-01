import PlumbClient
import PlumbDesign
import SwiftUI

/// Settings, Intelligence: the on-device AI switch, one switch per repository, whether a model is ready, what leaves
/// the Mac (nothing), and the router's activity list. Every control says what it does; with AI off every screen in
/// Plumb keeps working with its own data.
struct IntelligencePane: View {
    @Bindable var model: IntelligenceModel

    var body: some View {
        Form {
            switch model.phase {
            case .loading:
                Section { HStack(spacing: DS.Space.s) { ProgressView().controlSize(.small); Text(AIJudgingText.string("intel.loading")) } }
            case .needsRestart:
                Section { Text(AIJudgingText.string("intel.needsRestart")).foregroundStyle(.secondary) }
            case let .failed(error):
                Section {
                    Text(error.copy).foregroundStyle(.secondary)
                    Button(AIJudgingText.text("intel.retry")) { model.reload() }
                }
            case .ready:
                switches
                if let report = OnDeviceModelReport.current { OnDeviceModelSection(report: report) }
                if model.enabled { taskSwitches }
                privacy
                activity
            }
        }
        .formStyle(.grouped)
        .frame(width: SettingsPaneView.width)
        .frame(minHeight: 420)
        .task { model.reload() }
    }

    private var switches: some View {
        Group {
            Section {
                Toggle(isOn: Binding(get: { model.enabled }, set: { model.setEnabled($0) })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(AIJudgingText.string("intel.enabled"))
                        Text(AIJudgingText.string("intel.enabled.about")).font(.callout).foregroundStyle(.secondary)
                    }
                }
                .disabled(model.enabledLocked)
                .help(Text(model.enabledLocked ? AIJudgingText.string("intel.locked.help") : AIJudgingText.string("intel.enabled.help")))
                Text(model.availability).font(.callout).foregroundStyle(.secondary)
                    .accessibilityLabel(Text(AIJudgingText.string("intel.avail.a11y \(model.availability)")))
                if let problem = model.switchProblem {
                    Text(problem.copy).font(.callout).foregroundStyle(.secondary)
                }
            } header: { Text(AIJudgingText.string("intel.section.status")) }

            if !model.repos.isEmpty {
                Section {
                    ForEach(model.repos) { repo in
                        Toggle(isOn: Binding(get: { repo.enabled }, set: { model.setRepo(repo.id, enabled: $0) })) {
                            Text(repo.name)
                        }
                        .disabled(repo.locked || !model.enabled)
                        .help(Text(AIJudgingText.string("intel.repo.help \(repo.name)")))
                    }
                } header: { Text(AIJudgingText.string("intel.section.repos")) } footer: {
                    Text(AIJudgingText.string("intel.repos.about"))
                }
            }
        }
    }

    private static let taskNames: [String: String] = [
        "ai.task.classify": "classify", "ai.task.summaries": "summaries", "ai.task.change_explanations": "changes",
        "ai.task.duplicates": "duplicates", "ai.task.claim_judgement": "claims", "ai.task.decision_extraction": "decisions",
    ]

    private func line(_ name: String, _ part: String) -> LocalizedStringResource {
        ShellText.settings(String.LocalizationValue("settings.intel.task.\(name).\(part)"))
    }

    @ViewBuilder private var taskSwitches: some View {
        Section {
            ForEach(model.tasks) { task in
                let name = Self.taskNames[task.key] ?? "classify"
                Toggle(isOn: Binding(get: { task.enabled }, set: { model.setTask(task.key, enabled: $0) })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(line(name, "title"))
                        Text(line(name, "about")).font(.callout).foregroundStyle(.secondary)
                    }
                }
                .disabled(task.locked)
                .help(Text(line(name, "about")))
            }
        } header: { Text(ShellText.settings("settings.intel.tasks.header")) } footer: {
            Text(ShellText.settings("settings.intel.tasks.footer"))
        }
        Section {
            Picker(selection: Binding(get: { model.queueWhenUnavailable }, set: { model.setQueue($0) })) {
                Text(ShellText.settings("settings.intel.queue.wait")).tag(true)
                Text(ShellText.settings("settings.intel.queue.skip")).tag(false)
            } label: { Text(ShellText.settings("settings.intel.queue.label")) }
            .disabled(model.queueLocked)
            .help(Text(ShellText.settings("settings.intel.queue.help")))
            Toggle(isOn: Binding(get: { model.onDeviceOnly }, set: { model.setOnDeviceOnly($0) })) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(ShellText.settings("settings.intel.ondevice.title"))
                    Text(ShellText.settings("settings.intel.ondevice.about")).font(.callout).foregroundStyle(.secondary)
                }
            }
            .disabled(model.onDeviceOnlyLocked || model.repos.isEmpty)
            .help(Text(ShellText.settings("settings.intel.ondevice.help")))
        } header: { Text(ShellText.settings("settings.intel.rules.header")) } footer: {
            Text(ShellText.settings("settings.intel.queue.about"))
        }
    }

    private var privacy: some View {
        Section {
            Label { Text(AIJudgingText.string("intel.onDevice")) } icon: { Image(systemName: "lock.laptopcomputer") }
            Text(AIJudgingText.string("intel.onDevice.about")).font(.callout).foregroundStyle(.secondary)
        } header: { Text(AIJudgingText.string("intel.section.privacy")) }
    }

    @ViewBuilder private var activity: some View {
        Section {
            if model.repos.count > 1 {
                Picker(AIJudgingText.string("intel.activity.repo"), selection: Binding(get: { model.activityRepoID ?? "" }, set: { model.activityRepoID = $0 })) {
                    ForEach(model.repos) { Text($0.name).tag($0.id) }
                }
            }
            if let result = model.activity {
                Text(AIJudgingText.string("intel.activity.counts \(Int(result.queued)) \(Int(result.running))"))
                    .font(.callout).foregroundStyle(.secondary)
                if let why = IntelligenceWords.waiting(result) {
                    Text(why).font(.callout).foregroundStyle(.secondary)
                }
                if result.rows.isEmpty {
                    Text(AIJudgingText.string("intel.activity.empty")).foregroundStyle(.secondary)
                } else {
                    ForEach(Array(result.rows.enumerated()), id: \.offset) { _, row in ActivityRowView(row: row) }
                }
            } else if model.activityProblem != nil {
                Text(AIJudgingText.string("intel.activity.unavailable")).foregroundStyle(.secondary)
            } else {
                Text(AIJudgingText.string("intel.activity.unknown")).foregroundStyle(.secondary)
            }
        } header: {
            HStack {
                Text(AIJudgingText.string("intel.section.activity"))
                Spacer()
                Button(AIJudgingText.text("intel.update")) { model.reload() }
                    .buttonStyle(.link)
                    .help(Text(AIJudgingText.string("intel.update.help")))
            }
        } footer: { Text(AIJudgingText.string("intel.activity.about")) }
    }
}

private struct ActivityRowView: View {
    let row: AIActivityRow

    var body: some View {
        HStack(alignment: .firstTextBaseline) {
            VStack(alignment: .leading, spacing: 2) {
                Text(IntelligenceWords.task(row.task))
                Text("\(IntelligenceWords.route(row.route)) · \(IntelligenceWords.outcome(row.outcome))")
                    .font(.callout).foregroundStyle(.secondary)
            }
            Spacer()
            VStack(alignment: .trailing, spacing: 2) {
                Text(row.at, format: .dateTime.month(.abbreviated).day().hour().minute()).font(.callout)
                Text(IntelligenceWords.sent(row.bytesSent)).font(.caption).foregroundStyle(.secondary)
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(IntelligenceWords.spoken(row)))
        .help(Text(AIJudgingText.string("intel.row.help")))
    }
}

import SwiftUI

extension ShellText {
    /// The table of `Resources/SettingsConnect.xcstrings` (the Connect sheet).
    static func connect(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: "SettingsConnect")
    }
}

/// Shows exactly what connecting an assistant will add to its settings file, then writes it when the person says Add.
struct AgentsConnectSheet: View {
    let model: AgentsConnectModel
    private func text(_ key: String.LocalizationValue) -> String { String(localized: ShellText.connect(key)) }

    var body: some View {
        if let plan = model.plan {
            VStack(alignment: .leading, spacing: 12) {
                Text(text("connect.title \(plan.target.name)")).font(.headline)
                content(plan)
                HStack {
                    Spacer()
                    if model.outcome == .none && plan.problem == nil && !plan.alreadyConnected {
                        Button(text("connect.cancel")) { model.cancel() }.keyboardShortcut(.cancelAction)
                        Button(text("connect.add")) { model.add() }.keyboardShortcut(.defaultAction)
                            .help(text("connect.add.help"))
                    } else {
                        Button(text("connect.done")) { model.cancel() }.keyboardShortcut(.defaultAction)
                    }
                }
            }
            .padding(20)
            .frame(width: 460)
        }
    }

    @ViewBuilder
    private func content(_ plan: ConnectPlan) -> some View {
        switch model.outcome {
        case .done(let backup):
            Label(text("connect.success \(plan.target.name)"), systemImage: "checkmark.circle.fill")
                .foregroundStyle(.green)
            Text(text("connect.restart \(plan.target.name)")).foregroundStyle(.secondary)
            if let backup { Text(text("connect.backup \(backup)")).font(.callout).foregroundStyle(.secondary) }
        case .failed:
            Label(text("connect.failed"), systemImage: "exclamationmark.triangle.fill").foregroundStyle(.orange)
            Text(text("connect.failed.next")).foregroundStyle(.secondary)
        case .none:
            if plan.alreadyConnected {
                Label(text("connect.already \(plan.target.name)"), systemImage: "checkmark.circle.fill").foregroundStyle(.green)
            } else if plan.problem != nil {
                Label(text("connect.problem \(plan.file.path)"), systemImage: "exclamationmark.triangle.fill")
                    .foregroundStyle(.orange)
                Text(text("connect.problem.next")).foregroundStyle(.secondary)
            } else {
                Text(text("connect.what \(plan.file.path)")).foregroundStyle(.secondary)
                VStack(alignment: .leading, spacing: 2) {
                    ForEach(Array(plan.added.enumerated()), id: \.offset) { _, line in
                        Text("+ " + line).foregroundStyle(.green)
                    }
                }
                .font(.system(.caption, design: .monospaced))
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(8)
                .background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 6))
                .textSelection(.enabled)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(text("connect.diff.label \(plan.target.name)"))
                .accessibilityValue(plan.added.joined(separator: ", "))
                Text(text(plan.fileExists ? "connect.safety.existing" : "connect.safety.new"))
                    .font(.callout).foregroundStyle(.secondary)
            }
        }
    }
}

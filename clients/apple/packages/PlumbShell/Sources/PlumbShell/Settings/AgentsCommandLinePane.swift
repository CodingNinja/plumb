import AppKit
import SwiftUI

/// Settings > AI assistants & API: the command-line tool (install, remove) and the lines that connect Claude Code,
/// Cursor and Codex. Nothing is installed or written until the person presses a button or pastes a line themselves.
struct AgentsCommandLinePane: View {
    @State private var model = AgentsCommandLineModel()
    @State private var connect = AgentsConnectModel()
    private func connectText(_ key: String.LocalizationValue) -> String { String(localized: ShellText.connect(key)) }

    private func text(_ key: String.LocalizationValue) -> String { String(localized: ShellText.cli(key)) }

    var body: some View {
        Form {
            Section {
                statusRow
                HStack {
                    Button(text("settings.cli.install")) { Task { await model.install() } }
                        .disabled(model.isWorking || model.state == .installed || model.state == .toolMissing)
                        .help(text("settings.cli.install.help"))
                    Button(text("settings.cli.uninstall")) { model.uninstall() }
                        .disabled(model.isWorking || model.state == .notInstalled || model.state == .toolMissing)
                        .help(text("settings.cli.uninstall.help"))
                    if model.isWorking { ProgressView().controlSize(.small) }
                }
                if let message = model.message, !message.isEmpty {
                    Text(message).font(.callout).foregroundStyle(model.failed ? Color.red : Color.secondary)
                        .textSelection(.enabled)
                }
                copyRow(label: text("settings.cli.path"), about: text("settings.cli.path.about"), value: AgentSnippets.pathLine)
            } header: { Text(text("settings.cli.header")) }
            footer: { Text(text("settings.cli.about")).foregroundStyle(.secondary) }

            Section {
                copyRow(label: "Claude Code", about: text("settings.cli.claude.about"), value: AgentSnippets.claudeCode,
                        target: .claudeCode)
                copyRow(label: "Cursor", about: text("settings.cli.cursor.about"),
                        value: AgentSnippets.cursor(home: model.home.path), target: .cursor)
                copyRow(label: "Codex", about: text("settings.cli.codex.about"), value: AgentSnippets.codex, target: .codex)
            } header: { Text(text("settings.cli.connect")) }
            footer: { Text(text("settings.cli.connect.about")).foregroundStyle(.secondary) }
        }
        .formStyle(.grouped)
        .frame(width: SettingsPaneView.width)
        .settingsPaneHeight()
        .onAppear { model.refresh(); connect.refresh() }
        .sheet(isPresented: Binding(get: { connect.plan != nil }, set: { if !$0 { connect.cancel() } })) {
            AgentsConnectSheet(model: connect)
        }
    }

    private var statusRow: some View {
        let (symbol, color, words): (String, Color, String) = switch model.state {
        case .installed: ("checkmark.circle.fill", .green, text("settings.cli.state.installed"))
        case .notInstalled: ("circle.dashed", .secondary, text("settings.cli.state.notInstalled"))
        case .elsewhere(let path): ("exclamationmark.triangle.fill", .orange, text("settings.cli.state.elsewhere \(path)"))
        case .toolMissing: ("exclamationmark.triangle.fill", .orange, text("settings.cli.state.toolMissing"))
        }
        return Label { Text(words) } icon: { Image(systemName: symbol).foregroundStyle(color) }
            .accessibilityElement(children: .combine)
    }

    private func copyRow(label: String, about: String, value: String, target: ConnectTarget? = nil) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(label)
                Spacer()
                if let target {
                    if connect.connected.contains(target) {
                        Label(connectText("connect.connected"), systemImage: "checkmark.circle.fill")
                            .foregroundStyle(.green).font(.callout)
                            .help(connectText("connect.connected.help"))
                    }
                    Button(connectText("connect.button")) { connect.prepare(target) }
                        .help(connectText("connect.button.help"))
                        .accessibilityLabel(connectText("connect.button.label \(label)"))
                }
                Button(text("settings.cli.copy")) {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(value, forType: .string)
                }
                .help(text("settings.cli.copy.help"))
                .accessibilityLabel(text("settings.cli.copy.label \(label)"))
            }
            Text(about).font(.callout).foregroundStyle(.secondary)
            Text(value).font(.system(.caption, design: .monospaced)).textSelection(.enabled)
                .padding(6).frame(maxWidth: .infinity, alignment: .leading)
                .background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 6))
        }
        .accessibilityElement(children: .contain)
    }
}

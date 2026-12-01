import PlumbClient
import PlumbDesign
import SwiftUI

/// The note under the Findings header while the Safe to archive lens is on (APP_DESIGN 4.5.16): a root-clutter line,
/// "Select all", and the promise that Plumb never moves anything. The three actions on the selection are the bar at the
/// foot of the page ("Copy archive commands" and "Copy fix for an AI agent" put text on the pasteboard; "Mark
/// Historical" is a note in Plumb that AI agents then see).
struct ArchiveLensNote: View {
    let model: FindingsModel

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            HStack(spacing: DS.Space.m) {
                clutterLine
                Spacer(minLength: DS.Space.s)
                Button { model.selectAllVisible() } label: { Text(ShellText.findings("findings.archive.selectAll")) }
                    .disabled(model.visibleCount == 0)
                    .help(Text(ShellText.findings("findings.archive.selectAll.help")))
            }
            Text(ShellText.findings("findings.archive.neverMoves")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
        }
    }

    @ViewBuilder private var clutterLine: some View {
        switch model.clutter {
        case .counting:
            Text(ShellText.findings("findings.archive.counting")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
        case let .ready(clutter) where clutter.isShown:
            Text(ShellText.findings("findings.archive.clutter \(clutter.markdownFiles) \(clutter.sessionArtifacts)", plain: "findings.plain.archive.clutter \(clutter.markdownFiles) \(clutter.sessionArtifacts)"))
                .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
        case .ready, .unavailable:
            EmptyView()
        }
    }
}

/// The three actions on the selected documents.
struct ArchiveActionButtons: View {
    @Environment(\.wordRegister) private var register
    let model: FindingsModel

    var body: some View {
        TodayFlow {
            Button { model.markDocumentsHistorical() } label: { Text(ShellText.findings("findings.archive.markHistorical")) }
                .disabled(!model.canMarkDocumentsHistorical)
                .help(Text(ShellText.findings("findings.archive.markHistorical.help", plain: "findings.plain.archive.markHistorical.help")))
            Button { model.perform(.fixPrompt, extent: .item) } label: { Text(verbatim: CommandText.copyForAI(register: register)) }
                .disabled(model.selection.isEmpty)
                .help(Text(ShellText.findings("findings.archive.copyFix.help", plain: "findings.plain.archive.copyFix.help")))
            Button { model.copyArchiveCommands() } label: { Text(ShellText.findings("findings.archive.copyCommands")) }
                .buttonStyle(.borderedProminent)
                .disabled(!model.canCopyArchiveCommands)
                .help(Text(ShellText.findings("findings.archive.copyCommands.help")))
        }
    }
}

/// "Selected 12": the three actions on the selection. Disabled, not hidden, while nothing is selected.
struct ArchiveActionBar: View {
    let model: FindingsModel

    var body: some View {
        HStack(spacing: DS.Space.s) {
            Text(ShellText.findings("findings.archive.selected \(model.selection.count)")).font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary).monospacedDigit()
            Spacer(minLength: DS.Space.s)
            ArchiveActionButtons(model: model)
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
    }
}

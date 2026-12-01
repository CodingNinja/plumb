import PlumbClient
import SwiftUI

/// Export to Repository…: the change the shared file would get, as a diff, before anything is written.
struct AnnotationsExportSheet: View {
    @Bindable var model: AnnotationsSettingsModel

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(ShellText.annotations("ann.sheet.title \(model.selected?.name ?? "")")).font(.headline)
            Text(ShellText.annotations("ann.sheet.about"))
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            content
            HStack {
                Spacer()
                buttons
            }
        }
        .padding(20)
        .frame(width: 560)
    }

    @ViewBuilder private var content: some View {
        switch model.exportSheet {
        case .none:
            EmptyView()
        case .loadingPreview:
            Loading(text: ShellText.annotations("ann.sheet.loading")).frame(maxWidth: .infinity, minHeight: 120)
        case let .preview(preview), let .exporting(preview), let .exportFailed(preview, _):
            DiffView(preview: preview)
            if case let .exportFailed(_, error) = model.exportSheet {
                Problem(error: error, what: ShellText.annotations("ann.sheet.exportFailed"))
            }
        case let .done(result):
            HStack(alignment: .firstTextBaseline) {
                Image(systemName: "checkmark.circle").foregroundStyle(.green).accessibilityHidden(true)
                Text(ShellText.annotations("ann.sheet.done \(result.path) \(AnnotationsWords.size(result.bytes))"))
            }
            .accessibilityElement(children: .combine)
        case let .failed(error, stale):
            Problem(error: error, what: ShellText.annotations(stale ? "ann.sheet.stale" : "ann.sheet.failed"))
        }
    }

    @ViewBuilder private var buttons: some View {
        switch model.exportSheet {
        case .none, .loadingPreview:
            Button(role: .cancel) { model.closeExport() } label: { Text(ShellText.annotations("ann.cancel")) }
                .keyboardShortcut(.cancelAction)
        case let .preview(preview):
            Button(role: .cancel) { model.closeExport() } label: { Text(ShellText.annotations("ann.cancel")) }
                .keyboardShortcut(.cancelAction)
            Button { model.export(preview) } label: { Text(ShellText.annotations("ann.sheet.export")) }
                .keyboardShortcut(.defaultAction)
                .disabled(preview.unchanged)
                .help(AnnotationsWords.string(preview.unchanged ? "ann.sheet.export.unchanged" : "ann.sheet.export.help"))
        case .exporting:
            ProgressView().controlSize(.small)
            Button(role: .cancel) {} label: { Text(ShellText.annotations("ann.cancel")) }.disabled(true)
            Button {} label: { Text(ShellText.annotations("ann.sheet.exporting")) }.disabled(true)
        case let .exportFailed(preview, _):
            Button(role: .cancel) { model.closeExport() } label: { Text(ShellText.annotations("ann.cancel")) }
                .keyboardShortcut(.cancelAction)
            Button { model.export(preview) } label: { Text(ShellText.annotations("ann.tryAgain")) }
                .keyboardShortcut(.defaultAction)
        case .done:
            Button { model.closeExport() } label: { Text(ShellText.annotations("ann.done")) }
                .keyboardShortcut(.defaultAction)
        case .failed:
            Button(role: .cancel) { model.closeExport() } label: { Text(ShellText.annotations("ann.cancel")) }
                .keyboardShortcut(.cancelAction)
            Button { Task { await model.loadPreview() } } label: { Text(ShellText.annotations("ann.tryAgain")) }
                .keyboardShortcut(.defaultAction)
        }
    }
}

/// A plain summary, then the file's lines: added in green with a plus, removed in red with a minus (the sign says it
/// too, so colour is never the only cue), unchanged lines dimmed.
struct DiffView: View {
    let preview: AnnotationsExportPreview

    private var added: Int { preview.lines.filter { $0.op == .add }.count }
    private var removed: Int { preview.lines.filter { $0.op == .remove }.count }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(summary).fontWeight(.medium)
            if !preview.unchanged {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        ForEach(Array(preview.lines.enumerated()), id: \.offset) { _, line in
                            DiffLine(line: line)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .frame(height: 240)
                .background(.background.secondary)
                .clipShape(RoundedRectangle(cornerRadius: 6))
                .overlay(RoundedRectangle(cornerRadius: 6).stroke(.separator))
                .accessibilityLabel(Text(ShellText.annotations("ann.diff.label")))
            }
        }
    }

    private var summary: LocalizedStringResource {
        if preview.unchanged { return ShellText.annotations("ann.diff.unchanged \(preview.path)") }
        if preview.currentText.isEmpty { return ShellText.annotations("ann.diff.new \(preview.path) \(added)") }
        return ShellText.annotations("ann.diff.changed \(preview.path) \(added) \(removed)")
    }
}

struct DiffLine: View {
    let line: ExportLine

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 6) {
            Text(sign).frame(width: 12).accessibilityHidden(true)
            Text(line.text.isEmpty ? " " : line.text).frame(maxWidth: .infinity, alignment: .leading)
        }
        .font(.system(.caption, design: .monospaced))
        .padding(.horizontal, 8)
        .padding(.vertical, 1)
        .foregroundStyle(line.op == .same ? .secondary : .primary)
        .background(background)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(label))
    }

    private var sign: String {
        switch line.op {
        case .add: "+"
        case .remove: "\u{2212}"
        default: ""
        }
    }

    private var background: Color {
        switch line.op {
        case .add: .green.opacity(0.18)
        case .remove: .red.opacity(0.18)
        default: .clear
        }
    }

    private var label: LocalizedStringResource {
        switch line.op {
        case .add: ShellText.annotations("ann.diff.line.added \(line.text)")
        case .remove: ShellText.annotations("ann.diff.line.removed \(line.text)")
        default: ShellText.annotations("ann.diff.line.same \(line.text)")
        }
    }
}

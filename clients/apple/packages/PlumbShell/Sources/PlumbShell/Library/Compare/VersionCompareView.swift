import PlumbClient
import SwiftUI

/// Compare Versions: two versions of one document, sections first, then lines side by side or inline.
struct VersionCompareView: View {
    enum Tab: String, CaseIterable, Identifiable {
        case sections, lines
        var id: String { rawValue }
    }

    enum Layout: String, CaseIterable, Identifiable {
        case sideBySide, inline
        var id: String { rawValue }
    }

    let model: ChangeReportModel
    let close: () -> Void
    @State private var tab: Tab = .sections
    @State private var layout: Layout = .sideBySide

    var body: some View {
        VStack(spacing: 0) {
            header
            Divider()
            content
            Divider()
            HStack {
                Spacer()
                Button { close() } label: { Text(VersionCompareText.resource("vc.done")) }
                    .keyboardShortcut(.defaultAction)
                    .help(VersionCompareText.plain("vc.done.help"))
            }
            .padding(12)
        }
        .frame(minWidth: 640, idealWidth: 760, minHeight: 440, idealHeight: 580)
        .task {
            model.start()
            await model.loadLines()
        }
        .onDisappear { model.stop() }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(verbatim: model.request.path).font(.title3.weight(.semibold))
            Text(verbatim: VersionCompareText.format(
                "vc.versions", ChangeReportText.short(model.request.fromCommit), ChangeReportText.short(model.request.toCommit)
            ))
            .foregroundStyle(.secondary)
            HStack {
                Picker(selection: $tab) {
                    ForEach(Tab.allCases) { tab in
                        Text(VersionCompareText.resource("vc.tab.\(tab.rawValue)")).help(VersionCompareText.plain("vc.tab.\(tab.rawValue).help")).tag(tab)
                    }
                } label: { Text(VersionCompareText.resource("vc.tabs.a11y")) }
                    .pickerStyle(.segmented).labelsHidden().fixedSize()
                Spacer()
                if tab == .lines {
                    Picker(selection: $layout) {
                        ForEach(Layout.allCases) { layout in
                            Text(VersionCompareText.resource("vc.layout.\(layout.rawValue)"))
                                .help(VersionCompareText.plain("vc.layout.\(layout.rawValue).help")).tag(layout)
                        }
                    } label: { Text(VersionCompareText.resource("vc.layout.a11y")) }
                        .pickerStyle(.segmented).labelsHidden().fixedSize()
                }
            }
        }
        .padding(16)
    }

    @ViewBuilder private var content: some View {
        switch model.phase {
        case .loading:
            VStack(spacing: 10) {
                ProgressView()
                Text(VersionCompareText.resource("vc.loading")).foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .accessibilityElement(children: .combine)
        case .unavailable:
            message("vc.unavailable", retry: false)
        case .failed:
            message("vc.failed", retry: true)
        case .ready:
            switch tab {
            case .sections: sections
            case .lines: lines
            }
        }
    }

    private func message(_ key: String, retry: Bool) -> some View {
        VStack(spacing: 10) {
            Text(VersionCompareText.resource(key)).multilineTextAlignment(.center).foregroundStyle(.secondary)
            if retry { Button { model.retry() } label: { Text(VersionCompareText.resource("vc.retry")) } }
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    // MARK: Sections

    @ViewBuilder private var sections: some View {
        let rows = VersionCompareRows.sections(report: model.report, lines: model.lines)
        if rows.isEmpty, model.linesPhase == .loading {
            ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if rows.isEmpty {
            Text(VersionCompareText.resource("vc.sections.empty"))
                .foregroundStyle(.secondary).padding(24).frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            List(rows) { row in
                HStack(spacing: 8) {
                    Image(systemName: symbol(row.mark)).foregroundStyle(color(row.mark)).frame(width: 16)
                    Text(verbatim: row.name)
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(Text(verbatim: VersionCompareText.format(key(row.mark), row.name)))
                .help(VersionCompareText.plain(key(row.mark) + ".word"))
            }
        }
    }

    private func symbol(_ mark: SectionMark) -> String {
        switch mark { case .added: "plus"; case .removed: "minus"; case .changed: "pencil" }
    }

    private func color(_ mark: SectionMark) -> Color {
        switch mark { case .added: .green; case .removed: .red; case .changed: .orange }
    }

    private func key(_ mark: SectionMark) -> String {
        switch mark { case .added: "vc.sections.added"; case .removed: "vc.sections.removed"; case .changed: "vc.sections.changed" }
    }

    // MARK: Lines

    @ViewBuilder private var lines: some View {
        switch model.linesPhase {
        case .loading:
            VStack(spacing: 10) {
                ProgressView()
                Text(VersionCompareText.resource("vc.lines.loading")).foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .failed:
            VStack(spacing: 10) {
                Text(VersionCompareText.resource("vc.failed")).foregroundStyle(.secondary)
                Button { Task { await model.loadLines() } } label: { Text(VersionCompareText.resource("vc.retry")) }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .ready, .unavailable:
            let changed = model.lines.filter { $0.kind != .context }
            if changed.isEmpty {
                Text(VersionCompareText.resource("vc.lines.empty")).foregroundStyle(.secondary).frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                List {
                    if layout == .sideBySide {
                        HStack(spacing: 12) {
                            Text(VersionCompareText.resource("vc.lines.before")).frame(maxWidth: .infinity, alignment: .leading)
                            Text(VersionCompareText.resource("vc.lines.after")).frame(maxWidth: .infinity, alignment: .leading)
                        }
                        .font(.caption.weight(.semibold)).foregroundStyle(.secondary).accessibilityHidden(true)
                        ForEach(VersionCompareRows.sideBySide(changed)) { row in sideRow(row) }
                    } else {
                        ForEach(Array(changed.enumerated()), id: \.offset) { _, line in inlineRow(line) }
                    }
                    if model.hasMoreLines {
                        Button { Task { await model.loadLines(more: true) } } label: { Text(VersionCompareText.resource("vc.lines.more")) }
                    }
                }
            }
        }
    }

    private func sideRow(_ row: SideRow) -> some View {
        HStack(alignment: .top, spacing: 12) {
            cell(row.old, tint: .red).frame(maxWidth: .infinity, alignment: .leading)
            cell(row.new, tint: .green).frame(maxWidth: .infinity, alignment: .leading)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: [
            row.old.map { VersionCompareText.plain("vc.lines.removed") + ": " + $0.text },
            row.new.map { VersionCompareText.plain("vc.lines.added") + ": " + $0.text },
        ].compactMap { $0 }.joined(separator: ". ")))
    }

    @ViewBuilder private func cell(_ line: LineChange?, tint: Color) -> some View {
        if let line {
            Text(verbatim: line.text).font(.body.monospaced()).textSelection(.enabled)
                .padding(.vertical, 1).padding(.horizontal, 4)
                .background(tint.opacity(0.12), in: RoundedRectangle(cornerRadius: 3))
        } else {
            Color.clear.frame(height: 1)
        }
    }

    private func inlineRow(_ line: LineChange) -> some View {
        let added = line.kind == .added
        let word = VersionCompareText.plain(added ? "vc.lines.added" : "vc.lines.removed")
        return HStack(alignment: .firstTextBaseline, spacing: 8) {
            Image(systemName: added ? "plus" : "minus").foregroundStyle(added ? Color.green : Color.red).frame(width: 14)
            Text(verbatim: line.text).font(.body.monospaced()).textSelection(.enabled)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: "\(word): \(line.text)"))
        .help(word)
    }
}

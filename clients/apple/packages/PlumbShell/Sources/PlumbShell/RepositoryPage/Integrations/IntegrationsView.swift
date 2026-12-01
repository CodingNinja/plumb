import PlumbClient
import PlumbDesign
import SwiftUI

/// The Integrations tab's content: each connection Plumb made in this repository (with Remove…), then what Plumb keeps.
struct IntegrationsView: View {
    let integrations: RepoIntegrations
    @Bindable var model: IntegrationsModel

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: DS.Space.l) {
                Text(IntegrationsText.string("integrations.intro"))
                    .font(.ds.body).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                if integrations.items.isEmpty {
                    Text(IntegrationsText.string("integrations.none"))
                        .font(.ds.body).foregroundStyle(.secondary)
                } else {
                    VStack(alignment: .leading, spacing: 0) {
                        ForEach(integrations.items, id: \.id) { item in
                            IntegrationRow(item: item) { model.beginRemoval(item) }
                            if item.id != integrations.items.last?.id { Divider() }
                        }
                    }
                }
                IndexFactsView(facts: integrations.index)
            }
            .padding(.vertical, DS.Space.s)
            .frame(maxWidth: 720, alignment: .leading)
        }
        .sheet(item: $model.removal) { removal in
            RemoveIntegrationSheet(removal: removal, model: model)
        }
    }
}

private func kindName(_ kind: RepoIntegrationKind) -> LocalizedStringResource {
    switch kind {
    case .hook: IntegrationsText.string("integrations.kind.hook")
    case .mcp: IntegrationsText.string("integrations.kind.mcp")
    case .cli: IntegrationsText.string("integrations.kind.cli")
    case .prePush: IntegrationsText.string("integrations.kind.prePush")
    default: IntegrationsText.string("integrations.kind.other")
    }
}

private func kindSymbol(_ kind: RepoIntegrationKind) -> String {
    switch kind {
    case .hook: "link"
    case .mcp: "wrench.and.screwdriver"
    case .cli: "terminal"
    case .prePush: "arrow.up.circle"
    default: "puzzlepiece.extension"
    }
}

private struct IntegrationRow: View {
    let item: RepoIntegrationItem
    let remove: () -> Void

    private var whoText: LocalizedStringResource {
        item.installedByPlumb
            ? IntegrationsText.string("integrations.by.plumb") : IntegrationsText.string("integrations.by.other")
    }

    private var removeHelp: LocalizedStringResource {
        if item.removable { return IntegrationsText.string("integrations.remove.help") }
        return item.installedByPlumb
            ? IntegrationsText.string("integrations.remove.help.cannot") : IntegrationsText.string("integrations.remove.help.other")
    }

    var body: some View {
        HStack(alignment: .top, spacing: DS.Space.m) {
            Image(systemName: kindSymbol(item.kind))
                .font(.title3).foregroundStyle(.secondary).frame(width: 26)
                .help(Text(kindName(item.kind)))
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Text(verbatim: item.title).font(.ds.headline)
                Text(verbatim: item.where).font(.ds.caption.monospaced()).foregroundStyle(.secondary)
                    .textSelection(.enabled)
                Text(verbatim: item.status).font(.ds.caption).foregroundStyle(.secondary)
                Text(whoText).font(.ds.caption).foregroundStyle(.secondary)
            }
            Spacer(minLength: DS.Space.m)
            Button { remove() } label: { Text(IntegrationsText.string("integrations.remove")) }
                .disabled(!item.removable)
                .help(Text(removeHelp))
        }
        .padding(.vertical, DS.Space.s)
        .accessibilityElement(children: .combine)
        .accessibilityLabel(Text(verbatim: "\(item.title). \(item.where). \(item.status)"))
    }
}

private struct IndexFactsView: View {
    let facts: RepoIndexFacts

    private func date(_ value: Date?) -> String {
        guard let value else { return String(localized: IntegrationsText.string("integrations.facts.never")) }
        return value.formatted(date: .abbreviated, time: .shortened)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(IntegrationsText.string("integrations.facts.title"))
                .font(.ds.headline).accessibilityAddTraits(.isHeader)
            Text(IntegrationsText.string("integrations.facts.intro"))
                .font(.ds.caption).foregroundStyle(.secondary)
            Grid(alignment: .leading, horizontalSpacing: DS.Space.l, verticalSpacing: DS.Space.xs) {
                fact("integrations.facts.snapshots", "\(facts.snapshots)")
                fact("integrations.facts.size", ByteCountFormatter.string(fromByteCount: facts.sizeBytes, countStyle: .file))
                fact("integrations.facts.checked", date(facts.lastReconciledAt))
                fact("integrations.facts.asOf", date(facts.asOf))
            }
        }
    }

    private func fact(_ key: String.LocalizationValue, _ value: String) -> some View {
        GridRow {
            Text(IntegrationsText.string(key)).font(.ds.body).foregroundStyle(.secondary)
            Text(verbatim: value).font(.ds.body)
        }
        .accessibilityElement(children: .combine)
    }
}

/// "Remove…": shows the lines that will go, then asks.
private struct RemoveIntegrationSheet: View {
    let removal: IntegrationsModel.Removal
    let model: IntegrationsModel

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(verbatim: removal.item.title).font(.ds.title3).accessibilityAddTraits(.isHeader)
            Text(verbatim: removal.item.where).font(.ds.caption.monospaced()).foregroundStyle(.secondary)
            content
            HStack {
                Spacer()
                Button { model.cancelRemoval() } label: { Text(IntegrationsText.string("integrations.cancel")) }
                    .keyboardShortcut(.cancelAction)
                if case .confirm = removal.step {
                    Button(role: .destructive) { model.confirmRemoval() } label: {
                        Text(IntegrationsText.string("integrations.confirm"))
                    }
                    .keyboardShortcut(.defaultAction)
                }
            }
        }
        .padding(DS.Space.l)
        .frame(minWidth: 460, idealWidth: 520)
    }

    @ViewBuilder private var content: some View {
        switch removal.step {
        case .previewing:
            HStack(spacing: DS.Space.s) {
                ProgressView().controlSize(.small)
                Text(IntegrationsText.string("integrations.sheet.previewing")).foregroundStyle(.secondary)
            }
        case .confirm(let diff):
            Text(IntegrationsText.string("integrations.sheet.message"))
                .fixedSize(horizontal: false, vertical: true)
            ScrollView {
                Text(verbatim: diff.isEmpty ? String(localized: IntegrationsText.string("integrations.sheet.nothing")) : diff)
                    .font(.system(.caption, design: .monospaced))
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(DS.Space.s)
            }
            .frame(maxHeight: 220)
            .background(.quaternary.opacity(0.4), in: RoundedRectangle(cornerRadius: 6))
            .accessibilityLabel(Text(IntegrationsText.string("integrations.sheet.diff.label")))
        case .removing:
            HStack(spacing: DS.Space.s) {
                ProgressView().controlSize(.small)
                Text(IntegrationsText.string("integrations.sheet.removing")).foregroundStyle(.secondary)
            }
        case .failed(let error):
            Text(IntegrationsText.string("integrations.sheet.failed")).fixedSize(horizontal: false, vertical: true)
            Text(error.copy).font(.ds.caption).foregroundStyle(.secondary)
        }
    }
}

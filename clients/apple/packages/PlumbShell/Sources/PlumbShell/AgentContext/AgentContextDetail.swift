import PlumbClient
import PlumbDesign
import SwiftUI

/// What one agent loads: each file in the order it reads them, with size, imports and the broken ones named.
struct AgentLoadDetail: View {
    let model: AgentContextModel
    let load: AgentLoad

    var body: some View {
        KnowledgeDetailFrame {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Text(verbatim: AgentWords.agent(load.agent)).font(Font.ds.title1).accessibilityAddTraits(.isHeader)
                Text(ShellText.agentContext("agentContext.tokens \(Int(load.row.tokensEst))")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                Text(ShellText.agentContext("agentContext.tokens.estimate")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                if let origin = load.inheritedFrom {
                    Text(ShellText.agentContext("agentContext.inherited \(AgentWords.folder(origin))")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                }
            }
            VStack(alignment: .leading, spacing: DS.Space.s) {
                TodayLayerHeading(title: AgentWords.string("agentContext.detail.readsInOrder"))
                ForEach(Array(load.row.entries.enumerated()), id: \.offset) { index, entry in
                    entryView(index: index, entry: entry)
                }
            }
        }
    }

    private func entryView(index: Int, entry: StackEntry) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Text(verbatim: "\(index + 1)").font(Font.ds.captionMono).foregroundStyle(Color.ds.labelTertiary)
                Text(verbatim: entry.path).font(Font.ds.bodyEmph).lineLimit(1).truncationMode(.middle)
                Spacer(minLength: DS.Space.s)
                Text(ShellText.agentContext("agentContext.tokens \(Int(entry.tokensEst))")).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).monospacedDigit()
            }
            ForEach(entry.imports, id: \.self) { path in
                let broken = entry.brokenImports.contains(path)
                HStack(spacing: DS.Space.xsPlus) {
                    Image(systemName: broken ? "exclamationmark.triangle" : "arrow.turn.down.right")
                        .foregroundStyle(broken ? Color.ds.signalWatch : Color.ds.labelTertiary).accessibilityHidden(true)
                    Text(verbatim: path).font(Font.ds.captionMono).lineLimit(1).truncationMode(.middle)
                    if broken { Text(ShellText.agentContext("agentContext.import.broken")).font(Font.ds.caption).foregroundStyle(Color.ds.signalWatch) }
                }
                .padding(.leading, DS.Space.l)
                .accessibilityElement(children: .combine)
            }
            if let request = model.openRequest(path: entry.path, docUID: entry.docUID, line: nil), let opening = model.documentOpening {
                Button { opening(request) } label: { Text(ShellText.findings("findings.action.show")) }
                    .buttonStyle(.link).padding(.leading, DS.Space.l)
            }
        }
    }
}

/// One rule in full.
struct DirectiveDetail: View {
    let model: AgentContextModel
    let row: DirectiveRow

    var body: some View {
        KnowledgeDetailFrame {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                DSPill(AgentWords.modality(row.modality), variant: .outline, tint: Color.ds.accent, compact: true)
                Text(verbatim: row.text).font(Font.ds.title3).accessibilityAddTraits(.isHeader)
            }
            if row.isAbsolute {
                Label { Text(ShellText.agentContext("agentContext.absolute.detail")) } icon: { Image(systemName: "exclamationmark.circle") }
                    .font(Font.ds.callout).foregroundStyle(Color.ds.signalWatch)
            }
            VStack(alignment: .leading, spacing: DS.Space.s) {
                field("agentContext.detail.appliesTo", AgentWords.appliesTo(row.scopeGlob))
                field("agentContext.detail.agents", AgentWords.agents(row.agents))
                field("agentContext.detail.about", row.subject)
                field("agentContext.detail.writtenBy", AgentWords.origin(row.origin))
                field("agentContext.detail.where", KnowledgeText.place(path: row.sourcePath, line: row.line))
                field("agentContext.detail.rule", row.ruleID.map { KnowledgeText.words(($0.split(separator: "@").first.map(String.init) ?? $0).replacingOccurrences(of: ".", with: " ")) })
            }
            if let path = row.sourcePath, let request = model.openRequest(path: path, docUID: row.docUID, line: row.line), let opening = model.documentOpening {
                Button { opening(request) } label: { Label { Text(ShellText.findings("findings.action.show")) } icon: { Image(systemName: "doc.text") } }
            }
        }
    }

    @ViewBuilder private func field(_ key: String.LocalizationValue, _ value: String?) -> some View {
        if let value, !value.isEmpty {
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(ShellText.agentContext(key)).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
                Text(verbatim: value).font(Font.ds.body)
            }
        }
    }
}

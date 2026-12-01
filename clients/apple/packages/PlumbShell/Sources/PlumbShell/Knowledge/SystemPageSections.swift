import PlumbClient
import PlumbDesign
import SwiftUI

@MainActor func copyToPasteboard(_ text: String) {
    NSPasteboard.general.clearContents()
    NSPasteboard.general.setString(text, forType: .string)
}

/// The capsule's Markdown, exactly as an agent receives it, with Copy.
struct CapsulePreview: View {
    @Environment(\.wordRegister) private var register
    let markdown: String
    let copy: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            ScrollView {
                Text(verbatim: markdown)
                    .font(Font.ds.captionMono)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            HStack {
                Spacer()
                Button(action: copy) { Text(verbatim: CommandText.copyForAI(register: register)) }
                    .keyboardShortcut(.defaultAction)
            }
        }
        .padding(DS.Space.l)
        .frame(width: 480, height: 420)
    }
}

/// Connections (APP_DESIGN 4.5.5, the v1 graph): everything the system is joined to, as a grouped outline: documents
/// by how close they are, code, decisions, ideas, and what the source of truth replaces. It is also the accessible
/// form of the Map.
struct SystemConnectionsSheet: View {
    let result: SystemsGetResult
    let open: SystemOpen?
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(ShellText.knowledge("knowledge.system.connections.title \(result.system.title)"))
                .font(Font.ds.title3)
                .padding(DS.Space.l)
            List {
                ForEach(["direct", "structural", "related"], id: \.self) { tier in
                    let docs = result.documents.filter { tier == "related" ? ($0.tier != "direct" && $0.tier != "structural") : $0.tier == tier }
                    if !docs.isEmpty {
                        Section { ForEach(docs, id: \.docUID) { d in row(d.path ?? d.docUID, detail: d.reason.map(KnowledgeText.memberReason)) } } header: {
                            Text(verbatim: KnowledgeText.tier(tier))
                        }
                    }
                }
                if let code = result.code, !code.isEmpty {
                    Section(String(localized: ShellText.knowledge("knowledge.system.code"))) { ForEach(code, id: \.symbol) { c in row(c.symbol, detail: c.path) } }
                }
                if !result.decisions.isEmpty {
                    Section(String(localized: ShellText.knowledge("knowledge.systems.decisions"))) {
                        ForEach(result.decisions, id: \.key) { d in row(d.title, detail: KnowledgeText.decisionStatus(d.status)) }
                    }
                }
                if !result.ideas.isEmpty {
                    Section(String(localized: ShellText.knowledge("knowledge.system.ideas"))) {
                        ForEach(result.ideas, id: \.key) { i in row(i.title, detail: KnowledgeText.ideaStatus(i.status)) }
                    }
                }
                if let replaced = result.sourceOfTruth?.supersedes, !replaced.isEmpty {
                    Section(String(localized: ShellText.knowledge("knowledge.system.connections.replaces"))) { ForEach(replaced, id: \.self) { row($0, detail: nil) } }
                }
            }
            .listStyle(.inset(alternatesRowBackgrounds: true))
            HStack {
                Spacer()
                Button { dismiss() } label: { Text(ShellText.knowledge("knowledge.system.done")) }
                    .keyboardShortcut(.defaultAction)
            }
            .padding(DS.Space.l)
        }
        .frame(minWidth: 520, idealWidth: 560, minHeight: 420, idealHeight: 520)
    }

    private func row(_ title: String, detail: String?) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            Text(verbatim: title).lineLimit(1).truncationMode(.middle)
            if let detail { Text(verbatim: detail).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary) }
        }
        .accessibilityElement(children: .combine)
    }
}

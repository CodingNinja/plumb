import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI

/// The words behind the picture. For a connection: what it says and up to five of the references it comes from, each one
/// opening its document. For a system: what it connects to, each connection one click from its own evidence, and a button
/// that opens the system's page. Everything here is also what VoiceOver reads.
struct SystemsMapPanel: View {
    @Environment(\.wordRegister) private var register
    let selection: MapSelection
    let layout: MapLayout
    let documentOpening: DocumentOpening?
    let repoID: String
    let open: (String) -> Void
    let select: (MapSelection) -> Void
    let close: () -> Void

    private static let connectionRows = 12

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(alignment: .firstTextBaseline) {
                ScrollView { content.frame(maxWidth: .infinity, alignment: .leading) }
                    .scrollBounceBehavior(.basedOnSize)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxHeight: 380)
                Button(action: close) {
                    Label { Text(SystemsMapText.resource("systems.map.panel.close")) } icon: { Image(systemName: "xmark.circle.fill") }
                        .labelStyle(.iconOnly)
                }
                .buttonStyle(.borderless)
                .foregroundStyle(Color.ds.labelSecondary)
                .help(Text(SystemsMapText.resource("systems.map.panel.close.help")))
            }
        }
        .padding(DS.Space.m)
        .frame(width: 330, alignment: .leading)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous).strokeBorder(Color.ds.separator))
        .accessibilityElement(children: .contain)
    }

    @ViewBuilder private var content: some View {
        switch selection {
        case let .connection(id) where layout.edges.indices.contains(id): connection(layout.edges[id])
        case let .system(index) where layout.nodes.indices.contains(index): system(layout.nodes[index])
        default: EmptyView()
        }
    }

    // MARK: A connection

    private func connection(_ edge: MapEdge) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(verbatim: edge.label).font(Font.ds.callout.weight(.semibold)).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            Text(SystemsMapText.resource("systems.map.panel.count \(edge.count)"))
                .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).monospacedDigit()
            if edge.evidence.isEmpty {
                Text(SystemsMapText.resource("systems.map.panel.evidence.none")).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            } else {
                Text(SystemsMapText.resource("systems.map.panel.evidence.heading"))
                    .font(Font.ds.caption.weight(.medium)).foregroundStyle(Color.ds.labelSecondary).padding(.top, DS.Space.xs)
                ForEach(Array(edge.evidence.enumerated()), id: \.offset) { _, item in evidenceRow(item) }
                if edge.count > edge.evidence.count {
                    Text(SystemsMapText.resource("systems.map.panel.evidence.more \(edge.count - edge.evidence.count)"))
                        .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).monospacedDigit()
                }
            }
        }
    }

    @ViewBuilder private func evidenceRow(_ item: SystemGraphEvidence) -> some View {
        let request = openRequest(for: item)
        let label = HStack(alignment: .firstTextBaseline, spacing: DS.Space.xsPlus) {
            Image(systemName: "doc.text").foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
            Text(verbatim: item.text).font(Font.ds.caption).multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        if let request, let documentOpening {
            Button { documentOpening(request) } label: { label }
                .buttonStyle(.plain)
                .help(Text(SystemsMapText.resource("systems.map.panel.evidence.help")))
                .accessibilityHint(Text(SystemsMapText.resource("systems.map.panel.evidence.help")))
        } else {
            label.foregroundStyle(Color.ds.labelPrimary)
        }
    }

    private func openRequest(for item: SystemGraphEvidence) -> DocumentOpening.Request? {
        guard documentOpening != nil, let uid = item.docUID, !uid.isEmpty, let path = item.docPath, !path.isEmpty else { return nil }
        return DocumentOpening.Request(
            repoID: repoID, docUID: uid, path: path, evidence: (item.line ?? 0) > 0 ? EvidenceTarget(lineStart: Int(item.line ?? 0)) : nil
        )
    }

    // MARK: A system

    private func system(_ node: MapNode) -> some View {
        let edgeIDs = layout.edgesOfNode[node.id]
        return VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(verbatim: node.title).font(Font.ds.callout.weight(.semibold)).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            Button { open(node.key) } label: { Text(SystemsMapText.resource("systems.map.panel.open \(node.title)")) }
                .help(Text(SystemsMapText.resource(register == .plain ? "systems.plain.map.panel.open.help" : "systems.map.panel.open.help")))
            if edgeIDs.isEmpty {
                Text(SystemsMapText.resource(register == .plain ? "systems.plain.map.panel.none" : "systems.map.panel.none")).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            } else {
                Text(SystemsMapText.resource("systems.map.panel.connections.heading"))
                    .font(Font.ds.caption.weight(.medium)).foregroundStyle(Color.ds.labelSecondary).padding(.top, DS.Space.xs)
                ForEach(edgeIDs.prefix(Self.connectionRows), id: \.self) { id in
                    Button { select(.connection(id)) } label: {
                        HStack(alignment: .firstTextBaseline, spacing: DS.Space.xsPlus) {
                            Image(systemName: layout.edges[id].from == node.id ? "arrow.right" : "arrow.left")
                                .foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
                            Text(verbatim: layout.edges[id].label).font(Font.ds.caption).multilineTextAlignment(.leading)
                                .fixedSize(horizontal: false, vertical: true)
                            Spacer(minLength: 0)
                        }
                    }
                    .buttonStyle(.plain)
                    .help(Text(SystemsMapText.resource("systems.map.panel.connection.help")))
                }
                if edgeIDs.count > Self.connectionRows {
                    Text(SystemsMapText.resource("systems.map.panel.connections.more \(edgeIDs.count - Self.connectionRows)"))
                        .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).monospacedDigit()
                }
            }
        }
    }
}

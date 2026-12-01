import PlumbClient
import PlumbDesign
import SwiftUI

/// The Links tab: the Connections outline (APP_DESIGN 4.5.9). A native List, so VoiceOver gets rows and groups;
/// direction sections, a disclosure per kind, the tier shown through the basis mark. Paged by cursor.
struct InspectorLinksView: View {
    let state: InspectorListState<Connection>
    var openDocument: ((String) -> Void)?
    let loadMore: () -> Void
    let retry: () -> Void

    var body: some View {
        switch state.phase {
        case .loading:
            InspectorCaption(InspectorText.string("links.loading", "Reading links…"))
        case let .failed(error):
            InspectorFailure(error: error, retry: retry)
        case .loaded:
            if state.items.isEmpty {
                InspectorEmpty(
                    symbol: DS.Symbol.Sidebar.map,
                    title: InspectorText.string("links.empty.title", "No links yet"),
                    message: InspectorText.string("links.empty.message", "Nothing links to this document, and it links to nothing Plumb can follow.")
                )
            } else {
                outline
            }
        }
    }

    private var groups: InspectorConnectionGroups { InspectorConnectionGroups(state.items) }

    private var outline: some View {
        List {
            ForEach(groups.directions) { direction in
                Section {
                    ForEach(direction.kinds) { kind in
                        InspectorKindGroup(group: kind) { row($0) }
                    }
                } header: {
                    Text(verbatim: direction.title)
                        .font(Font.ds.sectionLabel)
                        .foregroundStyle(Color.ds.labelSecondary)
                        .accessibilityAddTraits(.isHeader)
                }
            }
            if state.hasMore {
                InspectorMoreFooter(isLoading: state.isLoadingMore, loadMore: loadMore)
            }
        }
        .listStyle(.plain)
        .scrollContentBackground(.hidden)
        .accessibilityLabel(InspectorText.string("links.list", "Links"))
    }

    @ViewBuilder
    private func row(_ entry: InspectorConnectionGroups.Entry) -> some View {
        let content = HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
            entry.symbol.image
                .font(Font.ds.caption)
                .foregroundStyle(Color.ds.labelSecondary)
                .frame(width: DS.Space.l)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: entry.title)
                    .font(Font.ds.callout)
                    .foregroundStyle(entry.broken ? Color.ds.signalAct : Color.ds.labelPrimary)
                    .strikethrough(false)
                    .lineLimit(2)
                if let detail = entry.detail {
                    Text(verbatim: detail).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).lineLimit(1).truncationMode(.middle)
                }
            }
            Spacer(minLength: DS.Space.xs)
            DSBasisMark(entry.basis)
        }
        .contentShape(Rectangle())
        .help(entry.tierWord)
        .contextMenu {
            if let open = openDocument, let docUID = entry.docUID {
                Button(InspectorText.string("link.menu.open", "Open")) { open(docUID) }
            }
            Button(InspectorText.string("link.menu.copyTitle", "Copy Title")) { copy(entry.title) }
        }
        if let open = openDocument, let docUID = entry.docUID {
            Button { open(docUID) } label: { content }
                .buttonStyle(.plain)
                .accessibilityLabel(entry.spoken)
                .accessibilityHint(InspectorText.string("links.openHint", "Opens the document"))
        } else {
            content
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(entry.spoken)
                .accessibilityAddTraits(.isStaticText)
        }
    }
}

/// One kind's disclosure (open at first): its title, its count, its rows.
private struct InspectorKindGroup<Row: View>: View {
    let group: InspectorConnectionGroups.KindGroup
    let row: (InspectorConnectionGroups.Entry) -> Row
    @State private var expanded = true

    var body: some View {
        DisclosureGroup(isExpanded: $expanded) {
            ForEach(group.entries) { entry in row(entry) }
        } label: {
            HStack {
                Text(verbatim: group.title).font(Font.ds.bodyEmph)
                Spacer(minLength: DS.Space.xs)
                Text(verbatim: "\(group.entries.count)")
                    .font(Font.ds.caption).monospacedDigit().foregroundStyle(Color.ds.labelTertiary)
            }
            .accessibilityElement(children: .combine)
        }
    }
}

private func copy(_ text: String) {
    ReaderInspectorActions.copyToPasteboard(text)
}

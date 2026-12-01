import AppKit
import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI

private typealias Doc = WireDocumentRow
/// The List and Folders views of Documents: one native `Table`. List is flat or in collapsible sections; Folders is
/// the repository's folder outline with disclosure triangles and a document count on every folder. The column
/// headers sort (the order is the screen's, kept in the model), and the header's context menu shows and hides
/// columns, remembered per window.
struct DocumentsTableView: View {
    let layout: DocumentsLayout
    @Binding var options: DocumentsViewOptions
    @Binding var selection: Set<String>
    @Binding var collapsed: Set<String>
    @Binding var customization: TableColumnCustomization<DocumentNode>
    let actions: DocumentActions

    private var sortOrder: Binding<[KeyPathComparator<DocumentNode>]> {
        Binding {
            let order: SortOrder = options.ascending ? .forward : .reverse
            return switch options.sortKey {
            case .title: [KeyPathComparator(\DocumentNode.title, order: order)]
            case .lastChanged: [KeyPathComparator(\DocumentNode.changedSortKey, order: order)]
            case .kind: [KeyPathComparator(\DocumentNode.intentRank, order: order)]
            case .trust: [KeyPathComparator(\DocumentNode.trustRank, order: order)]
            case .freshness: [KeyPathComparator(\DocumentNode.freshnessRank, order: order)]
            case .size: [KeyPathComparator(\DocumentNode.sizeBytes, order: order)]
            }
        } set: { comparators in
            guard let first = comparators.first else { return }
            let key: DocumentSortKey? = switch first.keyPath {
            case \DocumentNode.title: .title
            case \DocumentNode.changedSortKey: .lastChanged
            case \DocumentNode.intentRank: .kind
            case \DocumentNode.trustRank: .trust
            case \DocumentNode.freshnessRank: .freshness
            case \DocumentNode.sizeBytes: .size
            default: nil
            }
            guard let key else { return }
            options.sortKey = key
            options.ascending = first.order == .forward
        }
    }

    var body: some View {
        let actions = actions
        Group {
            switch options.mode {
            case .folders:
                Table(layout.tree, children: \.children, selection: $selection, sortOrder: sortOrder, columnCustomization: $customization) {
                    columns
                }
            default:
                if layout.showsHeaders {
                    Table(of: DocumentNode.self, selection: $selection, sortOrder: sortOrder, columnCustomization: $customization) {
                        columns
                    } rows: {
                        ForEach(layout.groups) { group in
                            Section(isExpanded: expanded(group.id)) {
                                ForEach(group.rows) { row in TableRow(DocumentNode(row: row)).itemProvider { fileProvider(row.docUID) } }
                            } header: {
                                HStack(spacing: 6) {
                                    Text(verbatim: group.title).fontWeight(.semibold)
                                    Text(group.count, format: .number).monospacedDigit().foregroundStyle(.secondary)
                                    if !group.subtitle.isEmpty {
                                        Text(verbatim: group.subtitle)
                                            .font(.subheadline)
                                            .foregroundStyle(.secondary)
                                            .lineLimit(1)
                                            .truncationMode(.tail)
                                    }
                                }
                                .help(group.subtitle)
                                .accessibilityElement(children: .combine)
                            }
                        }
                    }
                } else {
                    Table(of: DocumentNode.self, selection: $selection, sortOrder: sortOrder, columnCustomization: $customization) {
                        columns
                    } rows: {
                        ForEach(layout.groups.first?.rows ?? []) { row in TableRow(DocumentNode(row: row)).itemProvider { fileProvider(row.docUID) } }
                    }
                }
            }
        }
        .contextMenu(forSelectionType: String.self) { ids in
            DocumentContextMenu(ids: ids.filter { !$0.hasPrefix("folder:") }, actions: actions)
        } primaryAction: { ids in
            let documents = ids.filter { !$0.hasPrefix("folder:") }
            if actions.canOpen, !documents.isEmpty { actions.open(documents, nil) }
        }
        .modifier(DocumentOpenKeys(selection: selection.filter { !$0.hasPrefix("folder:") }, actions: actions))
        .onKeyPress(.space, phases: .down) { _ in
            guard selection.count == 1, let id = selection.first, let quickLook = actions.quickLook, !id.hasPrefix("folder:") else { return .ignored }
            quickLook(id)
            return .handled
        }
    }

    /// What dragging a row out gives Finder, Mail or another app: the document's file (nothing without a local checkout).
    private func fileProvider(_ id: String) -> NSItemProvider? {
        actions.fileURL(id).flatMap { NSItemProvider(contentsOf: $0) }
    }

    private func expanded(_ id: String) -> Binding<Bool> {
        Binding(
            get: { !collapsed.contains(id) },
            set: { open in
                if open { collapsed.remove(id) } else { collapsed.insert(id) }
            }
        )
    }

    // MARK: Columns

    @TableColumnBuilder<DocumentNode, KeyPathComparator<DocumentNode>>
    private var columns: some TableColumnContent<DocumentNode, KeyPathComparator<DocumentNode>> {
        TableColumn(Text(ShellText.library("library.documents.column.title")), value: \.title) { node in
            TitleCell(node: node, summaryLines: options.summaryLines)
        }
        .width(min: 180, ideal: 300)
        .customizationID("title")
        .disabledCustomizationBehavior(.visibility)
        TableColumn(Text(ShellText.library("library.documents.column.path")), value: \.path) { node in
            Text(verbatim: node.path).foregroundStyle(.secondary).lineLimit(1).truncationMode(.head)
        }
        .width(min: 100, ideal: 240)
        .customizationID("path")
        TableColumn(Text(ShellText.library("library.documents.column.intent")), value: \.intentRank) { node in
            Text(verbatim: node.kindText)
        }
        .width(min: 80, ideal: 120)
        .customizationID("kind")
        TableColumn(Text(ShellText.library("library.documents.column.trust")), value: \.trustRank) { node in
            Text(verbatim: node.trustText)
        }
        .width(min: 80, ideal: 120)
        .customizationID("trust")
        TableColumn(Text(ShellText.library("library.documents.column.freshness")), value: \.freshnessRank) { node in
            FreshnessCell(row: node.row)
        }
        .width(min: 80, ideal: 110)
        .customizationID("freshness")
        TableColumn(Text(ShellText.library("library.documents.column.validity")), value: \.validityText) { node in
            ValidityCell(row: node.row)
        }
        .width(min: 80, ideal: 120)
        .customizationID("validity")
        .defaultVisibility(.hidden)
        TableColumn(Text(ShellText.library("library.documents.column.changed")), value: \.changedSortKey) { node in
            if let date = node.row?.lastChangedAt {
                Text(verbatim: DocumentChangedText.string(date))
            }
        }
        .width(min: 80, ideal: 110)
        .customizationID("changed")
        TableColumn(Text(ShellText.library("library.documents.column.words")), value: \.wordsSortKey) { node in
            if let words = node.row?.words {
                Text(words, format: .number).monospacedDigit().foregroundStyle(.secondary)
            }
        }
        .width(min: 50, ideal: 70)
        .customizationID("words")
        .defaultVisibility(.hidden)
        TableColumn(Text(ShellText.library("library.documents.column.size")), value: \.sizeBytes) { node in
            if node.row != nil {
                Text(node.sizeBytes, format: .byteCount(style: .file)).monospacedDigit().foregroundStyle(.secondary)
            }
        }
        .width(min: 50, ideal: 80)
        .customizationID("size")
        .defaultVisibility(.hidden)
        TableColumn(Text(ShellText.library("library.documents.column.author")), value: \.authorText) { node in
            Text(verbatim: node.authorText)
        }
        .width(min: 70, ideal: 120)
        .customizationID("author")
    }
}

private extension DocumentNode {
    var validityText: String { row?.validityText ?? "" }
}

private struct TitleCell: View {
    let node: DocumentNode
    let summaryLines: Int

    var body: some View {
        if let row = node.row {
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                Image(systemName: "doc.text").foregroundStyle(.secondary).accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: row.title)
                    if summaryLines > 0, let summary = row.summary, !summary.isEmpty {
                        Text(verbatim: summary).font(.callout).foregroundStyle(.secondary).lineLimit(summaryLines)
                    }
                }
            }
        } else {
            HStack(spacing: 6) {
                Image(systemName: "folder").foregroundStyle(.secondary).accessibilityHidden(true)
                Text(verbatim: node.title)
                Text(node.count, format: .number).monospacedDigit().foregroundStyle(.secondary)
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Text(verbatim: "\(node.title), \(String(localized: ShellText.window("window.count.documents \(node.count)")))"))
        }
    }
}

/// Health as its symbol and its shared phrase (the symbol's shape carries it without colour). A document Plumb has
/// not checked says "Not checked yet" rather than showing an empty cell.
private struct FreshnessCell: View {
    let row: Doc?

    var body: some View {
        if let row {
            let band = row.freshness.map(DSFreshnessBand.init) ?? .unknown
            let seal = row.validity.map(DSValidity.init)
            HealthLabel(HealthWords.phrase(freshness: band, validity: seal))
        }
    }
}

/// Validity as its seal and its word.
private struct ValidityCell: View {
    let row: Doc?

    var body: some View {
        if let state = row?.validity.map(DSValidity.init), state != .unknown {
            HStack(spacing: 6) {
                ValidityMark(state)
                Text(verbatim: state.word)
            }
        }
    }
}

/// When a document changed, as Finder's Date Modified says it: "Today at 14:20", "Yesterday at 09:05", else the date.
enum DocumentChangedText {
    static func string(_ date: Date, now: Date = .now, calendar: Calendar = .current) -> String {
        let time = date.formatted(.dateTime.hour().minute())
        if calendar.isDate(date, inSameDayAs: now) { return String(localized: ShellText.library("library.documents.changed.today \(time)")) }
        if let yesterday = calendar.date(byAdding: .day, value: -1, to: now), calendar.isDate(date, inSameDayAs: yesterday) {
            return String(localized: ShellText.library("library.documents.changed.yesterday \(time)"))
        }
        return date.formatted(.dateTime.year().month(.abbreviated).day())
    }
}

import PlumbClient
import SwiftUI

/// The loading, failure and empty states every basic list screen shares, then the screen's table and, under it, the
/// selected row's text. "Load more" sits under the table while the daemon has another page.
struct KnowledgeListFrame<Row: Hashable & Sendable, Content: View, Detail: View>: View {
    let model: KnowledgeListModel<Row>
    let emptyTitle: LocalizedStringResource
    let symbolName: String
    let selected: ListEntry<Row>?
    @ViewBuilder let content: () -> Content
    @ViewBuilder let detail: (Row) -> Detail

    var body: some View {
        switch model.phase {
        case .loading:
            StateView.loading()
        case let .failed(error):
            StateView.failure(error) { model.retry() }
        case .ready:
            if model.entries.isEmpty {
                LibraryEmptyView(title: emptyTitle, symbolName: symbolName)
            } else {
                VStack(spacing: 0) {
                    content()
                    footer
                    if let selected {
                        Divider()
                        ScrollView {
                            VStack(alignment: .leading, spacing: 8) { detail(selected.row) }
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(12)
                                .textSelection(.enabled)
                        }
                        .frame(maxHeight: 240)
                    }
                }
            }
        }
    }

    @ViewBuilder private var footer: some View {
        if model.hasMore || model.moreFailure != nil {
            HStack {
                if model.moreFailure != nil {
                    Text(ShellText.knowledge("knowledge.moreFailed")).foregroundStyle(.secondary)
                }
                Button { Task { await model.loadMore() } } label: { Text(ShellText.knowledge("knowledge.loadMore")) }
                    .disabled(model.isLoadingMore)
            }
            .padding(8)
        }
    }
}

/// A labelled paragraph of a row's text; nothing when the daemon sent none.
struct KnowledgeField: View {
    let label: LocalizedStringResource
    let value: String?

    var body: some View {
        if let value, !value.isEmpty {
            VStack(alignment: .leading, spacing: 2) {
                Text(label).font(.caption).foregroundStyle(.secondary)
                Text(verbatim: value)
            }
        }
    }
}

/// The entry the table's selection names, if it is still in the list.
@MainActor private func selected<Row>(_ model: KnowledgeListModel<Row>, _ selection: Set<Int>) -> ListEntry<Row>? {
    guard selection.count == 1, let id = selection.first else { return nil }
    return model.entries.first { $0.id == id }
}

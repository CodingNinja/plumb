import PlumbClient
import PlumbDesign
import SwiftUI

/// The History tab: the commits that touched the document, newest first. "View at this commit" asks the app to open
/// that version on the archival background. Change Report and Compare arrive in M7b and are not drawn.
struct InspectorHistoryView: View {
    let state: InspectorListState<InspectorHistoryRow>
    var viewAtCommit: ((String) -> Void)?
    let loadMore: () -> Void
    let retry: () -> Void

    var body: some View {
        switch state.phase {
        case .loading:
            InspectorCaption(InspectorText.string("history.loading", "Reading history…"))
        case let .failed(error):
            InspectorFailure(error: error, retry: retry)
        case .loaded:
            if state.items.isEmpty {
                InspectorEmpty(
                    symbol: DS.Symbol.Sidebar.timeline,
                    title: InspectorText.string("history.empty.title", "No commits yet"),
                    message: InspectorText.string("history.empty.message", "This document has not been committed, so there is no history to show.")
                )
            } else {
                list
            }
        }
    }

    private var list: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            ForEach(state.items) { row in
                commit(row)
                Divider()
            }
            if state.hasMore {
                InspectorMoreFooter(isLoading: state.isLoadingMore, loadMore: loadMore)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(InspectorText.string("history.list", "Commits"))
    }

    private func commit(_ row: InspectorHistoryRow) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
                DS.Symbol.Provenance.commit.image.font(Font.ds.badge).foregroundStyle(Color.ds.labelTertiary).accessibilityHidden(true)
                Text(verbatim: row.short).font(Font.ds.codeUI).foregroundStyle(Color.ds.labelPrimary)
                if let change = row.change {
                    Text(verbatim: change).font(Font.ds.badge).foregroundStyle(Color.ds.labelSecondary)
                }
                Spacer(minLength: DS.Space.xs)
                Text(verbatim: row.added).font(Font.ds.captionMono).foregroundStyle(Color.ds.signalOk)
                Text(verbatim: row.removed).font(Font.ds.captionMono).foregroundStyle(Color.ds.signalAct)
            }
            Text(verbatim: row.summary)
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelPrimary)
                .lineLimit(2)
            HStack(spacing: DS.Space.xs) {
                InspectorActorGlyph(actor: row.actor)
                Text(verbatim: "\(row.actorText) \u{00B7} \(row.when)").font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
            if row.isCurrent {
                Text(verbatim: InspectorText.string("history.current", "Current version"))
                    .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            } else if let view = viewAtCommit {
                Button(InspectorText.string("history.viewAt", "View at this commit")) { view(row.commit) }
                    .inspectorLinkStyle().font(Font.ds.caption)
            }
        }
        .padding(.vertical, DS.Space.xxs)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(row.spoken)
    }
}

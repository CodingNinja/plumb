import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI

/// The shell of the three designed screens: the list on the left, the selected row's page on the right, and the
/// loading, failure and empty states the basic screens already share. `controls` sit in a bar above the list (none:
/// the screen puts its controls in the toolbar). The split is AppKit's (`HSplitView` is an `NSSplitView`): both panes
/// resize freely down to a minimum, with no fixed ideal widths (KNW-06).
struct KnowledgeSplitScreen<Row: Hashable & Sendable, Controls: View, ListPane: View, DetailPane: View>: View {
    let model: KnowledgeListModel<Row>
    let emptyTitle: LocalizedStringResource
    let emptyMessage: LocalizedStringResource
    let symbolName: String
    /// Where the divider starts; the person drags it from there (Systems' table has more columns than the others).
    var listIdealWidth: CGFloat = 420
    @ViewBuilder let controls: () -> Controls
    @ViewBuilder let list: () -> ListPane
    @ViewBuilder let detail: () -> DetailPane

    var body: some View {
        switch model.phase {
        case .loading:
            if let indexing = model.indexing { KnowledgeIndexingView(indexing: indexing) } else { StateView.loading() }
        case let .failed(error):
            StateView.failure(error) { model.retry() }
        case .ready:
            if model.entries.isEmpty, let indexing = model.indexing {
                KnowledgeIndexingView(indexing: indexing)
            } else if model.entries.isEmpty {
                StateView.empty(symbol: symbolName, title: emptyTitle, message: emptyMessage)
            } else {
                HSplitView {
                    VStack(spacing: 0) {
                        if Controls.self != EmptyView.self {
                            controls()
                                .padding(.horizontal, DS.Space.m)
                                .padding(.vertical, DS.Space.s)
                            Divider()
                        }
                        list()
                        footer
                    }
                    .frame(minWidth: 280, idealWidth: listIdealWidth, maxWidth: .infinity)
                    detail()
                        .frame(minWidth: 360, maxWidth: .infinity)
                }
            }
        }
    }

    /// "Load more" only when the model did not read the rest itself (a failure part-way, or a very long list).
    @ViewBuilder private var footer: some View {
        if model.hasMore || model.moreFailure != nil {
            Divider()
            HStack {
                if model.moreFailure != nil {
                    Text(ShellText.knowledge("knowledge.moreFailed")).foregroundStyle(.secondary)
                }
                Button { Task { await model.loadMore() } } label: { Text(ShellText.knowledge("knowledge.loadMore")) }
                    .disabled(model.isLoadingMore)
            }
            .padding(DS.Space.s)
        }
    }
}

extension KnowledgeSplitScreen where Controls == EmptyView {
    init(
        model: KnowledgeListModel<Row>, emptyTitle: LocalizedStringResource, emptyMessage: LocalizedStringResource, symbolName: String,
        listIdealWidth: CGFloat = 420, @ViewBuilder list: @escaping () -> ListPane, @ViewBuilder detail: @escaping () -> DetailPane
    ) {
        self.init(
            model: model, emptyTitle: emptyTitle, emptyMessage: emptyMessage, symbolName: symbolName, listIdealWidth: listIdealWidth,
            controls: { EmptyView() }, list: list, detail: detail
        )
    }
}

/// The repository's first read is still running and the list has nothing yet: say so, with how far it has got, instead
/// of "nothing found" (quality bar 3).
struct KnowledgeIndexingView: View {
    let indexing: KnowledgeIndexing

    var body: some View {
        StateView.stillReading(message: ShellText.knowledge("knowledge.indexing.message"), progress: StateProgress(indexing))
    }
}

/// A list narrowed to nothing by the filters or the search: say so and offer to clear them (never a blank list).
struct KnowledgeNothingMatches: View {
    /// What was searched for; empty when only filters narrowed the list.
    var search = ""
    let clear: () -> Void
    /// Clears just the search (the empty state of a search says what was searched and offers Clear).
    var clearSearch: (() -> Void)?

    var body: some View {
        if !search.isEmpty, let clearSearch {
            SearchEmptyView(query: search, clear: clearSearch)
        } else {
            filtered
        }
    }

    private var filtered: some View {
        StateView.filtered(message: ShellText.knowledge("knowledge.filtered.message"), clear: clear)
    }
}

/// The pane to the right of a list: its content scrolls, and nothing selected says so.
struct KnowledgeDetailFrame<Content: View>: View {
    @ViewBuilder let content: () -> Content

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: DS.Space.l) { content() }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(DS.Space.l)
                .textSelection(.enabled)
        }
        .background(Color.ds.bgContent)
    }
}

struct KnowledgeNothingSelected: View {
    let title: LocalizedStringResource
    let symbolName: String

    var body: some View {
        ContentUnavailableView {
            Label { Text(title) } icon: { Image(systemName: symbolName) }
        }
        .symbolRenderingMode(.hierarchical)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.ds.bgContent)
    }
}

/// A word that says where a thing stands. Every state word has a tooltip (design/copy/finding-cards.md rule 7).
struct KnowledgeStatusPill: View {
    let title: String
    let help: String
    let tint: Color
    var filled = false

    var body: some View {
        DSPill(title, variant: filled ? .filled : .outline, tint: tint, compact: true)
            .help(help)
            .accessibilityLabel(title)
            .accessibilityHint(help)
    }
}

/// How the colour of a status reads: settled things neutral or green, things that need a second look amber.
enum KnowledgeTint {
    static func decision(_ status: String) -> Color {
        switch status {
        case "accepted": Color.ds.signalOk
        case "proposed", "deferred": Color.ds.signalWatch
        case "rejected", "superseded", "reverted": Color.ds.labelSecondary
        default: Color.ds.labelTertiary
        }
    }

    static func idea(_ status: String) -> Color {
        switch status {
        case "implemented": Color.ds.signalOk
        case "proposed", "exploring", "deferred", "open_question": Color.ds.signalWatch
        case "rejected", "abandoned": Color.ds.labelSecondary
        default: Color.ds.labelTertiary
        }
    }

    static func system(_ status: String) -> Color {
        switch status {
        case "implemented": Color.ds.signalOk
        case "planned": Color.ds.signalWatch
        default: Color.ds.labelSecondary
        }
    }

    static func coverage(_ coverage: String) -> Color {
        switch coverage {
        case "documented": Color.ds.signalOk
        case "thin": Color.ds.signalWatch
        default: Color.ds.signalAct
        }
    }
}

/// A heading and its text, nothing when the daemon sent none.
struct KnowledgeParagraph: View {
    let label: LocalizedStringResource
    let value: String?

    var body: some View {
        if let value, !value.isEmpty {
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(label).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
                Text(verbatim: value).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary)
            }
        }
    }
}

/// A line that opens a document in the reader. Absent, never disabled, when the host has no reader window.
struct KnowledgeOpenButton: View {
    let title: LocalizedStringResource
    let request: DocumentOpening.Request?
    let documentOpening: DocumentOpening?

    var body: some View {
        if let documentOpening, let request {
            Button { documentOpening(request) } label: { Label { Text(title) } icon: { Image(systemName: "doc.text") } }
                .buttonStyle(.link)
        }
    }
}

/// One line of a detail pane that names another thing and, when it can, selects it.
struct KnowledgeRefRow: View {
    let ref: KnowledgeRef
    let tint: Color
    let statusWord: String
    let select: ((String) -> Void)?

    var body: some View {
        HStack(spacing: DS.Space.s) {
            if let select {
                Button { select(ref.key) } label: { Text(verbatim: ref.title).multilineTextAlignment(.leading) }
                    .buttonStyle(.link)
            } else {
                Text(verbatim: ref.title)
            }
            Spacer(minLength: DS.Space.s)
            DSPill(statusWord, variant: .outline, tint: tint, compact: true)
        }
        .font(Font.ds.body)
    }
}

/// The reader request for a source: the document and, when the line is known, the lines to mark.
func knowledgeOpenRequest(repoID: String, docUID: String?, path: String?, line: Int64?) -> DocumentOpening.Request? {
    guard let docUID, !docUID.isEmpty, let path, !path.isEmpty else { return nil }
    return DocumentOpening.Request(
        repoID: repoID, docUID: docUID, path: path, evidence: line.map { EvidenceTarget(lineStart: Int($0)) }
    )
}

/// The note under a page for what its design has and this build does not show yet (no hiding unbuilt features): one
/// calm line (quality bar 7).
struct KnowledgeUnbuiltNote: View {
    let text: LocalizedStringResource

    var body: some View {
        Text(text).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
    }
}

/// One section of an article-style page (the Decisions and Ideas pages, pp-05 and pp-06): a heading, then what it says.
/// The first section of a page passes `heading: false` when its large sentence is the page's own title.
struct KnowledgeArticleSection<Content: View>: View {
    let title: String
    var heading = true
    @ViewBuilder let content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(verbatim: title).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
                .accessibilityAddTraits(heading ? .isHeader : [])
            content()
        }
    }
}

/// A passage from the source in quotation marks, with a bar beside it: these are the author's words, not Plumb's.
struct KnowledgeQuote: View {
    let text: String

    var body: some View {
        Text(verbatim: "\u{201C}\(text)\u{201D}").font(Font.ds.body).italic().foregroundStyle(Color.ds.labelPrimary)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.leading, DS.Space.m)
            .overlay(alignment: .leading) { Rectangle().fill(Color.ds.separator).frame(width: 3) }
    }
}

import PlumbClient
import PlumbDesign
import SwiftUI

/// The Thread (APP_DESIGN 4.5.9): the implementation of the whole document, grouped by the document's headings, one
/// row per ranked file or symbol with its tier, a code peek and, when the code changed since verified, the mini-diff.
/// Like a navigator or a table of contents it lists everything and tracks the reading position: the section being read
/// is highlighted and kept in view, never filtered, unless the user picks "This section". Selecting a row highlights
/// every paragraph that discusses it in the text and steps through them. The pane draws a `ThreadModel`; it never
/// reaches the text or the daemon itself.
struct ThreadPaneView: View {
    @Bindable var model: ThreadModel
    @Environment(\.motionPolicy) private var motionPolicy

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ThreadPaneHeader(scope: $model.scope, title: model.currentTitle, canFilter: model.canFilter)
            Divider()
            content
        }
        .background(Color.ds.bgContent)
        .task(id: model.loadKey) { await model.load() }
        .onChange(of: model.session.readingSourceOffset) { _, offset in
            model.readingPositionChanged(sourceOffset: offset)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(ThreadText.string("pane.label", "The Thread"))
    }

    @ViewBuilder private var content: some View {
        switch model.content {
        case .loading:
            InspectorCaption(ThreadText.string("pane.loading", "Reading the implementation\u{2026}")).padding(DS.Space.l)
        case let .indexing(progress):
            if let panels = model.session.panels {
                ReaderIndexingView(
                    progress: progress,
                    appears: ThreadText.string("indexing.appears", "The implementation appears when it\u{2019}s done."),
                    backend: panels.backend,
                    refresh: { await model.loader?.refresh() }
                )
                .padding(DS.Space.l)
            }
        case let .failed(error):
            InspectorFailure(error: error, retry: model.retry).padding(DS.Space.l)
        case .empty:
            InspectorEmpty(
                symbol: DS.Symbol.Sidebar.map,
                title: ThreadText.string("pane.empty.document.title", "No implementation found for this document"),
                message: ThreadText.string("pane.empty.document.message", "Nothing in this document names a file or symbol that Plumb can find in the repository.")
            )
        case .emptySection:
            InspectorEmpty(
                symbol: DS.Symbol.Sidebar.map,
                title: ThreadText.string("pane.empty.title", "No code in this section"),
                message: ThreadText.string("pane.empty.message", "Nothing in this section names a file or symbol that Plumb can find in the repository."),
                action: EmptyStateAction(ThreadText.string("pane.empty.showAll", "Show all sections")) { model.scope = .allSections }
            )
        case let .list(groups, hasMore, isLoadingMore):
            list(groups, hasMore: hasMore, isLoadingMore: isLoadingMore)
        }
    }

    private func list(_ groups: [ThreadGroup], hasMore: Bool, isLoadingMore: Bool) -> some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 0, pinnedViews: [.sectionHeaders]) {
                    ForEach(groups) { group in
                        let isCurrent = group.id == model.currentGroupID
                        Section {
                            ForEach(group.rows, id: \.listID) { row in
                                ThreadRowView(
                                    row: row,
                                    isSelected: model.selectedRowID == row.listID,
                                    highlight: model.selectedRowID == row.listID ? model.highlight : nil,
                                    select: { model.select(row) },
                                    step: model.step
                                )
                                .padding(.horizontal, DS.Space.m)
                                .padding(.bottom, DS.Space.s)
                                .overlay(alignment: .leading) {
                                    if isCurrent { Rectangle().fill(Color.ds.accent).frame(width: 3) }
                                }
                            }
                        } header: {
                            ThreadGroupHeader(group: group, isCurrent: isCurrent).id(group.id)
                        }
                    }
                    if hasMore {
                        InspectorMoreFooter(isLoading: isLoadingMore, loadMore: model.loadMore)
                            .padding(DS.Space.m)
                    }
                }
            }
            .onScrollPhaseChange { _, phase in
                switch phase {
                case .tracking, .interacting, .decelerating: model.paneScrollingChanged(true)
                case .idle, .animating: model.paneScrollingChanged(false)
                @unknown default: model.paneScrollingChanged(false)
                }
            }
            .onChange(of: model.trackRequest) { _, request in
                guard let request else { return }
                // After the list this request belongs to has been laid out (switching back from "This section").
                Task { @MainActor in
                    await Task.yield()
                    if request.animated, !motionPolicy.reduces {
                        withAnimation(DS.Motion.standard) { proxy.scrollTo(request.groupID, anchor: .top) }
                    } else {
                        proxy.scrollTo(request.groupID, anchor: .top)
                    }
                }
            }
            .onAppear {
                if let request = model.trackRequest {
                    proxy.scrollTo(request.groupID, anchor: .top)
                }
            }
        }
    }
}

/// "Implementation", what it covers, and the choice between every section and the reader's.
struct ThreadPaneHeader: View {
    @Binding var scope: ThreadScope
    let title: String
    let canFilter: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: ThreadText.string("pane.title", "Implementation"))
                    .font(Font.ds.sectionLabel)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .accessibilityAddTraits(.isHeader)
                Text(verbatim: scope == .thisSection ? title : ThreadText.string("pane.wholeDocument", "Whole document"))
                    .font(Font.ds.bodyEmph)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .lineLimit(2)
            }
            Picker(ThreadText.string("scope.label", "Show"), selection: $scope) {
                ForEach(ThreadScope.allCases, id: \.self) { scope in
                    Text(verbatim: scope.title).tag(scope)
                }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .frame(maxWidth: .infinity)
            .controlSize(.small)
            .disabled(!canFilter)
            .accessibilityLabel(ThreadText.string("scope.label", "Show"))
            .help(ThreadText.string("scope.help", "List the implementation of every section, or only the one you are reading"))
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(DS.Space.m)
    }
}

/// A heading's group title with how many files and symbols it names. Pinned while its rows scroll; the section the
/// reader is in has a bar, a tint and a spoken note.
struct ThreadGroupHeader: View {
    let group: ThreadGroup
    let isCurrent: Bool

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Text(verbatim: group.title)
                .font(isCurrent ? Font.ds.bodyEmph : Font.ds.callout)
                .foregroundStyle(isCurrent ? Color.ds.labelPrimary : Color.ds.labelSecondary)
                .lineLimit(2)
            Spacer(minLength: DS.Space.xs)
            Text(verbatim: "\(group.rows.count)")
                .font(Font.ds.caption).monospacedDigit()
                .foregroundStyle(Color.ds.labelSecondary)
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.xsPlus)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background {
            ZStack {
                Rectangle().fill(Color.ds.bgContent)
                if isCurrent {
                    Rectangle().fill(Color.ds.accent.opacity(0.12))
                }
            }
        }
        .overlay(alignment: .leading) {
            if isCurrent {
                Rectangle().fill(Color.ds.accent).frame(width: 3)
            }
        }
        .overlay(alignment: .bottom) { Divider() }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(ThreadText.format("group.a11y", "%@, %@", group.title, group.countText))
        .accessibilityValue(isCurrent ? ThreadText.string("group.a11y.current", "You are reading this section") : "")
        .accessibilityAddTraits(.isHeader)
    }
}

/// One file or symbol: name, path, tier mark, the peek, and (selected) the paragraph stepper.
struct ThreadRowView: View {
    let row: ThreadRowModel
    let isSelected: Bool
    let highlight: ThreadHighlight?
    let select: () -> Void
    let step: (Int) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Button(action: select) { heading }
                .buttonStyle(.plain)
                .accessibilityLabel(row.spokenLabel)
                .accessibilityAddTraits(isSelected ? .isSelected : [])
            if let peek = row.peek, !peek.isEmpty {
                ThreadCodeView(lines: peek)
            }
            if isSelected {
                stepper
            }
        }
        .padding(DS.Space.s)
        .background(isSelected ? Color.ds.bgHover : Color.clear, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
    }

    private var heading: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            DS.Symbol.Provenance.sourceFile.image
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: row.title)
                    .font(row.isSymbol ? Font.ds.codeUI : Font.ds.callout)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .lineLimit(1)
                if let detail = row.detail {
                    Text(verbatim: detail)
                        .font(Font.ds.caption)
                        .foregroundStyle(Color.ds.labelTertiary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                HStack(spacing: DS.Space.s) {
                    if row.changedSinceVerified {
                        Text(verbatim: ThreadText.string("row.changed", "Changed since verified"))
                            .font(Font.ds.caption)
                            .foregroundStyle(Color.ds.signalWatch)
                    }
                    if let mentions = row.mentionText {
                        Text(verbatim: mentions).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                    }
                }
            }
            Spacer(minLength: DS.Space.xs)
            DSBasisMark(row.basis)
        }
        .contentShape(Rectangle())
    }

    @ViewBuilder private var stepper: some View {
        if let highlight {
            HStack(spacing: DS.Space.s) {
                Text(verbatim: highlight.positionText)
                    .font(Font.ds.caption).monospacedDigit()
                    .foregroundStyle(Color.ds.labelSecondary)
                Spacer(minLength: DS.Space.xs)
                Button { step(-1) } label: { Image(systemName: "chevron.up") }
                    .accessibilityLabel(ThreadText.string("highlight.previous", "Previous paragraph"))
                    .help(ThreadText.string("highlight.previous.help", "Jump to the previous paragraph this part of the thread talks about."))
                Button { step(1) } label: { Image(systemName: "chevron.down") }
                    .accessibilityLabel(ThreadText.string("highlight.next", "Next paragraph"))
                    .help(ThreadText.string("highlight.next.help", "Jump to the next paragraph this part of the thread talks about."))
            }
            .buttonStyle(.borderless)
            .disabled(highlight.count < 2)
        } else if row.mentionCount > 0 {
            InspectorCaption(ThreadText.string("highlight.notLoaded", "Those paragraphs are further down; keep reading to load them."))
        } else {
            InspectorCaption(ThreadText.string("highlight.none", "No paragraph names this."))
        }
    }
}

import AppKit
import PlumbClient
import QuickLook
import SwiftUI

/// The Documents screen (APP_DESIGN 4.5.8): knowledge cards grouped by intent, or the native table, chosen by the
/// segmented control in the toolbar (persisted). Both show the same selection and offer the same commands. Return and
/// a double-click open the reader where "Open links in" says; ⌘↩ opens a tab and ⌥↩ a window.
struct DocumentsDestination: View {
    @Bindable var model: DocumentsModel
    /// The repository's name for the empty sentence; nil when the sidebar does not know it yet.
    let repoName: String?
    let documentOpening: DocumentOpening?
    /// The repository's checkout on this Mac (only sent to a client with the `local_files` capability); nil without.
    var localRoot: String?
    /// The connection the embedded reader reads through; nil (previews, fixtures) shows a plain note instead of the reader.
    var readerClient: PlumbClient?
    /// The time the cards' ages are measured from.
    var now: Date = .now
    /// Forces the view options (renders and tests); nil uses the window's stored choice.
    var forcedOptions: DocumentsViewOptions?

    /// The view, grouping, order and summary lines, stored per window (like Mail).
    @Environment(\.wordRegister) private var register
    @SceneStorage("documents.options") private var storedOptions = DocumentsViewOptions()
    /// The collapsed sections, stored per window: "<grouping>/<section id>" lines.
    @SceneStorage("documents.collapsed") private var storedCollapsed = ""
    /// Which table columns show and in what order, stored per window.
    @SceneStorage("documents.columns") private var columnCustomization = TableColumnCustomization<DocumentNode>()
    @State private var selection: Set<DocumentRow.ID> = []
    @State private var previewURL: URL?
    /// Where the window says we are inside Documents (the open document), and the narrow column's rows.
    @Environment(\.drillPlace) private var environmentPlace
    @State private var localPath: DrillPath?
    @State private var drillRows: [DocumentDrillRow] = []

    private var drill: DrillPlace { environmentPlace ?? .local($localPath) }

    private var options: Binding<DocumentsViewOptions> {
        Binding(get: { forcedOptions ?? storedOptions }, set: { storedOptions = $0 })
    }

    /// The collapsed section ids of the grouping on show.
    private var collapsed: Binding<Set<String>> {
        let prefix = model.layout.options.groupBy.rawValue + "/"
        return Binding {
            Set(storedCollapsed.split(separator: "\n").filter { $0.hasPrefix(prefix) }.map { String($0.dropFirst(prefix.count)) })
        } set: { ids in
            let others = storedCollapsed.split(separator: "\n").filter { !$0.hasPrefix(prefix) }.map(String.init)
            storedCollapsed = (others + ids.sorted().map { prefix + $0 }).joined(separator: "\n")
        }
    }

    var body: some View {
        content
            .toolbar {
                if showsToolbar {
                    ToolbarItemGroup(placement: .primaryAction) { toolbar }
                }
            }
            .safeAreaInset(edge: .bottom, spacing: 0) { statusLine }
            .quickLookPreview($previewURL)
            .copiesLink(of: selection.count == 1 ? selection.first.flatMap { $0.hasPrefix("folder:") ? nil : link(of: $0) } : nil)
            .focusedSceneValue(\.documentsOptions, options)
            .lensTarget(lensItems, selection: lensSelection)
            .listSearch(text: $model.searchText, prompt: ShellText.library("library.documents.search"), resultCount: model.layout.visibleCount)
            .onChange(of: options.wrappedValue, initial: true) { _, new in model.setOptions(new, now: now) }
    }

    @ViewBuilder private var content: some View {
        switch model.phase {
        case .loading:
            if model.isWaitingForFirstIndex {
                DocumentsIndexingView(progress: model.indexing)
            } else {
                LibraryLoadingView()
            }
        case let .failed(error):
            LibraryFailureView(error: error) { model.retry() }
        case .ready:
            if model.rows.isEmpty {
                if model.indexing != nil {
                    DocumentsIndexingView(progress: model.indexing)
                } else {
                    LibraryEmptyView(title: emptyTitle, symbolName: "books.vertical", detail: ShellText.library("library.documents.empty.detail"))
                }
            } else if !layoutMatches {
                LibraryLoadingView()
            } else {
                drillContainer
            }
        }
    }

    // MARK: Going into a document

    private var drillCollection: DrillCollection {
        let title = PageNames.string(of: .documents, register: register)
        return DrillCollection(
            id: "documents", title: title, plural: String(localized: ShellText.library("library.documents.drill.plural")),
            singular: String(localized: ShellText.library("library.documents.drill.singular")))
    }

    private var drillState: DrillListState {
        if model.isStale { return .offline { model.retry() } }
        if let progress = model.indexing {
            return .stillReading(progress: progress.total > 0 ? Double(progress.done) / Double(progress.total) : nil)
        }
        let shown = model.layout.visibleCount
        if shown != model.rows.count {
            return .filtered(shown: shown, total: model.rows.count) {
                model.searchText = ""
                options.wrappedValue.lens = .all
                options.wrappedValue.attentionOnly = false
            }
        }
        return .ready
    }

    private var drillContainer: some View {
        DrillContainer(
            collection: drillCollection, rows: drillRows, state: drillState,
            style: DrillFlightStyle(pageTitleFont: Font.ds.title1, detailBackground: Color.ds.bgContent)
        ) { _ in
            VStack(spacing: 0) {
                header
                results
            }
        } detail: { context in
            DocumentDrillPage(
                row: model.rows.first { $0.docUID == context.key }, scope: model.scope, client: readerClient, documentOpening: documentOpening)
        }
        .environment(\.drillPlace, drill)
        .quickLookable(url: drilledFileURL)
        .onChange(of: model.rows, initial: true) { drillRows = model.rows.map(DocumentDrillRow.init) }
    }

    /// The large title, its counts, the category capsules, and the filter and "more" menus (as above Mail's list).
    private var header: some View {
        VStack(alignment: .leading, spacing: 12) {
            ListHeader(title: Text(PageNames.title(of: .documents, register: register)), subtitle: Text(verbatim: subtitle)) {
                Menu {
                    Toggle(isOn: options.attentionOnly) { Text(ShellText.library("library.documents.filter.attention")) }
                } label: {
                    Label { Text(ShellText.library("library.documents.filter.label")) } icon: {
                        Image(systemName: options.wrappedValue.attentionOnly ? "line.3.horizontal.decrease.circle.fill" : "line.3.horizontal.decrease.circle")
                    }
                }
                .menuIndicator(.hidden)
                .help(Text(ShellText.library("library.documents.filter.label")))
                Menu {
                    Picker(selection: options.mode) {
                        ForEach(DocumentsViewMode.allCases, id: \.self) { mode in
                            Label { Text(mode.title) } icon: { Image(systemName: mode.symbolName) }.tag(mode)
                        }
                    } label: {
                        Text(ShellText.library("library.documents.viewAs"))
                    }
                    .pickerStyle(.inline)
                    Menu { DocumentsGroupPicker(options: options) } label: { Text(ShellText.library("library.documents.group.label")) }
                    Menu { DocumentsSortPicker(options: options) } label: { Text(ShellText.library("library.documents.sort.label")) }
                    Menu { DocumentsSummaryPicker(options: options) } label: { Text(ShellText.library("library.documents.summary.label")) }
                } label: {
                    Label { Text(ShellText.library("library.documents.more.label")) } icon: { Image(systemName: "ellipsis.circle") }
                }
                .menuIndicator(.hidden)
                .help(Text(ShellText.library("library.documents.more.label")))
            }
            CategoryBar(lensItems, selection: lensSelection)
        }
        .padding(.horizontal, 20)
        .padding(.top, 12)
        .padding(.bottom, 12)
    }

    private var lensItems: [CategoryItem] {
        DocumentLens.allCases.map {
            CategoryItem(id: $0.rawValue, title: String(localized: $0.title), symbol: $0.symbolName, count: model.layout.lensCounts[$0])
        }
    }

    private var lensSelection: Binding<String> {
        Binding(
            get: { options.wrappedValue.lens.rawValue },
            set: { options.wrappedValue.lens = DocumentLens(rawValue: $0) ?? .all }
        )
    }

    /// "148 documents, 9 need a look", or "Decisions · 12 documents".
    private var subtitle: String {
        let layout = model.layout
        let documents = String(localized: ShellText.library("library.documents.count \(layout.visibleCount)"))
        var counts = documents
        if layout.attentionCount > 0, !options.wrappedValue.attentionOnly {
            let attention = String(localized: HealthWords.count(layout.attentionCount))
            counts = String(localized: ShellText.library("library.documents.subtitle.counts \(documents) \(attention)"))
        }
        guard options.wrappedValue.lens != .all else { return counts }
        return String(localized: ShellText.library("library.documents.subtitle.lens \(String(localized: options.wrappedValue.lens.title)) \(counts)"))
    }

    /// A filter or category with nothing in it. "Nothing needs a look" is only said once Plumb has finished reading: while
    /// it is still reading, the sentence says so, so it never claims all is well on unfinished work.
    @ViewBuilder private var emptyResults: some View {
        if options.wrappedValue.attentionOnly {
            let reading = model.indexing != nil
            LibraryEmptyView(
                title: ShellText.library(reading ? "library.documents.attention.empty.reading" : "library.documents.attention.empty"),
                symbolName: reading ? "text.magnifyingglass" : "checkmark.circle",
                detail: reading ? ShellText.library("library.documents.attention.empty.reading.detail") : nil,
                action: StateAction(
                    title: ShellText.library("library.documents.attention.showAll"),
                    help: ShellText.library("library.documents.attention.showAll.help"),
                    perform: { options.wrappedValue.attentionOnly = false })
            )
        } else {
            LibraryEmptyView(
                title: ShellText.library("library.documents.lens.empty"), symbolName: options.wrappedValue.lens.symbolName,
                action: options.wrappedValue.lens == .all ? nil : StateAction(
                    title: ShellText.library("library.documents.lens.showAll"),
                    help: ShellText.library("library.documents.lens.showAll.help"),
                    perform: { options.wrappedValue.lens = .all })
            )
        }
    }

    @ViewBuilder private var results: some View {
        if model.layout.visibleCount == 0, !model.layout.search.isEmpty {
            SearchEmptyView(query: model.layout.search) { model.searchText = "" }
        } else if model.layout.visibleCount == 0 {
            emptyResults
        } else {
            switch options.wrappedValue.mode {
            case .cards:
                DocumentCardsView(
                    groups: model.layout.groups,
                    showsHeaders: model.layout.showsHeaders,
                    summaryLines: options.wrappedValue.summaryLines,
                    presenter: DocumentCardPresenter(now: now),
                    selection: $selection,
                    collapsed: collapsed,
                    actions: actions,
                    repoID: model.scope.repoID
                )
            case .list, .folders:
                DocumentsTableView(
                    layout: model.layout,
                    options: options,
                    selection: $selection,
                    collapsed: collapsed,
                    customization: $columnCustomization,
                    actions: actions
                )
            }
        }
    }

    /// The layout was built for the mode on show: Folders needs the outline, the others the sections.
    private var layoutMatches: Bool {
        (model.layout.options.mode == .folders) == (options.wrappedValue.mode == .folders)
    }

    private var showsToolbar: Bool {
        if case .ready = model.phase { return !model.rows.isEmpty && drill.item == nil }
        return false
    }

    @ViewBuilder private var toolbar: some View {
        Picker(selection: options.mode) {
            ForEach(DocumentsViewMode.allCases, id: \.self) { mode in
                Text(mode.title).tag(mode)
            }
        } label: {
            Text(ShellText.library("library.documents.viewAs"))
        }
        .pickerStyle(.segmented)
        .help(Text(ShellText.library("library.documents.mode.help")))
    }

    /// One calm line at the foot while the daemon is still reading files or the connection is being re-made.
    @ViewBuilder private var statusLine: some View {
        if case .ready = model.phase, !model.rows.isEmpty {
            if model.isStale {
                DocumentsStatusLine(text: ShellText.library("library.documents.stale"), progress: nil)
            } else if let progress = model.indexing {
                DocumentsStatusLine(text: ShellText.library("library.documents.indexing.line"), progress: progress)
            }
        }
    }

    private var emptyTitle: LocalizedStringResource {
        if let repoName {
            ShellText.library("library.documents.empty \(repoName)")
        } else {
            ShellText.library("library.documents.empty.nameless")
        }
    }

    // MARK: Commands

    private var actions: DocumentActions {
        let root = localRoot.map { URL(fileURLWithPath: $0, isDirectory: true) }
        let reveal: ((String) -> Void)? = root.map { root in
            { id in if let url = fileURL(of: id, in: root) { NSWorkspace.shared.activateFileViewerSelecting([url]) } }
        }
        let quickLook: ((String) -> Void)? = root.map { root in { id in previewURL = fileURL(of: id, in: root) } }
        return DocumentActions(
            open: open,
            reveal: reveal,
            copyPath: { id in
                guard let row = model.rows.first(where: { $0.docUID == id }) else { return }
                let path = root.map { $0.appending(path: row.path).path } ?? row.path
                NSPasteboard.general.clearContents()
                NSPasteboard.general.setString(path, forType: .string)
            },
            quickLook: quickLook,
            canOpen: documentOpening != nil,
            link: { link(of: $0) },
            copyForAI: { id in
                guard let row = model.rows.first(where: { $0.docUID == id }) else { return }
                copyToPasteboard(DocumentBrief.text(title: row.title, path: row.path, summary: row.summary, root: localRoot, link: link(of: id)))
                AccessibilityNotification.Announcement(String(localized: ShellText.knowledge("knowledge.brief.copied"))).post()
            },
            fileURL: { id in root.flatMap { fileURL(of: id, in: $0) } },
            copyForAITitle: CommandText.copyForAI(register: register)
        )
    }

    private func link(of id: String) -> PlumbLink? {
        PlumbLink(target: .document(repoID: model.scope.repoID, docUID: id, anchor: nil))
    }

    /// The document the drill-in is on, as a file (Space previews it); nil without a local copy or on the overview.
    private var drilledFileURL: URL? {
        guard let id = drill.item, let localRoot else { return nil }
        return fileURL(of: id, in: URL(fileURLWithPath: localRoot, isDirectory: true))
    }

    private func fileURL(of id: String, in root: URL) -> URL? {
        model.rows.first { $0.docUID == id }.map { root.appending(path: $0.path) }
    }

    private func open(_ ids: Set<DocumentRow.ID>, at placement: DocumentOpening.Placement?) {
        // Return or a double-click on one document goes into it; ⌘↩ and ⌥↩ (a placement) still open a tab or a window.
        if placement == nil, ids.count == 1, let id = ids.first, model.rows.contains(where: { $0.docUID == id }) {
            drill.enter(id)
            return
        }
        guard let documentOpening else { return }
        // Path order, so several documents open in the order the list shows them.
        for row in model.rows where ids.contains(row.docUID) {
            if let request = model.openRequest(for: row.docUID) {
                if let placement { documentOpening.open(request, at: placement) } else { documentOpening(request) }
            }
        }
    }
}

import PlumbClient
import PlumbDesign
import SwiftUI

/// The Ideas screen (APP_DESIGN 4.5.7, redesigned in pp-06, drill-in in nav-08): ideas, open questions and rejected
/// alternatives as cards (the idea, one line of reasoning, "Revisit when ...") across the whole window, grouped by status,
/// with what is worth a second look first. Opening a card makes it the idea's page and the other ideas slim down to a
/// narrow column on the left (`DrillContainer`, design/ideas.drill-in-navigation.md); Back is the same move in reverse.
/// The lens and the search carry into the column ("4 of 12 shown · Show All"). The title, the count, the lens capsules
/// (by status), Filter and Group By / Sort By (the "more" button) are above the cards; the search is the window
/// toolbar's (⌘F). Ideas has one view (cards), so there is no table to keep beside a page.
struct IdeasScreen: View {
    let model: KnowledgeListModel<IdeaRow>
    let repoID: String
    let documentOpening: DocumentOpening?
    let editorOpening: EditorOpening?
    @Environment(\.knowledgeNavigation) private var navigation
    @Environment(\.wordRegister) private var register
    @Environment(\.drillPlace) private var environmentPlace
    @State private var view = IdeasViewState()
    @State private var selection: Int?
    @State private var preview: URL?
    /// Where the drill is when the window gives no history to keep it in (renders, tests).
    @State private var localPath: DrillPath?
    @State private var returnMemory = DrillReturnMemory()
    @Environment(\.repositoryLocalRoot) private var localRoot
    /// Every card's text, worked out when the rows arrive (or the profile changes), so a row does no work to draw.
    @State private var cards: [Int: IdeaCardContent] = [:]
    /// The developer register keeps the record's status words and adds where each idea was found.
    @AppStorage(ProfileDefaults.key) private var profile: UserProfile = .fallback

    init(
        model: KnowledgeListModel<IdeaRow>, repoID: String, documentOpening: DocumentOpening?, editorOpening: EditorOpening? = nil,
        selection: Int? = nil, grouping: IdeasViewState.Grouping = .status, filters: IdeasViewState.Filters = .init()
    ) {
        self.model = model
        self.repoID = repoID
        self.documentOpening = documentOpening
        self.editorOpening = editorOpening
        let state = IdeasViewState()
        state.grouping = grouping
        state.filters = filters
        _view = State(initialValue: state)
        _selection = State(initialValue: selection)
    }

    private var actions: KnowledgeActions {
        KnowledgeActions(repoID: repoID, documentOpening: documentOpening, editorOpening: editorOpening, navigation: navigation)
    }

    private var selected: ListEntry<IdeaRow>? { selection.flatMap { id in model.entries.first { $0.id == id } } }

    /// Where we are: the window's drill when it keeps one, else this screen's own.
    private var drill: DrillPlace { environmentPlace ?? .local($localPath) }

    /// The key of the open idea.
    private var openKey: String? { drill.item }

    private var openEntry: ListEntry<IdeaRow>? { openKey.flatMap { key in model.entries.first { $0.row.key == key } } }

    var body: some View {
        screen
            .environment(\.drillPlace, drill)
            .listSearch(text: $view.filters.search, prompt: ShellText.knowledge("knowledge.ideas.search"), resultCount: view.shown)
            .lensTarget(IdeaLens.items(counts: view.lensCounts), selection: lensSelection)
            .quickLooks($preview) { LocalFiles.url(root: localRoot, path: (openEntry ?? selected)?.row.sourcePath) }
            // An idea has no link of its own, so ⌘C copies its title (Edit > Copy).
            .copyable((openEntry ?? selected).map { [$0.row.title] } ?? [])
            .onChange(of: model.reloads, initial: true) { view.update(model.entries); rebuildCards() }
            .onChange(of: model.entries.count) { view.update(model.entries); rebuildCards() }
            .onChange(of: profile) { rebuildCards() }
            .onChange(of: openKey, initial: true) { _, key in
                // Whichever way an idea opened (a card, the narrow column, the window's Back and Forward), it is the picked one.
                if let key, let id = model.entries.first(where: { $0.row.key == key })?.id { selection = id }
            }
            .followsKnowledgeFocus(.ideas, model: model, key: \.key) { entry in
                if !IdeasViewState.matches(entry.row, view.filters) { view.filters = IdeasViewState.Filters() }
                selection = entry.id
                if drill.item == nil { drill.enter(entry.row.key) } else { drill.select(entry.row.key) }
            }
    }

    /// The loading, failed and empty states of the whole page. Once an idea is open (restored into a drill) the page and
    /// the column carry their own states instead (design/ideas.drill-in-navigation.md section 8).
    @ViewBuilder private var screen: some View {
        switch model.phase {
        case .loading where openKey == nil:
            if let indexing = model.indexing { KnowledgeIndexingView(indexing: indexing) } else { StateView.loading() }
        case let .failed(error) where openKey == nil:
            StateView.failure(error) { model.retry() }
        default:
            if model.phase == .ready, model.entries.isEmpty, openKey == nil {
                if let indexing = model.indexing {
                    KnowledgeIndexingView(indexing: indexing)
                } else {
                    StateView.empty(
                        symbol: "lightbulb", title: ShellText.knowledge("knowledge.ideas.empty"), message: ShellText.knowledge("knowledge.ideas.emptyMessage"))
                }
            } else {
                navigator
            }
        }
    }

    // MARK: Drill-in

    /// The names the narrow column, the announcements and the states use: "ideas".
    private var collection: DrillCollection {
        let title = PageNames.string(of: .ideas, register: register)
        return DrillCollection(id: "ideas", title: title, plural: title.lowercased(), singular: IdeasText.string("ideas.singular", "idea"))
    }

    /// What the top line of the narrow column says about the list (section 8), never replacing the rows.
    private var listState: DrillListState {
        if model.isOffline { return .offline { model.reconnect() } }
        switch model.phase {
        case .loading:
            return .loading
        case .failed:
            return .failed { model.retry() }
        case .ready:
            if let indexing = model.indexing {
                return .stillReading(progress: indexing.total > 0 ? Double(indexing.done) / Double(indexing.total) : nil)
            }
            if view.shown != view.total {
                return .filtered(shown: view.shown, total: view.total) {
                    view.clearFilters()
                    view.filters.lens = .all
                }
            }
            return .ready
        }
    }

    /// The narrow column's rows: the ideas the lens and the search leave, in the order of the cards.
    private var rows: [IdeaDrillRow] {
        let register = profile.wordRegister
        return view.groups.flatMap(\.entries).map { entry in
            IdeaDrillRow(key: entry.row.key, card: cards[entry.id] ?? IdeaCardContent.make(entry.row, register: register))
        }
    }

    private var navigator: some View {
        DrillContainer(
            collection: collection, rows: rows, state: listState,
            style: DrillFlightStyle(pageTitleFont: Font.ds.title1, detailBackground: Color.ds.bgContent),
            rowMenu: { row in AnyView(rowMenuForColumn(row.key)) }
        ) { context in
            VStack(spacing: 0) {
                header
                Divider()
                overview(context)
                loadMore
            }
        } detail: { context in
            if let nested = context.nested, nested.kind == .decisions {
                NestedDecisionPage(ref: nested, actions: actions)
                    .id(nested)
                    .transition(.opacity)
            } else if let entry = model.entries.first(where: { $0.row.key == context.key }) {
                IdeaPage(row: entry.row, actions: actions)
            } else if model.phase == .ready, model.indexing == nil {
                // The idea is not in the latest reading and the list is filtered, so the column cannot say so.
                StateView.empty(
                    symbol: "questionmark.square.dashed", title: DrillText.goneFallback(collection), message: DrillText.goneMessage,
                    action: StateAction(title: DrillText.goneBack(collection), help: DrillText.goneBackHelp(collection)) { drill.leave() })
            } else {
                StateView.loading()
            }
        }
    }

    @ViewBuilder private func overview(_ context: DrillOverviewContext) -> some View {
        if view.groups.isEmpty, view.filters.lens != .all, view.filters.isEmpty {
            KnowledgeLensEmpty(symbolName: view.filters.lens.symbolName, lens: view.filters.lens.title, help: view.filters.lens.help) {
                view.filters.lens = .all
            }
        } else if view.groups.isEmpty {
            KnowledgeNothingMatches(search: view.filters.search, clear: { view.clearFilters() }, clearSearch: { view.filters.search = "" })
        } else {
            IdeasGalleryView(
                groups: view.groups, cards: cards, register: profile.wordRegister, selection: $selection,
                groupHelp: { view.grouping == .status ? KnowledgeText.ideaStatusHelp($0) : "" },
                menu: { rowMenu($0) },
                open: { entry in drill.enter(entry.row.key) },
                openSource: { row, placement in open(row, placement: placement) },
                memory: returnMemory, reveal: context.reveal,
                label: String(localized: ShellText.knowledge("knowledge.ideas.list")))
        }
    }

    /// "Load more" only when the model did not read the rest itself (a failure part-way, or a very long list).
    @ViewBuilder private var loadMore: some View {
        if model.hasMore || model.moreFailure != nil {
            Divider()
            HStack {
                if model.moreFailure != nil { Text(ShellText.knowledge("knowledge.moreFailed")).foregroundStyle(.secondary) }
                Button { Task { await model.loadMore() } } label: { Text(ShellText.knowledge("knowledge.loadMore")) }
                    .disabled(model.isLoadingMore)
            }
            .padding(DS.Space.s)
        }
    }

    // MARK: Header

    private var lensSelection: Binding<String> {
        Binding(get: { view.filters.lens.rawValue }, set: { view.filters.lens = IdeaLens(rawValue: $0) ?? .all })
    }

    /// The title, its count, the filter and "more" buttons, and the lens capsules (as above Mail's message list).
    private var header: some View {
        LensHeader(
            title: PageNames.title(of: .ideas, register: register), subtitle: subtitle, items: IdeaLens.items(counts: view.lensCounts),
            selection: lensSelection, horizontalPadding: 16
        ) {
            filterMenu
            moreMenu
        }
    }

    /// "Accepted · 4 decisions": the lens, when it is not All, then the count.
    private var subtitle: String {
        let count = String(localized: ShellText.knowledge("knowledge.ideas.count \(Int64(view.shown))"))
        guard view.filters.lens != .all else { return count }
        return String(localized: ShellText.knowledge("knowledge.subtitle.lens \(view.filters.lens.title) \(count)"))
    }

    /// Group By and Sort By, in the "more" button (the Documents page puts them there too).
    private var moreMenu: some View {
        Menu {
            Menu {
                Picker(selection: $view.grouping) {
                    ForEach(IdeasViewState.Grouping.allCases) { Text(verbatim: KnowledgeText.ideaGrouping($0)).tag($0) }
                } label: { EmptyView() }
                .pickerStyle(.inline)
            } label: { Text(ShellText.knowledge("knowledge.groupBy")) }
            .help(Text(ShellText.knowledge("knowledge.groupBy.help")))
            Menu {
                Picker(selection: $view.sortKey) {
                    ForEach(IdeasViewState.SortKey.allCases) { Text(verbatim: KnowledgeText.ideaSort($0)).tag($0) }
                } label: { EmptyView() }
                .pickerStyle(.inline)
            } label: { Text(ShellText.knowledge("knowledge.sortBy")) }
            .help(Text(ShellText.knowledge("knowledge.ideas.sort.help")))
        } label: {
            Label { Text(ShellText.knowledge("knowledge.more")) } icon: { Image(systemName: "ellipsis.circle") }
        }
        .menuIndicator(.hidden)
        .help(Text(ShellText.knowledge("knowledge.more.help")))
    }

    private var filterMenu: some View {
        Menu {
            Menu {
                Picker(selection: $view.filters.status) {
                    Text(ShellText.knowledge("knowledge.filter.allStatuses")).tag(String?.none)
                    Divider()
                    ForEach(view.statuses, id: \.self) { Text(verbatim: KnowledgeText.ideaStatus($0)).tag(String?.some($0)) }
                } label: { EmptyView() }
                .pickerStyle(.inline)
            } label: { Text(ShellText.knowledge("knowledge.filter.status")) }
            if !view.systems.isEmpty {
                Menu {
                    Picker(selection: $view.filters.system) {
                        Text(ShellText.knowledge(register == .plain ? "knowledge.plain.filter.allSystems" : "knowledge.filter.allSystems")).tag(String?.none)
                        Divider()
                        ForEach(view.systems) { Text(verbatim: $0.title).tag(String?.some($0.key)) }
                    } label: { EmptyView() }
                    .pickerStyle(.inline)
                } label: { Text(ShellText.knowledge(register == .plain ? "knowledge.plain.filter.system" : "knowledge.filter.system")) }
            }
            if view.sources.count > 1 {
                Menu {
                    Picker(selection: $view.filters.source) {
                        Text(ShellText.knowledge("knowledge.filter.allOrigins")).tag(String?.none)
                        Divider()
                        ForEach(view.sources, id: \.self) { Text(verbatim: KnowledgeText.ideaOrigin($0)).tag(String?.some($0)) }
                    } label: { EmptyView() }
                    .pickerStyle(.inline)
                } label: { Text(ShellText.knowledge("knowledge.filter.origin")) }
            }
            Divider()
            Button { view.clearFilters() } label: { Text(ShellText.knowledge("knowledge.filter.clear")) }
                .disabled(view.filters.isEmpty)
        } label: {
            Label {
                Text(ShellText.knowledge("knowledge.filter"))
            } icon: {
                Image(systemName: view.filters.menuCount > 0 ? "line.3.horizontal.decrease.circle.fill" : "line.3.horizontal.decrease.circle")
            }
        }
        .menuIndicator(.hidden)
        .help(Text(ShellText.knowledge(register == .plain ? "knowledge.plain.filter.help" : "knowledge.filter.help")))
    }

    // MARK: Cards

    /// Works out the text of every card: at once for a small list, off the main thread for a big one.
    private func rebuildCards() {
        let entries = model.entries
        let register = profile.wordRegister
        if entries.count <= 300 {
            cards = Dictionary(uniqueKeysWithValues: entries.map { ($0.id, IdeaCardContent.make($0.row, register: register)) })
            return
        }
        Task {
            let built = await Task.detached(priority: .userInitiated) {
                Dictionary(uniqueKeysWithValues: entries.map { ($0.id, IdeaCardContent.make($0.row, register: register)) })
            }.value
            if entries.count == model.entries.count { cards = built }
        }
    }

    /// The same commands in the narrow column's context menu as on a card.
    @ViewBuilder private func rowMenuForColumn(_ key: String) -> some View {
        if let entry = model.entries.first(where: { $0.row.key == key }) { rowMenu(entry.row) }
    }

    @ViewBuilder private func rowMenu(_ row: IdeaRow) -> some View {
        let canOpen = actions.canOpenSource(docUID: row.sourceDocUID, path: row.sourcePath, line: row.sourceLine)
        if canOpen {
            Button { open(row) } label: { Text(ShellText.knowledge("knowledge.menu.openSource")) }
            if actions.documentRequest(docUID: row.sourceDocUID, path: row.sourcePath, line: row.sourceLine) != nil {
                Button { open(row, placement: .init(.newTab)) } label: { Text(ShellText.window("window.open.newTab")) }
                Button { open(row, placement: .init(.newWindow)) } label: { Text(ShellText.window("window.open.newWindow")) }
            }
            if let url = LocalFiles.url(root: localRoot, path: row.sourcePath) {
                Button { preview = url } label: { Text(ShellText.library("library.documents.menu.quickLook")) }
                Button { LocalFiles.reveal(url) } label: { Text(ShellText.library("library.documents.menu.showInFinder")) }
            }
            Divider()
        }
        if navigation != nil {
            if let system = row.subsystem, !system.isEmpty {
                Button { actions.showSystem(system) } label: { Text(ShellText.knowledge(register == .plain ? "knowledge.plain.menu.showSystem" : "knowledge.menu.showSystem")) }
            }
            if let decision = row.relatedDecision, !decision.isEmpty {
                Button { actions.showDecision(decision) } label: { Text(ShellText.knowledge("knowledge.menu.showDecision")) }
            }
        }
        Button { actions.copyWithAnnouncement(KnowledgeBrief.idea(row)) } label: { Text(verbatim: CommandText.copyForAI(register: register)) }
        Button { actions.copy(row.title) } label: { Text(ShellText.knowledge("knowledge.menu.copyTitle")) }
    }

    private func open(_ row: IdeaRow, placement: DocumentOpening.Placement? = nil) {
        actions.openSource(docUID: row.sourceDocUID, path: row.sourcePath, line: row.sourceLine, placement: placement)
    }
}

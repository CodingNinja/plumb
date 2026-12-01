import PlumbClient
import PlumbDesign
import SwiftUI

/// The two ways the Decisions screen shows its decisions: Cards (every decision as a card across the window; opening one
/// makes its card the page and slims the others into a narrow column) and List (the table-like list with the page beside it,
/// as Mail's split). The person's choice is remembered per window.
enum DecisionsViewMode: String, CaseIterable, Identifiable, Sendable {
    case cards, list

    var id: String { rawValue }

    var title: String {
        switch self {
        case .cards: KnowledgeText.w("knowledge.decisions.view.cards", "Cards")
        case .list: KnowledgeText.w("knowledge.decisions.view.list", "List")
        }
    }

    var symbolName: String { self == .cards ? "square.grid.2x2" : "list.bullet" }
}

/// The Decisions screen (APP_DESIGN 4.5.6): decisions grouped by system, status, source or year. In Cards, opening a decision
/// makes its card the page and the others slim down to a narrow column of names with a word for how each stands
/// (design/ideas.drill-in-navigation.md); the lens and the search carry into the column. In List, the page sits beside the list.
/// The title, the count, the lens capsules (by status), Filter and Group By / Sort By (the "more" button) are above the cards or
/// the list, as in Mail; the search is the window toolbar's (⌘F). The rows are the daemon's list; the page reads
/// `decisions.get` for the options, assumptions, tripwires and what replaced what.
struct DecisionsScreen: View {
    let model: KnowledgeListModel<DecisionRow>
    let detail: KnowledgeDetailModel<DecisionsGetResult>
    let repoID: String
    let documentOpening: DocumentOpening?
    let editorOpening: EditorOpening?
    var watches: DecisionWatchModel?
    @Environment(\.knowledgeNavigation) private var navigation
    @Environment(\.wordRegister) private var register
    @State private var view = DecisionsViewState()
    @State private var selection: Int?
    @State private var preview: URL?
    @Environment(\.repositoryLocalRoot) private var localRoot
    /// Where the window says we are inside the page (its history).
    @Environment(\.drillPlace) private var environmentPlace
    /// The open decision when the window gives no history to keep it in (renders, tests).
    @State private var localPath: DrillPath?
    @SceneStorage("decisions.view") private var storedMode = DecisionsViewMode.cards.rawValue
    private let forcedMode: DecisionsViewMode?
    /// The narrow column's rows, worked out when the list, the lens, the search or the profile change (never while drawing).
    @State private var columnRows: [DecisionRowContent] = []
    /// Counts every time `cards` was rebuilt, so the rows follow it.
    @State private var cardsRevision = 0
    /// Every card's text, worked out when the rows arrive (or the profile changes), so a row does no work to draw.
    @State private var cards: [Int: DecisionCardContent] = [:]
    /// The developer register keeps "Proposed" and adds the basis and where it was found; the plain one says what it means.
    @AppStorage(ProfileDefaults.key) private var profile: UserProfile = .fallback
    /// Whether Cards stack replaced decisions behind the decisions that replaced them. On unless the person chose Unstack;
    /// remembered for the app, as Mail remembers Organize by Conversation.
    @AppStorage("decisions.stackReplaced") private var stackReplaced = true
    /// The overview's cards as stacks, worked out with the column's rows (never while drawing).
    @State private var stackGroups: [DecisionStackGroup] = []
    /// Whether any card shown would stack behind another (the Stack button has nothing to do otherwise).
    @State private var canStack = false
    /// How many replaced decisions the narrow column keeps behind their replacement, so its count does not read as filtered.
    @State private var columnStacked = 0
    /// The List view's stacks that are open (by the id of their top row), as Mail's expanded conversations.
    @State private var listExpanded: Set<Int> = []

    init(
        model: KnowledgeListModel<DecisionRow>, detail: KnowledgeDetailModel<DecisionsGetResult>, repoID: String, documentOpening: DocumentOpening?,
        editorOpening: EditorOpening? = nil, watches: DecisionWatchModel? = nil, selection: Int? = nil, grouping: DecisionsViewState.Grouping = .system,
        filters: DecisionsViewState.Filters = .init(), mode: DecisionsViewMode? = nil
    ) {
        forcedMode = mode
        self.model = model
        self.detail = detail
        self.repoID = repoID
        self.documentOpening = documentOpening
        self.editorOpening = editorOpening
        self.watches = watches
        let state = DecisionsViewState()
        state.grouping = grouping
        state.filters = filters
        _view = State(initialValue: state)
        _selection = State(initialValue: selection)
    }

    private var actions: KnowledgeActions {
        KnowledgeActions(repoID: repoID, documentOpening: documentOpening, editorOpening: editorOpening, navigation: navigation)
    }

    private var selected: ListEntry<DecisionRow>? { selection.flatMap { id in model.entries.first { $0.id == id } } }

    private var shown: DecisionsViewMode { forcedMode ?? DecisionsViewMode(rawValue: storedMode) ?? .cards }

    /// Where we are: the window's drill when it keeps one, else this screen's own.
    private var drill: DrillPlace { environmentPlace ?? .local($localPath) }

    /// The key of the open decision (only in Cards; List shows its page beside the list instead).
    private var openKey: String? { shown == .cards ? drill.item : nil }

    var body: some View {
        Group {
            if shown == .list { listScreen } else { navigatorScreen }
        }
        .environment(\.drillPlace, drill)
        .toolbar { toolbar }
        .listSearch(text: $view.filters.search, prompt: ShellText.knowledge("knowledge.decisions.search"), resultCount: view.shown)
        .lensTarget(DecisionLens.items(counts: view.lensCounts), selection: lensSelection)
        .onChange(of: model.reloads, initial: true) { view.update(model.entries); rebuildCards() }
        .onChange(of: model.entries.count) { view.update(model.entries); rebuildCards() }
        .onChange(of: profile) { rebuildCards() }
        .onChange(of: RowsSignature(revision: view.revision, cards: cardsRevision, open: openKey), initial: true) { rebuildRows() }
        .onChange(of: stackReplaced) { rebuildRows() }
        .onChange(of: selection) { _, id in
            // A replaced decision picked in List (a link, the palette, its replacement's page) opens its stack so it shows.
            guard let id, let stack = stackGroups.lazy.flatMap(\.stacks).first(where: { $0.under.contains { $0.id == id } }) else { return }
            listExpanded.insert(stack.id)
        }
        .decisionsStackTarget(stacked: $stackReplaced, canStack: canStack)
        .decisionsModeTarget(shown: shown) { storedMode = $0.rawValue }
        .onChange(of: shown, initial: true) {
            // The list shows its page beside it: a decision left open by the cards (or restored) is that page's selection.
            if shown == .list, let key = drill.item {
                selection = model.entries.first { $0.row.key == key }?.id ?? selection
                drill.leave()
            }
        }
        .onChange(of: openKey, initial: true) { _, key in
            // Whichever way a decision opened (a card, the narrow column, the window's Back and Forward), it is the selected one.
            if let key, let id = model.entries.first(where: { $0.row.key == key })?.id { selection = id }
        }
        .followsKnowledgeFocus(.decisions, model: model, key: \.key) { entry in
            selection = entry.id
            if shown == .cards { pick(entry.row.key) }
        }
    }

    private struct RowsSignature: Equatable {
        let revision: Int
        let cards: Int
        let open: String?
    }

    // MARK: List view (the page beside the list, as Mail)

    private var listScreen: some View {
        KnowledgeSplitScreen(
            model: model, emptyTitle: ShellText.knowledge("knowledge.decisions.empty"),
            emptyMessage: ShellText.knowledge("knowledge.decisions.emptyMessage"), symbolName: "signpost.right.and.left"
        ) {
            header
        } list: {
            listPane
        } detail: {
            Group {
                if let selected {
                    DecisionPage(row: selected.row, model: detail, reloads: model.reloads, actions: actions, select: pick, watchModel: watches)
                } else {
                    KnowledgeNothingSelected(title: ShellText.knowledge("knowledge.decisions.noneSelected"), symbolName: "signpost.right.and.left")
                }
            }
        }
    }

    // MARK: Cards view (the drill-in)

    /// The names the narrow column, the announcements and the states use.
    private var collection: DrillCollection {
        let title = PageNames.string(of: .decisions, register: register)
        return DrillCollection(id: "decisions", title: title, plural: title.lowercased(), singular: KnowledgeText.w("knowledge.decisions.singular", "decision"))
    }

    /// What the top line of the narrow column says about the list (section 8 of the spec), never replacing the rows.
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
            // The count says why it is short: a lens or a search is narrowing the list. (The open decision stays in the
            // column even when the narrowing hides it, so the rows can be one more than `view.shown`.)
            // Rows stacked behind their replacement still count as shown: stacking is not filtering.
            let listed = columnRows.count + columnStacked
            if listed != view.total || view.filters.menuCount > 0 || !view.filters.search.isEmpty || view.filters.lens != .all {
                return .filtered(shown: listed, total: view.total) {
                    view.filters = DecisionsViewState.Filters()
                }
            }
            return .ready
        }
    }

    private var navigatorScreen: some View {
        DrillContainer(
            collection: collection, rows: columnRows, state: listState,
            style: DrillFlightStyle(pageTitleFont: Font.ds.title1, detailBackground: Color.ds.bgContent),
            rowMenu: { row in
                // The column's rows have the same menu as a card: open the source, Quick Look, copy, show the system.
                guard let entry = model.entries.first(where: { $0.row.key == row.key }) else { return AnyView(EmptyView()) }
                return AnyView(rowMenu(entry.row))
            }
        ) { context in
            overview(context)
        } detail: { context in
            detailPage(context)
        }
    }

    /// The loading, failure and empty states fill the window; otherwise the header (lenses, filter, grouping) over the cards.
    @ViewBuilder private func overview(_ context: DrillOverviewContext) -> some View {
        switch model.phase {
        case .loading:
            if let indexing = model.indexing { KnowledgeIndexingView(indexing: indexing) } else { StateView.loading() }
        case let .failed(error):
            StateView.failure(error) { model.retry() }
        case .ready:
            if model.entries.isEmpty, let indexing = model.indexing {
                KnowledgeIndexingView(indexing: indexing)
            } else if model.entries.isEmpty {
                StateView.empty(
                    symbol: "signpost.right.and.left", title: ShellText.knowledge("knowledge.decisions.empty"),
                    message: ShellText.knowledge("knowledge.decisions.emptyMessage"))
            } else {
                VStack(spacing: 0) {
                    header
                    Divider()
                    cardsOrNothing(context)
                    loadMore
                }
            }
        }
    }

    @ViewBuilder private func cardsOrNothing(_ context: DrillOverviewContext) -> some View {
        if view.groups.isEmpty, view.filters.lens != .all, view.filters.isEmpty {
            KnowledgeLensEmpty(symbolName: view.filters.lens.symbolName, lens: view.filters.lens.title, help: view.filters.lens.help) {
                view.filters.lens = .all
            }
        } else if view.groups.isEmpty {
            KnowledgeNothingMatches(search: view.filters.search, clear: { view.clearFilters() }, clearSearch: { view.filters.search = "" })
        } else {
            DecisionsOverview(
                groups: stackGroups, cards: cards, register: profile.wordRegister, selection: $selection, reveal: context.reveal,
                open: { entry in
                    selection = entry.id
                    drill.enter(entry.row.key)
                },
                menu: { entry in cardMenu(entry.row) }
            )
            .quickLooks($preview) { LocalFiles.url(root: localRoot, path: selected?.row.sourcePath) }
            .copiesLink(of: selected.map { PlumbLink(target: .decision(repoID: repoID, key: $0.row.key)) })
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

    /// The open decision's page. It shows its header at once; its sections are read for `loadKey`, which waits for the
    /// arrow keys to settle. Before the list has arrived (a relaunch into a decision) there is no row yet, so it says so.
    @ViewBuilder private func detailPage(_ context: DrillDetailContext<DecisionRowContent>) -> some View {
        if let entry = model.entries.first(where: { $0.row.key == context.key }) {
            DecisionPage(
                row: entry.row, model: detail, reloads: model.reloads, actions: actions, select: pick, watchModel: watches,
                loadKey: context.loadKey)
        } else {
            switch model.phase {
            case let .failed(error): StateView.failure(error) { model.retry() }
            default: StateView.loading()
            }
        }
    }

    /// Builds the column's rows: the list as the overview shows it (lens, search, grouping and sort carried over), one row per
    /// decision key. The open decision stays in the column even when a lens or the search hides it, so the highlight never
    /// vanishes and "Back" has a place to return to. Stacked, a replaced decision is not a row of its own: its replacement's
    /// row says how many are behind it. Opened from that decision's page, it shows right under its replacement.
    private func rebuildRows() {
        let groups = rebuildStacks()
        let register = profile.wordRegister
        func card(_ entry: ListEntry<DecisionRow>) -> DecisionCardContent { cards[entry.id] ?? DecisionCardContent.make(entry.row, register: register) }
        var seen = Set<String>()
        var rows: [DecisionRowContent] = []
        var stacked = Set<String>()
        for stack in groups.lazy.flatMap(\.stacks) where seen.insert(stack.top.row.key).inserted {
            let behind = stack.under.filter { stacked.insert($0.row.key).inserted && $0.row.key != stack.top.row.key }
            rows.append(DecisionRowContent(key: stack.top.row.key, card: card(stack.top), behind: behind.count))
            if let open = openKey, let entry = behind.first(where: { $0.row.key == open }), seen.insert(open).inserted {
                rows.append(DecisionRowContent(key: open, card: card(entry)))
            }
        }
        stacked.subtract(seen)
        if let open = openKey, !seen.contains(open), !stacked.contains(open), let entry = model.entries.first(where: { $0.row.key == open }) {
            rows.insert(DecisionRowContent(key: open, card: card(entry)), at: 0)
        }
        columnStacked = stacked.count
        columnRows = rows
    }

    /// Builds the overview's stacks from the groups as they stand (lens, search, grouping and sort carried over).
    @discardableResult private func rebuildStacks() -> [DecisionStackGroup] {
        let groups = DecisionStacks.make(view.groups, stacked: stackReplaced)
        canStack = DecisionStacks.canStack(view.groups)
        stackGroups = groups
        return groups
    }

    // MARK: View control

    @ToolbarContentBuilder private var toolbar: some ToolbarContent {
        ToolbarItemGroup(placement: .automatic) {
            Picker(selection: Binding(get: { shown }, set: { storedMode = $0.rawValue })) {
                ForEach(DecisionsViewMode.allCases) { mode in
                    Text(verbatim: mode.title).tag(mode)
                }
            } label: {
                Text(verbatim: KnowledgeText.w("knowledge.decisions.view.picker", "View"))
            }
            .pickerStyle(.segmented)
            .help(Text(verbatim: KnowledgeText.w(
                "knowledge.decisions.view.help", "Cards show every decision across the window. List shows them in a list with the decision beside it.")))
        }
    }

    // MARK: Header

    private var lensSelection: Binding<String> {
        Binding(get: { view.filters.lens.rawValue }, set: { view.filters.lens = DecisionLens(rawValue: $0) ?? .all })
    }

    /// The title, its count, the filter and "more" buttons, and the lens capsules (as above Mail's message list).
    private var header: some View {
        LensHeader(
            title: PageNames.title(of: .decisions, register: register), subtitle: subtitle, items: DecisionLens.items(counts: view.lensCounts),
            selection: lensSelection, horizontalPadding: 16
        ) {
            stackButton
            filterMenu
            moreMenu
        }
    }

    /// Stack / Unstack: says what a click will do, and is dimmed (with a tooltip saying why) when nothing shown replaced
    /// another decision that is shown.
    private var stackButton: some View {
        Button { stackReplaced.toggle() } label: {
            Label {
                Text(verbatim: stackReplaced ? DecisionStackWords.unstackTitle : DecisionStackWords.stackTitle)
            } icon: {
                Image(systemName: stackReplaced ? "square.stack.3d.down.right" : "square.stack")
            }
        }
        .disabled(!canStack)
        .help(Text(verbatim: DecisionStackWords.buttonHelp(stacked: stackReplaced, canStack: canStack)))
    }

    /// "Accepted · 4 decisions": the lens, when it is not All, then the count.
    private var subtitle: String {
        let count = String(localized: ShellText.knowledge("knowledge.decisions.count \(Int64(view.shown))"))
        guard view.filters.lens != .all else { return count }
        return String(localized: ShellText.knowledge("knowledge.subtitle.lens \(view.filters.lens.title) \(count)"))
    }

    /// Group By and Sort By, in the "more" button (the Documents page puts them there too).
    private var moreMenu: some View {
        Menu {
            Menu {
                Picker(selection: $view.grouping) {
                    ForEach(DecisionsViewState.Grouping.allCases) { Text(verbatim: KnowledgeText.decisionGrouping($0)).tag($0) }
                } label: { EmptyView() }
                .pickerStyle(.inline)
            } label: { Text(ShellText.knowledge("knowledge.groupBy")) }
            .help(Text(ShellText.knowledge("knowledge.groupBy.help")))
            Menu {
                Picker(selection: $view.sortKey) {
                    ForEach(DecisionsViewState.SortKey.allCases) { Text(verbatim: KnowledgeText.decisionSort($0)).tag($0) }
                } label: { EmptyView() }
                .pickerStyle(.inline)
            } label: { Text(ShellText.knowledge("knowledge.sortBy")) }
            .help(Text(ShellText.knowledge("knowledge.decisions.sort.help")))
            Divider()
            Toggle(isOn: $stackReplaced) { Text(verbatim: DecisionStackWords.menuTitle) }
                .disabled(!canStack)
                .help(Text(verbatim: DecisionStackWords.buttonHelp(stacked: stackReplaced, canStack: canStack)))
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
                    ForEach(view.statuses, id: \.self) { Text(verbatim: KnowledgeText.decisionStatus($0)).tag(String?.some($0)) }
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
            Menu {
                Picker(selection: $view.filters.source) {
                    Text(ShellText.knowledge("knowledge.filter.allSources")).tag(String?.none)
                    Divider()
                    ForEach(view.sources, id: \.self) { Text(verbatim: KnowledgeText.decisionSource($0)).tag(String?.some($0)) }
                } label: { EmptyView() }
                .pickerStyle(.inline)
            } label: { Text(ShellText.knowledge("knowledge.filter.source")) }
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

    // MARK: List

    @ViewBuilder private var listPane: some View {
        if view.groups.isEmpty, view.filters.lens != .all, view.filters.isEmpty {
            KnowledgeLensEmpty(symbolName: view.filters.lens.symbolName, lens: view.filters.lens.title, help: view.filters.lens.help) {
                view.filters.lens = .all
            }
        } else if view.groups.isEmpty {
            KnowledgeNothingMatches(search: view.filters.search, clear: { view.clearFilters() }, clearSearch: { view.filters.search = "" })
        } else {
            List(selection: $selection) {
                ForEach(stackGroups) { group in
                    Section {
                        ForEach(group.stacks) { stack in listStack(stack) }
                    } header: {
                        HStack(spacing: DS.Space.s) {
                            Text(verbatim: group.title)
                            Text(group.count, format: .number).monospacedDigit().foregroundStyle(.secondary)
                            if group.stackedCount > 0 {
                                Text(verbatim: "· " + DecisionStackWords.stacked(group.stackedCount)).foregroundStyle(.secondary)
                            }
                        }
                        .accessibilityElement(children: .combine)
                        .help(group.id == DecisionsViewState.possibleID ? KnowledgeText.w("word.group.possibleDecisions.help", "Suggested by on-device AI from the text of your documents. Nobody has confirmed them.") : "")
                    }
                }
            }
            .listStyle(.inset)
            .contextMenu(forSelectionType: Int.self) { ids in
                if let entry = ids.first.flatMap(entry(for:)) { rowMenu(entry.row) }
            } primaryAction: { ids in
                if let entry = ids.first.flatMap(entry(for:)) { open(entry.row) }
            }
            .onKeyPress(.return, phases: .down) { press in
                // ⌘↩ opens the source in a new tab and ⌥↩ in a new window; a plain Return is the list's own open.
                guard let row = selected?.row, press.modifiers.contains(.command) || press.modifiers.contains(.option) else { return .ignored }
                open(row, placement: press.modifiers.contains(.option) ? .init(.newWindow) : .init(.newTab, inBackground: false))
                return .handled
            }
            .quickLooks($preview) { LocalFiles.url(root: localRoot, path: selected?.row.sourcePath) }
            .copiesLink(of: selected.map { PlumbLink(target: .decision(repoID: repoID, key: $0.row.key)) })
            .accessibilityLabel(Text(ShellText.knowledge("knowledge.decisions.list")))
        }
    }

    /// One stack of the List view. A decision with nothing behind it is a plain row. One with replaced decisions behind it
    /// is a disclosure row, as Mail shows a conversation: the triangle (or → and ←) shows and hides the replaced decisions
    /// under it, and the row says how many there are.
    @ViewBuilder private func listStack(_ stack: DecisionStack) -> some View {
        let register = profile.wordRegister
        let top = cards[stack.top.id] ?? DecisionCardContent.make(stack.top.row, register: register)
        if stack.under.isEmpty {
            DecisionRowCard(card: top, register: register).tag(stack.top.id)
        } else {
            DisclosureGroup(isExpanded: Binding(
                get: { listExpanded.contains(stack.id) },
                set: { open in if open { listExpanded.insert(stack.id) } else { listExpanded.remove(stack.id) } }
            )) {
                ForEach(stack.under) { entry in
                    DecisionRowCard(card: cards[entry.id] ?? DecisionCardContent.make(entry.row, register: register), register: register).tag(entry.id)
                }
            } label: {
                VStack(alignment: .leading, spacing: 0) {
                    DecisionRowCard(card: top.stacked(behind: stack.under.count), register: register)
                    Label {
                        Text(verbatim: DecisionStackWords.stacked(stack.under.count))
                    } icon: {
                        Image(systemName: "square.stack")
                    }
                    .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    .help(Text(verbatim: DecisionStackWords.help))
                    .accessibilityHidden(true)
                }
                .tag(stack.top.id)
            }
        }
    }

    /// Works out the text of every card: at once for a small list, off the main thread for a big one.
    private func rebuildCards() {
        let entries = model.entries
        let register = profile.wordRegister
        if entries.count <= 300 {
            cards = Dictionary(uniqueKeysWithValues: entries.map { ($0.id, DecisionCardContent.make($0.row, register: register)) })
            cardsRevision += 1
            return
        }
        Task {
            let built = await Task.detached(priority: .userInitiated) {
                Dictionary(uniqueKeysWithValues: entries.map { ($0.id, DecisionCardContent.make($0.row, register: register)) })
            }.value
            if entries.count == model.entries.count {
                cards = built
                cardsRevision += 1
            }
        }
    }

    private func entry(for id: Int) -> ListEntry<DecisionRow>? { model.entries.first { $0.id == id } }

    /// A card's menu: the same commands as a row of the list, with going into the decision first.
    @ViewBuilder private func cardMenu(_ row: DecisionRow) -> some View {
        Button { drill.enter(row.key) } label: { Text(verbatim: KnowledgeText.w("decision.menu.open", "Open Decision")) }
        Divider()
        rowMenu(row)
    }

    @ViewBuilder private func rowMenu(_ row: DecisionRow) -> some View {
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
        if navigation != nil, let system = row.subsystem, !system.isEmpty {
            Button { actions.showSystem(system) } label: { Text(ShellText.knowledge(register == .plain ? "knowledge.plain.menu.showSystem" : "knowledge.menu.showSystem")) }
        }
        Button { copyBrief(row) } label: { Text(verbatim: CommandText.copyForAI(register: register)) }
        Button { actions.copy(row.title) } label: { Text(ShellText.knowledge("knowledge.menu.copyTitle")) }
        CopyLinkMenuItem(link: PlumbLink(target: .decision(repoID: repoID, key: row.key)))
    }

    /// Return or a double-click opens the decision's source (Finder's "open" on a row).
    private func open(_ row: DecisionRow, placement: DocumentOpening.Placement? = nil) {
        actions.openSource(docUID: row.sourceDocUID, path: row.sourcePath, line: row.sourceLine, placement: placement)
    }

    /// Copies the brief of `row`; it reads the page of a row that is not the open one first, so the brief is whole.
    private func copyBrief(_ row: DecisionRow) {
        let actions = actions
        let detail = detail
        Task {
            let result = try? await detail.read(row.key)
            actions.copyWithAnnouncement(KnowledgeBrief.decision(row, detail: result))
        }
    }

    /// Goes to the decision with `key` (a replaced or replacing one, a link, the palette), clearing the filters that hide it. In
    /// Cards it is the open decision (picking another in the column replaces the history step, as Mail does); in List it is
    /// the selected row.
    private func pick(_ key: String) {
        guard let entry = model.entries.first(where: { $0.row.key == key }) else { return }
        if !DecisionsViewState.matches(entry.row, view.filters) { view.filters = DecisionsViewState.Filters() }
        selection = entry.id
        guard shown == .cards else { return }
        if drill.item == nil { drill.enter(key) } else if drill.item != key { drill.select(key) }
    }
}

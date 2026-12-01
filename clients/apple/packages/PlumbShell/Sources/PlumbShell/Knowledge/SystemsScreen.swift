import PlumbClient
import PlumbDesign
import SwiftUI

/// The Systems screen (APP_DESIGN 4.5.4 and 4.5.5, design/ideas.systems-redesign.md): the systems Plumb found as
/// cards (Gallery), a map of how they connect (not built yet) or a table (List), and the selected system's page beside
/// it. The view is the window's choice (like Documents' View as, ⌥⌘1 to ⌥⌘3), starting on the profile's default:
/// Gallery for a reader, List for a developer. The view switch is in the window toolbar; the title, the count, the lens
/// capsules and Sort By are above the list, as above Mail's message list. Coverage is the "Thinly documented" lens and
/// the "Least documented first" sort.
///
/// Going into a system (design/ideas.drill-in-navigation.md): in Gallery and Map, picking a system makes its card the
/// page across the window, and the other systems slim down to a narrow column on the left (`DrillContainer`: the card
/// flies into the page, the others into their rows, the sidebar slides away). Back (the toolbar's back arrow, the
/// breadcrumb, ⌘[, Esc, ⌘↑, a swipe, Go › Back) plays it in reverse. List keeps its Mail-style table with the page
/// beside it.
struct SystemsScreen: View {
    let model: KnowledgeListModel<SystemRow>
    let detail: KnowledgeDetailModel<SystemsGetResult>
    let repoID: String
    let documentOpening: DocumentOpening?
    let editorOpening: EditorOpening?
    /// Decisions per system key, once the host loads them (`systems.list` does not carry them); nil leaves the
    /// decisions count off the cards.
    let decisionCounts: [String: Int64]?
    /// Where the Map view reads `systems.graph`; nil (renders and tests) shows the Map's not-ready note.
    let mapScope: Scope?
    let mapBackend: (any ShellBackend)?
    /// Forces the view (renders and tests); nil uses the window's choice, else the profile's default.
    private let forcedMode: SystemsViewMode?
    /// The window's own choice of view, remembered per window like Finder's view options.
    @SceneStorage("systems.view") private var choice: ProfileChoice<SystemsViewMode> = .profileDefault
    /// Read so a profile change in Settings redraws the screen at once.
    @AppStorage(ProfileDefaults.key) private var profileRaw = ""
    @State private var view = SystemsViewState()
    @State private var selection: Int?
    @State private var columns = TableColumnCustomization<ListEntry<SystemRow>>()
    @Environment(\.knowledgeNavigation) private var navigation
    /// Where the window says we are inside the Systems page (the window's history).
    @Environment(\.drillPlace) private var environmentPlace
    @Environment(\.systemIconStore) private var environmentIcons
    /// The profile's word register, set by `SystemsHost`: a reader's page is "Project areas".
    @Environment(\.wordRegister) private var register
    /// The open system when the window gives no history to keep it in (renders, tests).
    @State private var localPath: DrillPath?
    @State private var returnMemory = DrillReturnMemory()
    /// Whose Change Icon popover is open, and which view it points at.
    @State private var iconRequest: SystemIconRequest?
    /// What the keyword matcher reads of every system, kept as the list changes so the popover never works it out.
    @State private var iconInputs: [SystemIconInput] = []
    @State private var preview: URL?
    @Environment(\.repositoryLocalRoot) private var localRoot
    /// The map's model lives here, so the map keeps its picture and zoom while a system is open.
    @State private var mapModel: SystemsMapModel?

    init(
        model: KnowledgeListModel<SystemRow>, detail: KnowledgeDetailModel<SystemsGetResult>, repoID: String, documentOpening: DocumentOpening?,
        editorOpening: EditorOpening?, decisionCounts: [String: Int64]? = nil, mode: SystemsViewMode? = nil, selection: Int? = nil,
        mapScope: Scope? = nil, mapBackend: (any ShellBackend)? = nil
    ) {
        self.mapScope = mapScope
        self.mapBackend = mapBackend
        if let mapScope, let mapBackend { _mapModel = State(initialValue: SystemsMapModel(scope: mapScope, backend: mapBackend)) }
        self.model = model
        self.detail = detail
        self.repoID = repoID
        self.documentOpening = documentOpening
        self.editorOpening = editorOpening
        self.decisionCounts = decisionCounts
        forcedMode = mode
        _selection = State(initialValue: selection)
    }

    /// The view on show: this window's choice, else "Always use", else the profile's default.
    private var shown: SystemsViewMode {
        if let forcedMode { return forcedMode }
        _ = profileRaw
        return ProfileDefaults.value(of: SystemsPage.viewSetting, choice: choice)
    }

    private var selected: ListEntry<SystemRow>? { selection.flatMap { id in model.entries.first { $0.id == id } } }

    private var iconStore: SystemIconStore { environmentIcons ?? SystemsIcons.shared }

    /// Where we are: the window's drill when it keeps one, else this screen's own.
    private var drill: DrillPlace { environmentPlace ?? .local($localPath) }

    /// The key of the open system.
    private var openKey: String? { drill.item }

    /// The open system's row, only in Gallery and Map (List shows its page beside the table instead).
    private var openEntry: ListEntry<SystemRow>? {
        guard shown != .list, let openKey else { return nil }
        return model.entries.first { $0.row.key == openKey }
    }

    var body: some View {
        Group {
            if shown == .list { listScreen } else { navigatorScreen }
        }
        .environment(\.drillPlace, drill)
        .environment(\.systemIconStore, iconStore)
        .toolbar { toolbar }
        .quickLooks($preview) { LocalFiles.url(root: localRoot, path: (openEntry ?? selected)?.row.sourceOfTruthPath) }
        .copiesLink(of: (openEntry ?? selected).map { PlumbLink(target: .system(repoID: repoID, key: $0.row.key)) })
        .lensTarget(SystemLens.items(counts: view.lensCounts), selection: lensSelection)
        .listSearch(text: $view.search, prompt: ShellText.knowledge(register == .plain ? "knowledge.plain.systems.search" : "knowledge.systems.search"), resultCount: view.shown)
        .onChange(of: model.reloads, initial: true) { view.update(model.entries) }
        .onChange(of: model.entries.count) { view.update(model.entries) }
        .onChange(of: decisionCounts, initial: true) { view.setDecisionCounts(decisionCounts) }
        .onChange(of: register) { view.reword(register) }
        .onChange(of: shown) {
            // Another view of the systems: show it, not the page that was open in the last one. The system stays picked.
            if let key = openKey { selection = model.entries.first { $0.row.key == key }?.id ?? selection }
            if openKey != nil { drill.leave() }
        }
        .onChange(of: openKey, initial: true) { _, key in
            // Whichever way a system opened (a card, the narrow column, the window's Back and Forward), it is the selected one.
            if let key, let id = model.entries.first(where: { $0.row.key == key })?.id { selection = id }
        }
        .task(id: IconSignature(repoID: repoID, reloads: model.reloads, count: model.entries.count)) {
            // Every system gets an icon once, and keeps it (a stored pick is never recomputed).
            iconInputs = model.entries.map { SystemsIcons.input($0.row) }
            if let client = mapBackend?.aiClient { iconStore.usePicker(AIIconPicker(source: client)) }
            if !iconInputs.isEmpty { await iconStore.assign(iconInputs, in: repoID) }
        }
        .focusedSceneValue(\.systemIconTarget, iconTarget)
        .focusedSceneValue(\.systemsViewTarget, SystemsViewTarget(shown: shown) { choice = .chosen($0) })
        .followsKnowledgeFocus(.systems, model: model, key: \.key) { entry in
            selection = entry.id
            if shown != .list { enter(entry.row.key) }
        }
    }

    // MARK: Going into a system

    /// Goes into a system (Return or a double-click on the map, a card's menu): its card becomes its page.
    private func enter(_ key: String) {
        guard key != openKey else { return }
        selection = model.entries.first { $0.row.key == key }?.id
        drill.enter(key)
    }

    // MARK: Icons

    private struct IconSignature: Hashable {
        let repoID: String
        let reloads: Int
        let count: Int
    }

    private func icon(of key: String) -> String { iconStore.symbol(forSystem: key, in: repoID) }

    /// Opens Change Icon… for a system. On the table the popover points at the page beside it, so that system is selected first.
    private func changeIcon(_ key: String, at anchor: SystemIconRequest.Anchor) {
        if anchor == .page, let id = model.entries.first(where: { $0.row.key == key })?.id { selection = id }
        iconRequest = SystemIconRequest(key: key, anchor: anchor)
    }

    /// Edit › Change Icon…: the open system, else the selected one. Not on the bare map, which has no icon to point at.
    private var iconTarget: SystemIconTarget {
        let key = openKey ?? selected?.row.key
        let onMap = shown == .map && openKey == nil
        return SystemIconTarget(canChange: key != nil && !onMap) {
            guard let key else { return }
            changeIcon(key, at: openKey != nil || shown == .list ? .page : .card)
        }
    }

    /// The hidden view the popover points at: behind a card, a row of the narrow column or the page's icon.
    @ViewBuilder private func iconAnchor(_ key: String, _ anchor: SystemIconRequest.Anchor) -> some View {
        if let input = iconInputs.first(where: { $0.key == key }) {
            Color.clear.allowsHitTesting(false).accessibilityHidden(true)
                .changeIconPopover(
                    isPresented: Binding(
                        get: { iconRequest == SystemIconRequest(key: key, anchor: anchor) },
                        set: { if !$0, iconRequest == SystemIconRequest(key: key, anchor: anchor) { iconRequest = nil } }),
                    system: input, among: iconInputs, repoID: repoID, store: iconStore)
        }
    }

    // MARK: List (Mail-style: the table, the page beside it)

    private var listScreen: some View {
        KnowledgeSplitScreen(
            model: model, emptyTitle: ShellText.knowledge(register == .plain ? "knowledge.plain.systems.empty" : "knowledge.systems.empty"),
            emptyMessage: ShellText.knowledge("knowledge.systems.emptyMessage"), symbolName: "cube", listIdealWidth: 640
        ) {
            header
        } list: {
            if let empty = narrowedToNothing { empty } else { table }
        } detail: {
            Group {
                if let selected {
                    page(for: selected)
                } else {
                    KnowledgeNothingSelected(title: ShellText.knowledge(register == .plain ? "knowledge.plain.systems.noneSelected" : "knowledge.systems.noneSelected"), symbolName: "cube")
                }
            }
        }
    }

    private func page(for entry: ListEntry<SystemRow>, loadKey: String? = nil) -> some View {
        let key = entry.row.key
        return SystemPage(
            row: entry.row, model: detail, reloads: model.reloads, repoID: repoID, documentOpening: documentOpening, editorOpening: editorOpening,
            icon: SystemPageIcon(symbol: icon(of: key), change: { changeIcon(key, at: .page) }, anchor: AnyView(iconAnchor(key, .page))),
            loadKey: loadKey)
    }

    /// The search or the lens left nothing: say so, and offer to clear it (never a blank list).
    private var narrowedToNothing: AnyView? {
        if view.shown == 0, view.count > 0, !view.search.isEmpty {
            AnyView(SearchEmptyView(query: view.search) { view.clearSearch() })
        } else if view.shown == 0, view.count > 0, view.lens != .all {
            AnyView(KnowledgeLensEmpty(symbolName: view.lens.symbolName, lens: view.lens.title, help: view.lens.help) { view.lens = .all })
        } else {
            nil
        }
    }

    // MARK: Gallery and Map (the card becomes the page; the other systems become a narrow column)

    @ViewBuilder private var navigatorScreen: some View {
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
                        symbol: "cube", title: ShellText.knowledge(register == .plain ? "knowledge.plain.systems.empty" : "knowledge.systems.empty"), message: ShellText.knowledge("knowledge.systems.emptyMessage"))
                }
            } else {
                navigator
            }
        }
    }

    /// The names the narrow column, the announcements and the states use: "systems", or a reader's "project areas".
    private var collection: DrillCollection {
        let title = PageNames.string(of: .systems, register: register)
        return DrillCollection(
            id: "systems", title: title, plural: title.lowercased(), singular: SystemsGalleryText.string(register == .plain ? "systems.plain.singular" : "systems.singular"))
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
            if view.shown != view.count {
                return .filtered(shown: view.shown, total: view.count) {
                    view.clearSearch()
                    view.lens = .all
                }
            }
            return .ready
        }
    }

    private var navigator: some View {
        let rows = view.cards.map { SystemRowContent(card: $0, symbol: icon(of: $0.key)) }
        return DrillContainer(
            collection: collection, rows: rows, state: listState,
            style: DrillFlightStyle(pageTitleFont: Font.ds.title1, detailBackground: Color.ds.bgContent),
            rowMenu: { row in AnyView(rowMenuForColumn(row.key)) },
            rowAnchor: { row in AnyView(iconAnchor(row.key, .row)) }
        ) { context in
            VStack(spacing: 0) {
                header.padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.s)
                Divider()
                if let empty = narrowedToNothing { empty } else { overview(context) }
                loadMore
            }
        } detail: { context in
            if let nested = context.nested, nested.kind == .decisions {
                NestedDecisionPage(
                    ref: nested,
                    actions: KnowledgeActions(repoID: repoID, documentOpening: documentOpening, editorOpening: editorOpening, navigation: navigation)
                )
                .id(nested)
                .transition(.opacity)
            } else if let entry = model.entries.first(where: { $0.row.key == context.key }) {
                page(for: entry, loadKey: context.loadKey)
            } else {
                StateView.loading()
            }
        }
    }

    /// The Gallery or the Map, whichever is chosen.
    @ViewBuilder private func overview(_ context: DrillOverviewContext) -> some View {
        switch shown {
        case .map:
            if let mapModel {
                SystemsMapView(model: mapModel, documentOpening: documentOpening) { key in enter(key) }
            } else {
                SystemsMapNotBuilt()
            }
        default:
            SystemsGalleryView(
                cards: view.cards, selection: $selection, icon: { icon(of: $0.key) }, memory: returnMemory, reveal: context.reveal,
                open: { id in if let entry = model.entries.first(where: { $0.id == id }) { enter(entry.row.key) } },
                menu: { id in galleryMenu(id) }, anchor: { iconAnchor($0.key, .card) })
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

    @ToolbarContentBuilder private var toolbar: some ToolbarContent {
        ToolbarItemGroup(placement: .automatic) {
            Picker(selection: Binding(get: { shown }, set: { choice = .chosen($0) })) {
                ForEach(SystemsViewMode.allCases) { mode in
                    Text(mode.title).tag(mode)
                }
            } label: {
                Text(SystemsGalleryText.resource("systems.view.picker"))
            }
            .pickerStyle(.segmented)
            .help(Text(SystemsGalleryText.resource(register == .plain ? "systems.plain.view.help" : "systems.view.help")))
            .profileSeal(choice: $choice, setting: SystemsPage.viewSetting)
        }
    }

    // MARK: Header

    private var lensSelection: Binding<String> {
        Binding(get: { view.lens.rawValue }, set: { view.lens = SystemLens(rawValue: $0) ?? .all })
    }

    /// The title, its count, Sort By in the "more" button, and the lens capsules (as above Mail's message list).
    private var header: some View {
        LensHeader(
            title: PageNames.title(of: .systems, register: register), subtitle: subtitle, items: SystemLens.items(counts: view.lensCounts),
            selection: lensSelection, horizontalPadding: 16
        ) {
            Menu {
                Picker(selection: Binding(get: { view.sortKey }, set: { if let key = $0 { view.sort(by: key) } })) {
                    ForEach(SystemsViewState.SortKey.allCases) { key in
                        Text(verbatim: KnowledgeText.systemSort(key, register: register)).tag(Optional(key))
                    }
                } label: { EmptyView() }
                .pickerStyle(.inline)
            } label: {
                Label { Text(ShellText.knowledge("knowledge.systems.sortBy")) } icon: { Image(systemName: "arrow.up.arrow.down") }
            }
            .menuIndicator(.hidden)
            .help(Text(ShellText.knowledge(register == .plain ? "knowledge.plain.systems.sort.help" : "knowledge.systems.sort.help")))
        }
    }

    /// "Thinly documented · 4 systems": the lens, when it is not All, then the count.
    private var subtitle: String {
        var count = String(localized: register == .plain ? ShellText.knowledge("knowledge.plain.systems.count \(Int64(view.shown))") : ShellText.knowledge("knowledge.systems.count \(Int64(view.shown))"))
        if view.shownPlanned > 0 { count = String(localized: ShellText.knowledge("knowledge.systems.count.planned \(count) \(Int64(view.shownPlanned))")) }
        guard view.lens != .all else { return count }
        return String(localized: ShellText.knowledge("knowledge.subtitle.lens \(view.lens.title) \(count)"))
    }

    private var table: some View {
        Table(view.sorted, selection: $selection, sortOrder: $view.sortOrder, columnCustomization: $columns) {
            TableColumn(Text(ShellText.knowledge("knowledge.column.name")), value: \.row.title, comparator: .localizedStandard) { entry in
                Text(verbatim: entry.row.title).lineLimit(1)
            }
            .width(min: 110, ideal: 140)
            .customizationID("name")
            .disabledCustomizationBehavior(.visibility)
            TableColumn(Text(ShellText.knowledge("knowledge.column.status")), value: \.row.status) { entry in
                KnowledgeStatusPill(
                    title: KnowledgeText.systemStatusShort(entry.row.status), help: KnowledgeText.systemStatusHelp(entry.row.status),
                    tint: KnowledgeTint.system(entry.row.status)
                )
            }
            .width(min: 70, ideal: 80)
            .customizationID("status")
            TableColumn(Text(ShellText.knowledge("knowledge.column.docs")), value: \.row.documentCount) { entry in
                Text(entry.row.documentCount, format: .number).monospacedDigit()
            }
            .width(min: 36, ideal: 44)
            .alignment(.trailing)
            .customizationID("docs")
            TableColumn(Text(ShellText.knowledge("knowledge.column.code")), value: \.row.sourceFiles) { entry in
                Text(entry.row.sourceFiles, format: .number).monospacedDigit()
            }
            .width(min: 36, ideal: 44)
            .alignment(.trailing)
            .customizationID("code")
            TableColumn(Text(ShellText.knowledge("knowledge.column.source")), value: \.row.sourceSortKey) { entry in
                SystemSourceCell(row: entry.row)
            }
            .width(min: 110, ideal: 150)
            .customizationID("source")
            TableColumn(Text(ShellText.knowledge("knowledge.column.freshness")), value: \.row.freshnessRank) { entry in
                SystemFreshnessCell(band: entry.row.freshness)
            }
            .width(min: 80, ideal: 90)
            .customizationID("freshness")
            TableColumn(Text(ShellText.knowledge("knowledge.column.open")), value: \.row.openCount) { entry in
                Text(entry.row.openCount, format: .number).monospacedDigit()
                    .foregroundStyle(entry.row.openCount > 0 ? Color.ds.labelPrimary : Color.ds.labelTertiary)
                    .help(Text(ShellText.knowledge(register == .plain ? "knowledge.plain.column.open.help" : "knowledge.column.open.help")))
            }
            .width(min: 36, ideal: 44)
            .alignment(.trailing)
            .customizationID("open")
            TableColumn(Text(ShellText.knowledge("knowledge.column.changes")), value: \.row.changedRecently) { entry in
                SystemChangesCell(count: entry.row.changedRecently)
            }
            .width(min: 36, ideal: 44)
            .alignment(.trailing)
            .customizationID("changes")
            TableColumn(Text(ShellText.knowledge("knowledge.column.documentation")), value: \.row.coverage) { entry in
                KnowledgeStatusPill(
                    title: KnowledgeText.coverage(entry.row.coverage), help: KnowledgeText.coverageHelp(entry.row.coverage),
                    tint: KnowledgeTint.coverage(entry.row.coverage)
                )
            }
            .width(min: 90, ideal: 120)
            .customizationID("coverage")
            .defaultVisibility(.hidden)
            TableColumn(Text(ShellText.knowledge("knowledge.column.lines")), value: \.row.sourceLines) { entry in
                Text(entry.row.sourceLines, format: .number).monospacedDigit()
            }
            .width(min: 50, ideal: 70)
            .alignment(.trailing)
            .customizationID("lines")
            .defaultVisibility(.hidden)
        }
        .contextMenu(forSelectionType: Int.self) { ids in
            if let id = ids.first, let entry = view.sorted.first(where: { $0.id == id }) {
                rowMenu(entry.row)
            }
        } primaryAction: { ids in
            if let id = ids.first, let entry = view.sorted.first(where: { $0.id == id }) { open(entry.row) }
        }
        .accessibilityLabel(Text(PageNames.title(of: .systems, register: register)))
    }

    @ViewBuilder private func galleryMenu(_ id: Int) -> some View {
        if let entry = model.entries.first(where: { $0.id == id }) { rowMenu(entry.row, entersPage: true, iconAnchor: .card) }
    }

    /// The context menu of a row of the narrow column: the same commands as a card.
    @ViewBuilder private func rowMenuForColumn(_ key: String) -> some View {
        if let entry = model.entries.first(where: { $0.row.key == key }) { rowMenu(entry.row, iconAnchor: .row) }
    }

    @ViewBuilder private func rowMenu(_ row: SystemRow, entersPage: Bool = false, iconAnchor: SystemIconRequest.Anchor = .page) -> some View {
        if entersPage {
            Button { enter(row.key) } label: { Text(ShellText.window("window.open.open")) }
            Divider()
        }
        Button { changeIcon(row.key, at: iconAnchor) } label: { Text(SystemIconText.changeIconTitle) }
        Divider()
        if navigation != nil, let root = row.rootPaths.first {
            Button { openFolder(root) } label: { Text(ShellText.knowledge("knowledge.systems.openFolder")) }
        }
        if documentOpening != nil, row.sourceOfTruthPath != nil {
            Button { openSource(row) } label: { Text(ShellText.knowledge("knowledge.systems.openSource")) }
        }
        if let url = LocalFiles.url(root: localRoot, path: row.sourceOfTruthPath) {
            Button { preview = url } label: { Text(ShellText.library("library.documents.menu.quickLook")) }
            Button { LocalFiles.reveal(url) } label: { Text(ShellText.library("library.documents.menu.showInFinder")) }
        }
        Divider()
        Button { copyCapsule(of: row) } label: { Text(verbatim: CommandText.copyForAI(register: register)) }
        Button { copyToPasteboard(row.title) } label: { Text(ShellText.knowledge("knowledge.systems.copyName")) }
        CopyLinkMenuItem(link: PlumbLink(target: .system(repoID: repoID, key: row.key)))
        if !row.rootPaths.isEmpty {
            Button { copyToPasteboard(row.rootPaths.joined(separator: "\n")) } label: { Text(ShellText.knowledge("knowledge.systems.copyFolders")) }
        }
    }

    /// Return or a double-click opens a folder-based system's folder page (b2-40, directory links §6.1), like Finder
    /// opening a folder; a system with no folder opens its source of truth in the reader.
    private func open(_ row: SystemRow) {
        if navigation != nil, let root = row.rootPaths.first {
            openFolder(root)
        } else {
            openSource(row)
        }
    }

    private func openFolder(_ path: String) {
        navigation?(.folder(path: path), path)
    }

    /// Copies the summary AI assistants receive for a system (its capsule), read first when the page is not the open one.
    private func copyCapsule(of row: SystemRow) {
        let detail = detail
        Task {
            guard let markdown = (try? await detail.read(row.key))?.capsule?.markdown else { return }
            copyToPasteboard(markdown)
            AccessibilityNotification.Announcement(String(localized: ShellText.knowledge("knowledge.system.copied"))).post()
        }
    }

    /// Opens the system's source of truth in the reader.
    private func openSource(_ row: SystemRow) {
        guard let documentOpening, let uid = row.sourceOfTruthDocUID, let path = row.sourceOfTruthPath else { return }
        documentOpening(DocumentOpening.Request(repoID: repoID, docUID: uid, path: path))
    }
}

/// The Source of truth column: the document's file name with its state; competing sources are a warning, none is
/// said in words.
struct SystemSourceCell: View {
    let row: SystemRow

    var body: some View {
        HStack(spacing: DS.Space.xs) {
            switch row.sourceOfTruthState {
            case "competing":
                Image(systemName: "exclamationmark.triangle").foregroundStyle(Color.ds.signalWatch).accessibilityHidden(true)
                Text(ShellText.knowledge("knowledge.system.competing \(row.competingCount + 1)"))
            case "verified", "inferred":
                Text(verbatim: (row.sourceOfTruthPath as NSString?)?.lastPathComponent ?? "").lineLimit(1).truncationMode(.middle)
                DSBasisMark(row.sourceOfTruthState == "verified" ? .observed : .inferred)
            default:
                Text(ShellText.knowledge("knowledge.system.source.noneShort")).foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .help(row.sourceOfTruthPath ?? "")
        .accessibilityElement(children: .combine)
        .accessibilityValue(Text(verbatim: KnowledgeText.sourceState(row.sourceOfTruthState)))
    }
}

struct SystemFreshnessCell: View {
    let band: String?

    var body: some View {
        if let band, let ds = DSFreshnessBand(rawValue: band) {
            HStack(spacing: DS.Space.xs) {
                FreshnessDot(ds)
                Text(verbatim: KnowledgeText.freshness(band))
            }
            .help(KnowledgeText.freshnessHelp(band))
            .accessibilityElement(children: .combine)
        } else {
            Text(verbatim: KnowledgeText.freshness("")).foregroundStyle(Color.ds.labelTertiary)
        }
    }
}

/// Δ7d: documents changed in the last 7 days, an up arrow when any did.
struct SystemChangesCell: View {
    let count: Int64

    var body: some View {
        if count > 0 {
            HStack(spacing: DS.Space.xxs) {
                Image(systemName: "arrow.up").font(.caption2).accessibilityHidden(true)
                Text(count, format: .number).monospacedDigit()
            }
            .help(Text(ShellText.knowledge("knowledge.column.changes.help \(count)")))
        } else {
            Text(verbatim: "").accessibilityLabel(Text(ShellText.knowledge("knowledge.column.changes.none")))
        }
    }
}

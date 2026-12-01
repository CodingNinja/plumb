import PlumbClient
import PlumbDesign
import SwiftUI

/// What the folder page asks of its window: open another folder page, a file's page, a document, a decision or idea,
/// or Findings. A folder or file opens where the click says (⌘-click a new tab, ⌥-click a window, else this window,
/// as a link in a document does).
struct FolderNavigation {
    let openFolderPlaced: @MainActor (String, DocumentOpening.Placement) -> Void
    let openFilePlaced: @MainActor (String, DocumentOpening.Placement) -> Void
    let openDocument: @MainActor (FolderDocument) -> Void
    let openConcern: @MainActor (FolderConcern) -> Void
    let showFindings: @MainActor () -> Void

    @MainActor func openFolder(_ path: String) { openFolderPlaced(path, Self.placement()) }
    @MainActor func openFile(_ path: String) { openFilePlaced(path, Self.placement()) }

    @MainActor private static func placement() -> DocumentOpening.Placement {
        DocumentOpening.Placement(modifiers: .current(), preference: .current())
    }
}

/// The object Edit › Copy Link (and its shortcut) copies a `plumb://` link for while a folder page is in front.
@MainActor
final class FolderLinkTarget: CopyLinkTarget {
    var plumbLink: PlumbLink?
}

/// Hands the window's inspector the folder page on screen (the Files view keeps its facts there).
@MainActor
@Observable
final class FolderInspectorFeed {
    var model: FolderPageModel?
}

/// Owns the page's model: a new folder or scope gets a new one (`.id` at the call site).
struct FolderHost: View {
    @State private var model: FolderPageModel
    let repoName: String?
    let navigation: FolderNavigation
    let feed: FolderInspectorFeed
    let select: String?

    init(
        scope: Scope, path: String, repoName: String?, select: String? = nil, environment: ShellEnvironment,
        navigation: FolderNavigation, feed: FolderInspectorFeed
    ) {
        _model = State(initialValue: FolderPageModel(scope: scope, path: path, backend: environment.backend))
        self.repoName = repoName
        self.navigation = navigation
        self.feed = feed
        self.select = select
    }

    var body: some View {
        FolderPageView(model: model, repoName: repoName, select: select, navigation: navigation)
            .task {
                feed.model = model
                model.start()
            }
            .onDisappear {
                if feed.model === model { feed.model = nil }
                model.stop()
            }
    }
}

/// The folder page (design/ideas.directory-links.md §4, §6.1): one page for every folder, the repository's root
/// folder being its home page, shown as Overview or Files. The choice is the window's (Finder's view options),
/// defaulting to the profile's, with the profile seal on the toolbar control.
struct FolderPageView: View {
    let model: FolderPageModel
    let repoName: String?
    /// The path to show highlighted on arrival (the file or folder you came up from).
    let select: String?
    let navigation: FolderNavigation
    @SceneStorage("folder.view") private var choice: ProfileChoice<FolderView> = .profileDefault
    /// Read so a profile change in Settings redraws the page at once.
    @AppStorage(ProfileDefaults.key) private var profileRaw = ""
    private var register: WordRegister { PageNames.register(profile: profileRaw) }
    @State private var selection: String?
    @State private var browsing = false
    @State private var arrivalDone = false
    /// What Edit › Copy Link copies: the selected row's link, else this folder's.
    @State private var linkTarget = FolderLinkTarget()

    /// The rows of the contents: every file from the folder listing, else the documents the tree knows.
    private var items: [FolderItem] {
        model.entries.map { FolderItem.contents(entries: $0, children: { [model] in model.children(of: $0) }) } ?? FolderItem.contents(of: model.path, in: model.tree)
    }

    private var shown: FolderView {
        _ = profileRaw
        return ProfileDefaults.value(of: FolderPage.viewSetting, choice: choice)
    }

    private var title: String {
        model.path.isEmpty ? (repoName ?? FolderText.text("folder.root.fallback")) : FolderPath.name(of: model.path)
    }

    var body: some View {
        content
            .navigationTitle(title)
            .toolbar {
                ToolbarItem(placement: .automatic) {
                    Picker(selection: Binding(get: { shown }, set: { choice = .chosen($0) })) {
                        ForEach(FolderView.allCases, id: \.self) { view in
                            Text(view.title).tag(view)
                        }
                    } label: {
                        Text(FolderText.string("folder.view.picker"))
                    }
                    .pickerStyle(.segmented)
                    .help(Text(FolderText.string("folder.view.picker.help")))
                    .profileSeal(choice: $choice, setting: FolderPage.viewSetting)
                }
            }
            .onChange(of: profileRaw) { model.rewordCards() }
            .focusedSceneValue(\.folderViewTarget, FolderViewTarget(shown: shown) { choice = .chosen($0) })
            .focusedSceneValue(\.copyLinkTarget, linkTarget)
            .onChange(of: selection, initial: true) {
                linkTarget.plumbLink = selection.flatMap(plumbLink(for:))
                    ?? PlumbLink(target: .folder(repoID: model.scope.repoID, path: model.path, select: nil))
            }
    }

    @ViewBuilder private var content: some View {
        switch model.phase {
        case .loading:
            StateView.loading(FolderText.string("folder.loading"))
        case let .failed(error):
            StateView.failure(error, title: FolderText.string("folder.failed")) { model.reload() }
        case .loaded:
            if let node = model.node {
                page(node)
            } else if model.stillReading {
                // Not "no documents": Plumb hasn't finished reading, so they may still appear.
                StateView.stillReading(message: FolderText.string("folder.unknown.reading"))
            } else {
                StateView.empty(
                    symbol: "folder", title: FolderText.string("folder.unknown"), message: FolderText.string("folder.unknown.message"),
                    action: model.path.isEmpty ? nil : StateAction(title: FolderText.string("folder.openEnclosing"), perform: {
                        navigation.openFolder(FolderPath.parent(of: model.path))
                    })
                )
            }
        }
    }

    private func page(_ node: FolderTree.Node) -> some View {
        ScrollViewReader { proxy in
            list(node)
                .onChange(of: model.entries?.count, initial: true) { selectArrival(proxy) }
        }
    }

    /// Arriving from a file or folder (⌘↑, a link with ?select=): that row is selected and in view, so going up never
    /// loses your place. Done once, when the rows are there; the Overview opens its file browser so the row is shown.
    private func selectArrival(_ proxy: ScrollViewProxy) {
        guard !arrivalDone, let select, !select.isEmpty, model.phase == .loaded else { return }
        let rows = items
        // A path deeper than this folder's own children selects the child that holds it.
        let target = FolderPath.child(of: model.path, holding: select) ?? select
        guard let id = FolderItem.id(ofPath: target, in: rows) else {
            if model.entries != nil || model.phase == .loaded { arrivalDone = true }
            return
        }
        arrivalDone = true
        browsing = true
        selection = id
        Task { @MainActor in proxy.scrollTo(id, anchor: .center) }
    }

    private func list(_ node: FolderTree.Node) -> some View {
        List(selection: $selection) {
            Section {
                FolderHeader(model: model, node: node, title: title, navigation: navigation)
                    .folderBlockRow()
            }
            switch shown {
            case .overview: overview(node)
            case .files: files(node)
            }
        }
        .listStyle(.inset)
        .scrollContentBackground(.hidden)
        .background(Color.ds.bgContent)
        // VoiceOver names the page's one list by the folder, as Finder names a window's list by its folder.
        .accessibilityLabel(Text(verbatim: title))
        .contextMenu(forSelectionType: String.self) { ids in
            if let id = ids.first { menu(for: id) }
        } primaryAction: { ids in
            if let id = ids.first { open(id) }
        }
        .animation(.default, value: browsing)
    }

    // MARK: Overview

    @ViewBuilder private func overview(_ node: FolderTree.Node) -> some View {
        Section {
            FolderSummary(model: model, node: node, navigation: navigation).folderBlockRow()
        } header: {
            Text(FolderText.string("folder.section.whatThisIs")).font(.ds.sectionLabel)
        }
        // The system this folder is (or sits inside), as the same card the Systems page shows.
        if let own = model.ownSystem ?? model.enclosingSystem {
            Section {
                LazyVGrid(columns: SystemCardLink.columns, alignment: .leading, spacing: DS.Space.l) {
                    SystemOfFolder(model: model, system: own, navigation: navigation)
                }
                .folderBlockRow()
            } header: {
                Text(FolderText.string(model.ownSystem == nil
                    ? (register == .plain ? "folder.plain.section.partOfSystem" : "folder.section.partOfSystem")
                    : (register == .plain ? "folder.plain.section.ownSystem" : "folder.section.ownSystem"))).font(.ds.sectionLabel)
            }
        }
        let areas = model.areas
        if !areas.isEmpty || !model.subfolders.isEmpty {
            Section {
                FolderAreaGrid(model: model, node: node, navigation: navigation).folderBlockRow()
            } header: {
                Text(FolderText.string(areas.isEmpty ? "folder.section.folders" : "folder.section.areas")).font(.ds.sectionLabel)
            }
        }
        if let readme = model.readmeDocument {
            Section {
                FolderReadmeBlock(model: model, document: readme, navigation: navigation).folderBlockRow()
            } header: {
                Text(FolderText.string(model.path.isEmpty ? "folder.section.aboutProject" : "folder.section.aboutFolder")).font(.ds.sectionLabel)
            }
        }
        if !model.documentsHere.isEmpty {
            Section {
                FolderDocumentsSection(documents: model.documentsHere, navigation: navigation, repoID: model.scope.repoID).folderBlockRow()
            } header: {
                Text(FolderText.string("folder.section.documents")).font(.ds.sectionLabel)
            }
        }
        mentionsSection
        related
        Section {
            if browsing {
                FolderOutline(items: items, model: model)
            }
        } header: {
            Button {
                browsing.toggle()
            } label: {
                Label {
                    Text(FolderText.string(browsing ? "folder.browse.hide" : "folder.browse.show"))
                } icon: {
                    Image(systemName: "chevron.right").rotationEffect(.degrees(browsing ? 90 : 0))
                }
            }
            .buttonStyle(.borderless)
            .help(Text(FolderText.string("folder.browse.help")))
        }
    }

    // MARK: Files

    @ViewBuilder private func files(_ node: FolderTree.Node) -> some View {
        if let readme = model.readmeDocument {
            Section {
                FolderReadmeBlock(model: model, document: readme, navigation: navigation).folderBlockRow()
            } header: {
                Text(verbatim: readme.fileName).font(.ds.sectionLabel)
            }
        } else {
            Section {
                FolderSummary(model: model, node: node, navigation: navigation).folderBlockRow()
            }
        }
        Section {
            FolderOutline(items: items, model: model)
        } header: {
            Text(FolderText.string("folder.section.contents")).font(.ds.sectionLabel)
        }
        mentionsSection
        related
    }

    /// Documents that name this folder by its path. Not at the repository root (every document is "about" it).
    @ViewBuilder private var mentionsSection: some View {
        if !model.path.isEmpty {
            Section {
                FolderMentionsSection(model: model, navigation: navigation).folderBlockRow()
            } header: {
                Text(FolderText.string("folder.section.mentions")).font(.ds.sectionLabel)
            }
        }
    }

    /// Decisions and ideas recorded here, and what needs attention here: on both views, quiet when there is nothing.
    @ViewBuilder private var related: some View {
        if !model.concerning.isEmpty {
            Section {
                FolderConcernsSection(concerns: model.concerning, navigation: navigation).folderBlockRow()
            } header: {
                Text(FolderText.string("folder.section.concerns")).font(.ds.sectionLabel)
            }
        }
        Section {
            FolderAttentionSection(model: model, navigation: navigation).folderBlockRow()
        } header: {
            Text(FolderText.string("folder.section.attention")).font(.ds.sectionLabel)
        }
    }

    // MARK: Rows

    private func open(_ id: String) {
        switch FolderItem.parse(id) {
        case let .folder(path)?: navigation.openFolder(path)
        case let .file(path)?: navigation.openFile(path)
        case let .document(path)?:
            if let document = items.first(where: { $0.kind.path == path })?.document ?? model.tree.document(path: path) {
                navigation.openDocument(document)
            }
        case .status?, nil: break
        }
    }

    @ViewBuilder private func menu(for id: String) -> some View {
        switch FolderItem.parse(id) {
        case let .folder(path)?:
            Button { navigation.openFolder(path) } label: { Text(FolderText.string("folder.menu.openFolder")) }
            Button { navigation.openFolderPlaced(path, .init(.newTab)) } label: { Text(FolderText.string("folder.menu.openInNewTab")) }
            Button { copyToPasteboard(link(path)) } label: { Text(FolderText.string("folder.menu.copyLink")) }
            Button { copyToPasteboard(path) } label: { Text(FolderText.string("folder.menu.copyPath")) }
        case let .file(path)?:
            Button { navigation.openFile(path) } label: { Text(FolderText.string("folder.menu.openFile")) }
            Button { navigation.openFilePlaced(path, .init(.newTab)) } label: { Text(FolderText.string("folder.menu.openInNewTab")) }
            Button { copyToPasteboard(plumbLink(for: id)?.url.absoluteString ?? path) } label: { Text(FolderText.string("folder.menu.copyLink")) }
            Button { copyToPasteboard(path) } label: { Text(FolderText.string("folder.menu.copyPath")) }
        case let .document(path)?:
            Button { open(id) } label: { Text(FolderText.string("folder.menu.openDocument")) }
            Button { copyToPasteboard(plumbLink(for: id)?.url.absoluteString ?? path) } label: { Text(FolderText.string("folder.menu.copyLink")) }
            Button { copyToPasteboard(path) } label: { Text(FolderText.string("folder.menu.copyPath")) }
        case .status?, nil:
            EmptyView()
        }
    }

    /// The folder's plumb:// link (Copy Link), for pasting in a message or a document.
    private func link(_ path: String) -> String {
        PlumbLink(target: .folder(repoID: model.scope.repoID, path: path, select: nil)).url.absoluteString
    }

    /// The link of a row: a folder's own page, a document's page; any other file has no page of its own to link to,
    /// so its link opens this folder with that file selected.
    private func plumbLink(for id: String) -> PlumbLink? {
        guard let kind = FolderItem.parse(id) else { return nil }
        let repoID = model.scope.repoID
        switch kind {
        case let .folder(path): return PlumbLink(target: .folder(repoID: repoID, path: path, select: nil))
        case let .document(path):
            guard let document = items.first(where: { $0.kind.path == path })?.document ?? model.tree.document(path: path) else {
                return PlumbLink(target: .folder(repoID: repoID, path: FolderPath.parent(of: path), select: path))
            }
            return PlumbLink(target: .document(repoID: repoID, docUID: document.docUID, anchor: nil))
        case let .file(path): return PlumbLink(target: .folder(repoID: repoID, path: FolderPath.parent(of: path), select: path))
        case .status: return nil
        }
    }
}

extension View {
    /// A content block inside the page's list: not selectable, no separator, the page's own background.
    func folderBlockRow() -> some View {
        selectionDisabled()
            .listRowSeparator(.hidden)
            .listRowBackground(Color.clear)
            .padding(.vertical, DS.Space.xs)
    }
}

/// View › Show as Overview / Files acts on the folder page in the key window.
struct FolderViewTarget {
    let shown: FolderView
    let set: @MainActor (FolderView) -> Void
}

extension FocusedValues {
    @Entry var folderViewTarget: FolderViewTarget?
}

/// View › Show as Overview, Show as Files (Finder's View › as Icons / as List), for the folder page on screen.
public struct FolderViewMenuItems: View {
    @FocusedValue(\.folderViewTarget) private var target

    public init() {}

    public var body: some View {
        Divider()
        ForEach(FolderView.allCases, id: \.self) { view in
            Toggle(isOn: Binding(get: { target?.shown == view }, set: { _ in target?.set(view) })) {
                Text(FolderText.string("folder.menu.showAs \(String(localized: view.title))"))
            }
            .disabled(target == nil)
        }
    }
}

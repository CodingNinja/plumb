import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

/// The contents of one main window or tab (APP_DESIGN 4.2): the sidebar and one detail pane in a
/// `NavigationSplitView`, the system toolbar, the trailing inspector and the destination the window's route names.
/// It takes one `WindowModel` and one `ShellEnvironment`, so the Mac app only hosts it. Single-page destinations
/// collapse the content column (see `WindowDestinationKind.usesListColumn`).
public struct ShellWindowRoot: View {
    private let window: WindowModel
    private let environment: ShellEnvironment
    private let connection: ConnectionModel
    @State private var sidebar: SidebarModel
    @State private var scope: ScopeModel
    /// Repository menu commands of this window, and the notice and sheet for saved results that need rebuilding.
    @State private var repository: RepositoryCommandModel
    @State private var inspectorFeed = TodayInspectorFeed()
    @State private var folderFeed = FolderInspectorFeed()
    @State private var fileFeed = FileInspectorFeed()
    @State private var knowledgeFocus = KnowledgeFocus()
    /// The Today session of this window (b2-39): kept while the user visits other screens.
    @State private var todaySessions = TodaySessionStore()
    /// The window's AI readings (m89-15): nil without a daemon behind the backend.
    @State private var aiReadings: AIReadingStore?
    /// Session review's way in for this window: the picker, the review, the dropped file (sr-05).
    @State private var sessionReview: SessionReviewEntryModel
    @State private var curator: CuratorEntryModel
    private let permissionOffer: NotificationPermissionOffer

    /// - Parameter permissionOffer: the day-2 notification offer Today shows; the default asks the system's
    ///   notification center, with the first-use date in the environment's defaults.
    public init(
        window: WindowModel,
        environment: ShellEnvironment,
        connection: ConnectionModel = ConnectionModel(),
        permissionOffer: NotificationPermissionOffer? = nil
    ) {
        self.window = window
        self.environment = environment
        self.connection = connection
        self.permissionOffer = permissionOffer ?? NotificationPermissionOffer(
            authorizing: SystemNotificationAuthorizing(),
            defaults: environment.makeDefaults(),
            clock: environment.clock,
            settings: BackendNotificationSettings(backend: environment.backend)
        )
        let sidebarModel = SidebarModel(window: window, backend: environment.backend, connection: connection)
        _sidebar = State(initialValue: sidebarModel)
        _repository = State(initialValue: RepositoryCommandModel(sidebar: sidebarModel, backend: environment.backend))
        _scope = State(initialValue: ScopeModel(window: window, backend: environment.backend))
        _aiReadings = State(initialValue: AIReadingStore(backend: environment.backend))
        _sessionReview = State(initialValue: Self.makeSessionReviewEntry(window: window, backend: environment.backend))
        _curator = State(initialValue: Self.makeCuratorEntry(window: window, backend: environment.backend))
    }

    private var kind: WindowDestinationKind { WindowDestinationKind(window.destination) }

    public var body: some View {
        NavigationSplitView(columnVisibility: columnVisibility) {
            SidebarView(model: sidebar)
        } detail: {
            WindowDetail(
                window: window, environment: environment, connection: connection, sidebar: sidebar, repository: repository,
                permissionOffer: permissionOffer, inspectorFeed: inspectorFeed, todaySessions: todaySessions,
                folderFeed: folderFeed, fileFeed: fileFeed
            )
            // On the detail column, so the controls sit over the page (as in Mail and Finder), not in the sidebar's strip.
            .toolbar { WindowToolbar(window: window, sidebar: sidebar, scope: scope, kind: kind) }
        }
        .inspector(isPresented: inspectorPresented) {
            // Closed whenever the destination's `providesInspector` is false; Today fills it with the focused item.
            Group {
                switch kind {
                case .today: TodayInspectorHost(feed: inspectorFeed)
                case .folder: FolderInspector(feed: folderFeed)
                case .file: FileInspector(feed: fileFeed)
                case .scaffold, .repository: Color.clear
                }
            }
            .inspectorColumnWidth(min: 260, ideal: 320, max: 480)
        }
        .onChange(of: sidebar.currentRepo?.name, initial: true) { _, name in scope.repoName = name }
        // The sidebar's "Add a Repository…" item uses the same flow as File > Add Repository… (qa-12) and opens the
        // new repository in this window.
        .onAppear {
            sidebar.addRepositoryAction = { [repository] in
                AddRepositoryCoordinator.shared.begin(opening: { repository.select(.repo(id: $0)) })
            }
        }
        // The window and its tab are named for the screen and the repository, never just the app. The toolbar does not show
        // that title: the breadcrumb is the one place that says where you are, and a second title block beside it said it
        // twice and pushed the toolbar's buttons into its overflow (as in the reader window).
        .toolbar(removing: .title)
        .navigationTitle(String(localized: sidebar.row(for: sidebar.selection).title))
        .navigationSubtitle(sidebar.currentRepo?.name ?? String(localized: ShellText.window("window.breadcrumb.all_repos")))
        .nativeWindowTabs()
        .focusedSceneValue(\.connectionCommandTarget, connection)
        .focusedSceneValue(\.repositoryCommandTarget, repository)
        // First run: after Add Repository the window shows the Repository page with the "Understand" card.
        .firstRunHandoff(window: window, repoName: sidebar.currentRepo?.name, source: environment.backend as? any RepositoryBriefing)
        // Dropping folders on the window adds them (qa-12b); the window rule decides where each one opens.
        .addRepositoryDropTarget(opening: { [repository] in repository.select(.repo(id: $0)) }, sessionFiles: { [sessionReview] in sessionReview.drop($0) })
        .rebuildConfirmation(repository)
        .commandPalette(
            window: window, environment: environment, sidebar: sidebar, scope: scope, connection: connection, focus: knowledgeFocus
        )
        .refusalReport(window: window, environment: environment)
        .sessionReviewEntry(sessionReview)
        .curatorEntry(curator)
        .profileFirstLaunch(environment: environment)
        .historyGestures(
            canGoBack: window.canGoBack, canGoForward: window.canGoForward, goBack: { window.goBack() }, goForward: { window.goForward() }
        )
        // Last, so the detail, the inspector and the palette all see the window's AI readings (m89-15).
        .environment(\.aiReadings, aiReadings)
        .task(id: window.destination) { aiReadings?.refreshEnabled() }
    }

    private var inspectorPresented: Binding<Bool> {
        Binding(
            get: { kind.providesInspector && window.inspectorVisible },
            set: { window.inspectorVisible = $0 }
        )
    }

    private var columnVisibility: Binding<NavigationSplitViewVisibility> {
        Binding(
            get: { window.sidebarVisibility },
            set: { newValue in
                // Compared with what is on screen (a drill can hide the sidebar without changing the saved choice).
                guard (newValue == .detailOnly) != (window.sidebarVisibility == .detailOnly) else { return }
                window.toggleSidebar()
            }
        )
    }
}

/// The detail pane: the connection's state (with Reconnect Now) until a session has opened, then the routed destination on
/// the solid content background.
struct WindowDetail: View {
    let window: WindowModel
    let environment: ShellEnvironment
    let connection: ConnectionModel
    let sidebar: SidebarModel
    let repository: RepositoryCommandModel
    let permissionOffer: NotificationPermissionOffer
    let inspectorFeed: TodayInspectorFeed
    let todaySessions: TodaySessionStore
    let folderFeed: FolderInspectorFeed
    let fileFeed: FileInspectorFeed
    @Environment(\.knowledgeFocus) private var focus
    @Environment(\.openWindow) private var openWindow
    @State private var presence = RepositoryPresence()

    /// No repository yet: All repositories greets the person instead of an empty Today (ONB-02).
    private var showsWelcome: Bool {
        window.isAllRepositories && presence.isEmpty && sidebar.repos.isEmpty
    }

    var body: some View {
        Group {
            if connection.status != .connected, !connection.hasConnected {
                ConnectionUnavailableView(connection: connection)
            } else if showsWelcome {
                WelcomeView(addRepository: environment.addRepository)
                    .safeAreaInset(edge: .top, spacing: 0) { ConnectionBanner(connection: connection) }
            } else {
                destination
                    .environment(\.drillPlace, drillsIn ? drillPlace : nil)
                    // The repository's folder on this Mac, for the row commands (Show in Finder, Quick Look, drag out).
                    .environment(\.repositoryLocalRoot, sidebar.currentRepo?.localRoot)
                    // After a session has opened the screen keeps what Plumb last knew, with a notice above it.
                    .safeAreaInset(edge: .top, spacing: 0) {
                        VStack(spacing: 0) {
                            ConnectionBanner(connection: connection)
                            RepoVersionNotice(model: repository, sidebar: sidebar)
                        }
                    }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        // Room for the page at its minimum width and the narrow list beside it: below that the list hides itself, and the
        // breadcrumb's collection segment offers the siblings instead.
        .onGeometryChange(for: Bool.self) { $0.size.width >= DrillMetrics.minDetailWidth + DrillMetrics.minColumnWidth + 1 } action: {
            window.setDrillColumnFits($0)
        }
        .scrollContentBackground(.hidden)
        .background(Color.ds.bgContent)
        // The page's marks, for the "What the marks mean" key its header shows (ui-02).
        .markKey(for: window.destination)
        .task(id: connection.hasConnected) {
            if connection.hasConnected { await presence.load(backend: environment.backend) }
        }
    }

    @ViewBuilder private var destination: some View {
        if let repoID = window.repo.repoID, case let .file(path) = window.destination {
            let scope = window.scope.scope(repoID: repoID)
            FileHost(
                scope: scope, path: path, environment: environment,
                navigation: fileNavigation(repoID: repoID, path: path), feed: fileFeed
            )
            .id(FolderPageID(scope: scope, path: path))
            .repositorySearch(window: window)
        } else if let repoID = window.repo.repoID, case let .folder(path) = window.destination {
            let scope = window.scope.scope(repoID: repoID)
            FolderHost(
                scope: scope, path: path, repoName: sidebar.currentRepo?.name, select: window.route.select, environment: environment,
                navigation: folderNavigation(repoID: repoID), feed: folderFeed
            )
            .id(FolderPageID(scope: scope, path: path))
            .repositorySearch(window: window)
        } else if let repoID = window.repo.repoID, window.destination == .documents || window.destination == .timeline {
            // The thin Documents and Timeline screens (mp-17); M7b and M7c replace them. The identity is the wire
            // scope, so a new repository or scope gets a new model.
            let scope = window.scope.scope(repoID: repoID)
            if window.destination == .documents {
                DocumentsHost(scope: scope, repoName: sidebar.currentRepo?.name, localRoot: sidebar.currentRepo?.localRoot, environment: environment).id(scope)
            } else {
                TimelineHost(scope: scope, environment: environment).id(scope)
                    .repositorySearch(window: window)
            }
        } else if let repoID = window.repo.repoID, window.destination == .agents || window.destination == .agentContext {
            // One Agents page; Agent Context and Agents are two routes to it (decisions/pp-12-agents.md). Each route has its
            // own model so the lens the person picks stays until the route itself changes.
            let scope = window.scope.scope(repoID: repoID)
            AgentContextHost(scope: scope, environment: environment, whyDidItSayNo: { window.showRefusalReport() })
                .id(AgentsPageID(scope: scope, destination: window.destination))
                .environment(\.knowledgeNavigation, KnowledgeNavigation { [window, focus] destination, key in
                    focus?.request(destination, key: key)
                    window.show(destination)
                })
        } else if let repoID = window.repo.repoID, window.destination.hasBasicListScreen {
            // The basic list screens (b2-11): plain tables of what the daemon's list ops return, until the designed
            // screens (APP_DESIGN 4.5.x) replace them. The identity is the wire scope, as for Documents.
            let scope = window.scope.scope(repoID: repoID)
            basicList(window.destination, scope: scope)
                .id(scope)
                .environment(\.knowledgeNavigation, KnowledgeNavigation { [window, focus] destination, key in
                    focus?.request(destination, key: key)
                    window.show(destination)
                })
        } else {
            kindDestination
        }
    }

    /// The destinations that are collections of items with a page each: the ones that drill in.
    private var drillsIn: Bool {
        switch window.destination {
        case .systems, .decisions, .ideas, .findings, .documents, .agents, .agentContext: true
        default: false
        }
    }

    /// Where the page is inside its own drill, and how to move. Going into an item is a step of the window's history, so
    /// Back, Forward, ⌘[, ⌘] and the swipe work, and the sidebar slides with the page (`WindowModel` runs the change in
    /// `DrillMotion.perform`).
    private var drillPlace: DrillPlace {
        let destination = window.destination
        return DrillPlace(
            path: window.route.drill,
            enter: { [window] in window.enterDrill($0) },
            select: { [window] in window.selectDrill($0) },
            enterNested: { [window] in window.enterNestedDrill($0) },
            leave: { [window] in
                guard let drill = window.route.drill else { return }
                window.leaveDrill(to: drill.nested == nil ? nil : DrillPath(item: drill.item))
            },
            showsColumn: Binding(get: { window.showsDrillColumn }, set: { window.showsDrillColumn = $0 }),
            describe: { [window] in window.setDrillDescription($0, for: destination) },
            describeNested: { [window] ref, title in window.setDrillNestedTitle(title, for: ref) }
        )
    }

    private func fileNavigation(repoID: String, path: String) -> FileNavigation {
        let root = sidebar.currentRepo?.localRoot
        let file: URL? = root.flatMap { Self.localFile(root: $0, path: path) }
        var openInEditor: (@MainActor () -> Void)?
        if let editor = environment.editorOpening {
            openInEditor = { editor(EditorOpening.Request(repoID: repoID, path: path)) }
        }
        var reveal: (@MainActor () -> Void)?
        if let file {
            reveal = { NSWorkspace.shared.activateFileViewerSelecting([file]) }
        }
        return FileNavigation(
            openFolder: { [window] in window.show(.folder(path: $0)) },
            openDocument: { [environment] docUID, path in
                environment.documentOpening?(DocumentOpening.Request(repoID: repoID, docUID: docUID, path: path))
            },
            showFindings: { [window] in window.show(.findings(nil)) },
            openInEditor: openInEditor,
            revealInFinder: reveal
        )
    }

    /// The file on disk under the repository's local copy; nil when the path would leave the copy.
    private static func localFile(root: String, path: String) -> URL? {
        let base = URL(fileURLWithPath: root, isDirectory: true).standardizedFileURL
        let url = base.appendingPathComponent(path).standardizedFileURL
        return url.path.hasPrefix(base.path + "/") ? url : nil
    }

    private func folderNavigation(repoID: String) -> FolderNavigation {
        FolderNavigation(
            openFolderPlaced: { path, placement in place(.folder(path: path), placement) },
            openFilePlaced: { path, placement in place(.file(path: path), placement) },
            openDocument: { [environment] document in
                environment.documentOpening?(DocumentOpening.Request(repoID: repoID, docUID: document.docUID, path: document.path))
            },
            openConcern: { [window, focus] concern in
                let destination: SidebarDestination = concern.kind == .decision ? .decisions : .ideas
                focus?.request(destination, key: concern.key)
                window.show(destination)
            },
            showFindings: { [window] in window.show(.findings(nil)) }
        )
    }

    /// Shows a folder or file page where the click says: this window (Back works), a tab beside it (⌘-click opens
    /// behind, as in Safari) or a window of its own.
    private func place(_ destination: SidebarDestination, _ placement: DocumentOpening.Placement) {
        switch placement.placement {
        case .sameTab:
            window.show(destination)
        case .newTab:
            let route = WindowRoute(repo: window.route.repo, scope: window.route.scope, destination: destination).inNewInstance()
            WindowTabbing.open(inBackground: placement.inBackground) { openWindow(value: route) }
        case .newWindow:
            openWindow(value: WindowRoute(repo: window.route.repo, scope: window.route.scope, destination: destination).inNewInstance())
        }
    }

    @ViewBuilder private func basicList(_ destination: SidebarDestination, scope: Scope) -> some View {
        switch destination {
        case .systems: SystemsHost(scope: scope, environment: environment)
        case .decisions: DecisionsHost(scope: scope, environment: environment)
        case .ideas: IdeasHost(scope: scope, environment: environment)
        case let .findings(filter):
            // The saved filters are lenses now: an old route (a link, the Go menu, a banner) opens the lens it names.
            // The page keeps the lens the person picks until the route itself changes.
            FindingsHost(
                scope: scope, environment: environment, mode: .all, lens: FindingsLens(route: filter), heldByQuietStart: filter.isHeldByQuietStart
            )
            .id(filter)
        default: FindingsHost(scope: scope, environment: environment, mode: .all).id(FindingsModel.Mode.all)
        }
    }

    @ViewBuilder private var kindDestination: some View {
        switch WindowDestinationKind(window.destination) {
        case .today:
            TodayHost(
                window: window, environment: environment, offer: permissionOffer, inspector: inspectorFeed,
                sessions: todaySessions, activity: sidebar.activity
            )
                .id(window.repo.repoID)
        case .repository:
            RepositoryPageView(repoName: sidebar.currentRepo?.name, repoID: window.repo.repoID)
                .environment(\.repositoryBriefingSource, environment.backend as? any RepositoryBriefing)
                .environment(\.repositoryIntegrationsSource, environment.backend as? any RepositoryIntegrations)
                .environment(\.repositoryQualityContext, window.repo.repoID.map { repoID in
                    RepositoryQualityContext(
                        backend: environment.backend, scope: window.scope.scope(repoID: repoID), show: { [window] in window.show($0) }
                    )
                })
                .id(window.repo.repoID)
        case .folder, .file:
            // "All repositories" has no folders or files; the window model never routes there.
            Color.clear
        case .scaffold:
            ScaffoldDestinationView(scaffold: ScaffoldDestination(row: sidebar.row(for: window.destination), register: sidebar.register))
        }
    }
}

private struct AgentsPageID: Hashable {
    let scope: Scope
    let destination: SidebarDestination
}

private struct FolderPageID: Hashable {
    let scope: Scope
    let path: String
}

/// Shows the `TodayModel` of the window's repository, which the window's `TodaySessionStore` owns: it is made and
/// started once and keeps running while the user is on other screens, so coming back rebuilds nothing.
struct TodayHost: View {
    private let session: TodaySession
    private let environment: ShellEnvironment
    private let offer: NotificationPermissionOffer
    private let navigation: TodayNavigation
    private let inspector: TodayInspectorFeed
    private let activity: IndexActivityModel
    private let repoID: String?

    init(
        window: WindowModel, environment: ShellEnvironment, offer: NotificationPermissionOffer, inspector: TodayInspectorFeed,
        sessions: TodaySessionStore, activity: IndexActivityModel
    ) {
        repoID = window.repo.repoID
        session = sessions.session(repoID: window.repo.repoID, environment: environment)
        self.environment = environment
        self.offer = offer
        self.inspector = inspector
        self.activity = activity
        navigation = .window(window)
    }

    var body: some View {
        TodayDestination(
            session: session, environment: environment, offer: offer, navigation: navigation, inspector: inspector,
            checking: { [activity, repoID] in Self.checkingRepoName(activity: activity, repoID: repoID) }
        )
        .task { session.model.start() }
    }

    /// The repository whose checks are still running, from the indexing activity the sidebar footer shows; nil when
    /// nothing is indexing or the daemon cannot be asked.
    static func checkingRepoName(activity: IndexActivityModel, repoID: String?) -> String? {
        guard activity.phase == .loaded, !activity.isDisconnected else { return nil }
        return activity.repos.first { $0.state == .indexing && (repoID == nil || $0.repoID == repoID) }?.name
    }
}

private extension Optional where Wrapped == FindingsFilter {
    /// The route of a quiet-start banner's "Review now".
    var isHeldByQuietStart: Bool {
        if case .heldByQuietStart? = self { return true }
        return false
    }
}

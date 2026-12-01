import AppKit
import Foundation
import Observation
import os
import PlumbClient
import PlumbCore
import PlumbShell
import UserNotifications

/// The app-wide state of the Mac shell: one connection to plumbd for every window and the menu bar (AM1 section 3),
/// the clock, the notification delivery and the openers. Logic lives in PlumbShell; this class only wires it to
/// windows, NSWorkspace and UserNotifications.
@MainActor
@Observable
final class ShellAppModel {
    let launchOptions: ShellLaunchOptions
    let backend: PlumbClientShellBackend
    let environment: ShellEnvironment
    let connection = ConnectionModel()
    let menuBar: MenuBarModel
    /// Opens Today's Open and Verify actions in m6b-27's reader window (`DocumentRoute`).
    let documents: DocumentWindowOpener

    let managesConnection: Bool
    @ObservationIgnored private var started = false
    @ObservationIgnored private var delivery: NotificationDelivery?
    @ObservationIgnored private var sink: UserNotificationsSink?
    @ObservationIgnored private var openWindow: (@MainActor (WindowRoute) -> Void)?
    @ObservationIgnored private var pending: [WindowRoute] = []
    @ObservationIgnored private var launchRoute: URL?
    @ObservationIgnored private var opensMenuBarPanel: Bool
    private static let log = Logger(subsystem: "app.plumb.mac", category: "shell")

    /// - Parameters:
    ///   - arguments: the process arguments (`-PlumbSocket`, `-PlumbFixedClock`, `-PlumbOpenRoute`).
    ///   - managesConnection: false in a test host, where nothing connects or posts notifications.
    init(
        arguments: [String] = ProcessInfo.processInfo.arguments,
        managesConnection: Bool = ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] == nil
    ) {
        let options = ShellLaunchOptions.parse(arguments: arguments)
        ShellCommandDump.writeIfRequested(arguments: arguments)
        for issue in options.issues {
            Self.log.error("launch argument \(issue.argument, privacy: .public) ignored: \(String(describing: issue.problem), privacy: .public)")
        }
        let backend = PlumbClientShellBackend(launchOptions: options)
        let documents = DocumentWindowOpener()
        self.documents = documents
        launchOptions = options
        launchRoute = options.openRoute
        opensMenuBarPanel = Self.flag("-PlumbOpenMenuBarPanel", in: arguments)
        self.backend = backend
        self.managesConnection = managesConnection
        environment = ShellEnvironment(
            backend: backend,
            clock: options.clock,
            documentOpening: DocumentOpening(placing: { request, placement in documents.open(DocumentRoute(request), placement: placement) }),
            editorOpening: EditorOpening { request in
                Task { await ShellEditor.open(request, backend: backend) }
            },
            launchOptions: options,
            addRepository: AddRepositoryCoordinator.shared.action
        )
        menuBar = MenuBarModel(environment: environment)
        menuBar.connection = connection
        // Add Repository (qa-12): one flow for File > Add Repository…, the welcome pane, the sidebar and the menu bar.
        // A new repository opens in the caller's window when it has one, else in a window of its own.
        // Where it shows follows AddRepositoryWindowRule: an empty window is reused, one with content is left alone.
        let menuBar = menuBar
        AddRepositoryCoordinator.shared.configure(backend: backend, host: AddRepositoryCoordinator.Host(
            hasNoRepositories: { menuBar.isEmpty },
            windowIsOpen: { MainWindowRegistry.hasMainWindow(includingMiniaturized: true) },
            openInNewWindow: { [weak self] repoID in self?.open(WindowRoute(repo: .repo(id: repoID))) },
            showEmptyWindow: { MainWindowRegistry.bringForward() }
        ))
    }

    // MARK: Lifecycle

    /// Connects, starts the menu bar model and the notification delivery. Once per process; later calls do nothing.
    func start() {
        guard !started, managesConnection else { return }
        started = true
        let backend = backend
        DaemonReconnect.configure(connection, client: backend.client)
        Task {
            await backend.start()
            await connection.observe(backend.connectionStates())
        }
        menuBar.start()
        let sink = UserNotificationsSink(
            canOpenInEditor: { [weak self] repoID in
                self?.menuBar.repos.contains { $0.repoID == repoID && $0.localRoot != nil } ?? false
            },
            onResponse: { [weak self] response in self?.handle(response) },
            settings: BackendNotificationSettings(backend: backend)
        )
        self.sink = sink
        let delivery = NotificationDelivery(
            backend: backend, sink: sink, authorizing: sink, defaults: environment.makeDefaults(), clock: environment.clock
        )
        delivery.start()
        self.delivery = delivery
    }

    // MARK: Windows

    /// Called by the first scene view that has `openWindow`; flushes the routes asked for before that.
    func attach(openWindow: @escaping @MainActor (WindowRoute) -> Void) {
        self.openWindow = openWindow
        MainWindowOpener.shared.register { [weak self] in
            guard let self else { return }
            Task { self.open(await self.mainWindowRoute()) }
        }
        MainWindowOpener.shared.dockMenuActions = DockMenu.Actions(
            isWatchingPaused: { [weak self] in self?.menuBar.isWatchingPaused ?? false },
            newWindow: { [weak self] in self?.open(WindowRoute(repo: .all).inNewInstance()) },
            setWatching: { [weak self] paused in
                guard let menuBar = self?.menuBar else { return }
                Task { await menuBar.setWatching(paused: paused) }
            }
        )
        let queued = pending
        pending = []
        queued.forEach { open($0) }
    }

    /// Shows `route` in a window (an equal route focuses the window that has it) and brings Plumb forward.
    func open(_ route: WindowRoute) {
        guard let openWindow else {
            pending.append(route)
            return
        }
        openWindow(route)
        NSApp.activate()
    }

    /// The repositories plumbd last reported, so a window that opens before it answers shows the right place at once.
    private let knownRepositories = KnownRepositories()

    /// The route a window with no saved route shows at once (WIN-05): the `-PlumbOpenRoute` link once (final), else
    /// the default for the repositories plumbd last reported (provisional: `answeredDefaultRoute()` may move it).
    func provisionalRoute() -> (route: WindowRoute, isFinal: Bool) {
        if let url = launchRoute.take(), let route = ShellRouting.route(forURL: url) {
            return (route, true)
        }
        return (ShellRouting.defaultRoute(repoIDs: knownRepositories.ids), false)
    }

    /// The default route once plumbd answers: All repositories when there is more than one repository, else that
    /// repository. Nil when plumbd does not answer (the window keeps its provisional route).
    func answeredDefaultRoute() async -> WindowRoute? {
        guard let rows = try? await backend.reposList(ReposListParams()).repos else { return nil }
        let ids = rows.map(\.repoID)
        knownRepositories.remember(ids)
        return ShellRouting.defaultRoute(repoIDs: ids)
    }

    /// Where a new window with no saved route ends up: the launch link once, else plumbd's default (the provisional
    /// route when plumbd does not answer).
    func initialRoute() async -> WindowRoute {
        let provisional = provisionalRoute()
        if provisional.isFinal { return provisional.route }
        return await answeredDefaultRoute() ?? provisional.route
    }

    /// The route for a window AppKit asks for (reopen, a launch with no window): plumbd's answer when it comes within
    /// half a second, else the provisional route, so the window never waits on the daemon.
    func mainWindowRoute() async -> WindowRoute {
        let provisional = provisionalRoute()
        if provisional.isFinal { return provisional.route }
        return await withCheckedContinuation { continuation in
            var resumed = false
            let finish: @MainActor (WindowRoute) -> Void = { route in
                guard !resumed else { return }
                resumed = true
                continuation.resume(returning: route)
            }
            Task { finish(await self.answeredDefaultRoute() ?? provisional.route) }
            Task {
                try? await Task.sleep(for: .milliseconds(500))
                finish(provisional.route)
            }
        }
    }

    /// True once when the launch asked for the menu bar panel in a window (`-PlumbOpenMenuBarPanel YES`, UI tests).
    func takeMenuBarPanelLaunch() -> Bool {
        defer { opensMenuBarPanel = false }
        return opensMenuBarPanel
    }

    /// A `-Name YES` launch flag (also `true` or `1`); absent or any other value is false.
    static func flag(_ name: String, in arguments: [String]) -> Bool {
        guard let index = arguments.firstIndex(of: name), arguments.indices.contains(index + 1) else { return false }
        return ["yes", "true", "1"].contains(arguments[index + 1].lowercased())
    }

    func handleURL(_ url: URL) {
        // A folder dropped on the Dock icon (or opened with Plumb): add it as a repository (qa-12b).
        if url.isFileURL {
            if AddRepositoryDrop.verdict(for: [url]) != .refuse {
                AddRepositoryCoordinator.shared.dropped([url])
            } else {
                Self.log.error("ignored file \(url.lastPathComponent, privacy: .public): Plumb adds folders only")
            }
            return
        }
        guard let route = ShellRouting.route(forURL: url) else {
            Self.log.error("ignored link \(url.absoluteString, privacy: .public)")
            return
        }
        open(route)
    }

    /// Menu bar actions open a window, or just bring Plumb forward.
    var menuBarOpening: MenuBarOpening {
        MenuBarOpening { [weak self] menuBarRoute in
            guard let self else { return }
            if let route = ShellRouting.route(for: menuBarRoute) {
                open(route)
            } else {
                NSApp.activate()
            }
        }
    }

    // MARK: Notification responses

    func handle(_ response: NotificationResponse) {
        if let route = ShellRouting.route(for: response) {
            open(route)
            return
        }
        guard case let .openInEditor(repoID, docUID) = response else { return }
        let backend = backend
        Task { await ShellEditor.open(repoID: repoID, docUID: docUID, backend: backend) }
    }
}

/// Hands `DocumentRoute`s to the reader's `WindowGroup(for: DocumentRoute.self)` (Scenes/DocumentWindow.swift). The
/// first scene view with `openWindow` attaches; a route asked for before that waits for it.
@MainActor
final class DocumentWindowOpener {
    private var openWindow: (@MainActor (DocumentRoute) -> Void)?
    private(set) var pending: [DocumentRoute] = []

    func attach(_ openWindow: @escaping @MainActor (DocumentRoute) -> Void) {
        self.openWindow = openWindow
        let queued = pending
        pending = []
        queued.forEach { open($0) }
    }

    /// Shows `route` in a reader window (an equal route focuses the window that has it, and that window marks the
    /// route's evidence: the evidence is not part of the route's identity).
    func open(_ route: DocumentRoute, placement: DocumentOpening.Placement = DocumentOpening.Placement(.newWindow)) {
        guard let openWindow else {
            pending.append(route)
            return
        }
        registry.deliverEvidence(of: route)
        if placement.placement == .newTab {
            // A tab beside the window the user is in (a screen or another document), behind it for ⌘-click.
            WindowTabbing.open(inBackground: placement.inBackground) { openWindow(route) }
        } else {
            openWindow(route)
        }
    }

    private let registry = ReaderWindowRegistry.shared
}

private extension Optional {
    /// Returns the value and leaves nil behind.
    mutating func take() -> Wrapped? {
        defer { self = nil }
        return self
    }
}

/// Open in Editor: resolves the repository's `local_root` (only present with the `local_files` capability) and hands
/// the file to the system's default editor. It only opens; nothing writes the repository.
enum ShellEditor {
    private static let log = Logger(subsystem: "app.plumb.mac", category: "editor")

    static func open(_ request: EditorOpening.Request, backend: any ShellBackend) async {
        do {
            let rows = try await backend.reposList(ReposListParams()).repos
            guard let root = rows.first(where: { $0.repoID == request.repoID })?.localRoot,
                  let file = ShellRouting.fileURL(localRoot: root, path: request.path)
            else {
                log.error("no local file for \(request.path, privacy: .private) in \(request.repoID, privacy: .public)")
                return
            }
            await MainActor.run {
                // The editor chosen in Settings > General; Automatic (or one no longer installed) is the system's choice.
                if let editor = EditorPreference.appURL() {
                    NSWorkspace.shared.open([file], withApplicationAt: editor, configuration: NSWorkspace.OpenConfiguration())
                } else {
                    _ = NSWorkspace.shared.open(file)
                }
            }
        } catch {
            log.error("open in editor failed: \(String(describing: error), privacy: .public)")
        }
    }

    /// A notification's Open in Editor carries the document uid only: the path comes from `documents.get`.
    static func open(repoID: String, docUID: String, backend: PlumbClientShellBackend) async {
        do {
            let params = DocumentsGetParams(
                scope: Scope(repoID: repoID, kind: .default), docUID: docUID, meta: WriteMetaFactory().read(repoID: repoID)
            )
            let detail = try await backend.client.api.documentsGet(params)
            await open(EditorOpening.Request(repoID: repoID, path: detail.path), backend: backend)
        } catch {
            log.error("open in editor failed: \(String(describing: error), privacy: .public)")
        }
    }
}

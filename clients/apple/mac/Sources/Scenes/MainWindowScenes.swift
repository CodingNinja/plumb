import AppKit
import PlumbCore
import PlumbDesign
import PlumbShell
import SwiftUI

/// The shell's scenes (APP_DESIGN 4.2): the main window group keyed by `WindowRoute` (every window and native tab is
/// one route), its menu commands, the Keyboard Shortcuts window and the menu bar extra. One `ShellAppModel` serves
/// them all, so there is one connection to plumbd per app, not per window. PlumbApp registers this once.
struct ShellScenes: Scene {
    @State private var app = ShellAppModel()

    init() {
        // Settings › General lists what the profile decides (b2-38); the folder page's Overview | Files is one.
        FolderPage.registerSettings()
        SystemsPage.registerSettings()
    }

    var body: some Scene {
        WindowGroup(Brand.name, for: WindowRoute.self) { $route in
            ShellWindowHost(route: $route, app: app)
        }
        // A first window opens at a size that shows the sidebar, a page and the inspector side by side (Mail's first
        // viewer window is about this size); the user's own size and place are restored after that.
        .defaultSize(width: ShellWindowHost.defaultSize.width, height: ShellWindowHost.defaultSize.height)
        .commands { ShellCommands() }
        // Settings is here so its Checks pane reads from the same connection to plumbd as the windows.
        Settings { SettingsView(environment: app.environment) }
        KeyboardShortcutsScene()
        MenuBarScene(app: app)
        MenuBarPanelWindowScene(app: app)
    }
}

/// The menu bar panel's content in an ordinary window, for UI tests only (`-PlumbOpenMenuBarPanel YES`): a test
/// cannot rely on clicking the status item, which the system may place under a display's camera housing or hide when
/// the menu bar is full. Never opened otherwise, and it adds no Window menu item.
private struct MenuBarPanelWindowScene: Scene {
    static let id = "plumb.menuBarPanel"
    let app: ShellAppModel

    var body: some Scene {
        Window(Brand.name, id: Self.id) {
            MenuBarPanelWindow(app: app)
        }
        .windowResizability(.contentSize)
        .defaultLaunchBehavior(.suppressed)
        .restorationBehavior(.disabled)
        .commandsRemoved()
    }
}

private struct MenuBarPanelWindow: View {
    let app: ShellAppModel
    @Environment(\.dismissWindow) private var dismissWindow

    var body: some View {
        MenuBarPanel(model: app.menuBar, opening: app.menuBarOpening, close: {
            dismissWindow(id: MenuBarPanelWindowScene.id)
        }, addRepository: AddRepositoryCoordinator.shared.action)
    }
}

/// One window or tab. It shows at once: a restored window comes back with its saved state (route, history, sidebar,
/// inspector, lens), a window opened for a route shows that route, and a window with neither (the launch window, a
/// Dock click) shows the place plumbd's last answer points to, then settles on plumbd's fresh answer if the user has not
/// moved yet (WIN-01, WIN-05). Every change is written back to the scene, so the system restores it next launch.
private struct ShellWindowHost: View {
    /// Below this the sidebar, a page and its toolbar no longer fit (WIN-04).
    static let minimumSize = CGSize(width: 760, height: 480)
    static let defaultSize = CGSize(width: 1180, height: 760)
    /// The `@SceneStorage` key of `WindowModel.Restoration`.
    static let restorationKey = "plumb.window.restoration"

    let app: ShellAppModel
    @Binding var route: WindowRoute?
    @SceneStorage(ShellWindowHost.restorationKey) private var savedState: Data?
    @State private var window: WindowModel?
    /// True while the window shows a provisional route that plumbd's answer may still replace.
    @State private var isProvisional = false
    @Environment(\.openWindow) private var openWindow
    @Environment(\.dismiss) private var dismiss
    @Environment(\.controlActiveState) private var activeState

    init(route: Binding<WindowRoute?>, app: ShellAppModel) {
        _route = route
        self.app = app
    }

    var body: some View {
        Group {
            if let window {
                ShellWindowRoot(window: window, environment: app.environment, connection: app.connection)
                    .focusedSceneValue(\.windowCommandTarget, window)
                    .onChange(of: FocusedRepo(repoID: window.repo.repoID, isActive: activeState != .inactive), initial: true) { _, focus in
                        // The menu bar's repository follows the window the user last worked in.
                        if focus.isActive, let repoID = focus.repoID {
                            app.menuBar.focusedRepoID = repoID
                        }
                    }
                    .onChange(of: window.restoration, initial: true) { _, _ in save(window) }
            } else {
                // Only for the one frame before `onAppear` builds the model, and in a test host that opens no window.
                Color.clear
            }
        }
        .frame(minWidth: Self.minimumSize.width, minHeight: Self.minimumSize.height)
        .background(MainWindowMarker())
        .onAppear(perform: makeWindowIfNeeded)
        .task {
            // `-PlumbOpenDoc` (UI tests, screenshots): the reader window opens from here and this one closes. SwiftUI
            // presents a launch window of the second scene (`DocumentWindowScene`) only by chance, but always the first.
            let handoff = ReaderLaunchHandoff.take()
            if let handoff {
                openWindow(value: handoff)
                dismiss()
            }
            // A test host never connects, and never reads the user's real data directory.
            guard app.managesConnection else { return }
            app.attach { openWindow(value: $0) }
            app.documents.attach { openWindow(value: $0) }
            app.start()
            if app.takeMenuBarPanelLaunch() {
                openWindow(id: MenuBarPanelWindowScene.id)
            }
            if isProvisional {
                if let answered = await app.answeredDefaultRoute() {
                    window?.settle(on: answered)
                }
                isProvisional = false
            }
        }
        .onOpenURL { app.handleURL($0) }
    }

    /// Builds the window's model before its first frame: the saved state, else the scene's route, else a provisional
    /// route. Runs once; SceneStorage is readable here, not in `init`.
    private func makeWindowIfNeeded() {
        guard window == nil else { return }
        let defaults = app.environment.makeDefaults()
        if let saved = WindowModel.restoration(from: savedState) {
            window = WindowModel(restoring: saved, defaults: defaults)
        } else if let route {
            window = WindowModel(route: route, defaults: defaults)
        } else if app.managesConnection, !ReaderLaunchHandoff.isPending {
            let provisional = app.provisionalRoute()
            window = WindowModel(route: provisional.route, defaults: defaults)
            isProvisional = !provisional.isFinal
        }
    }

    /// Writes the window's state to the scene (WIN-01): the full state to SceneStorage, and the route back to the
    /// scene value, keeping this window's own instance so a second window of the same place stays its own.
    private func save(_ window: WindowModel) {
        savedState = window.restorationData
        var value = window.route
        value.instance = route?.instance
        if route != value { route = value }
    }
}

/// Marks the window it is in as a main window, so the Dock reopen can tell a main window from a reader or Keyboard
/// Shortcuts window (WIN-06). Never renames the window: SwiftUI's own identifier drives restoration.
private struct MainWindowMarker: NSViewRepresentable {
    final class Anchor: NSView {
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            if let window { MainWindowRegistry.add(window) }
        }
    }

    func makeNSView(context _: Context) -> Anchor { Anchor() }
    func updateNSView(_: Anchor, context _: Context) {}
}

/// The windows that host `ShellWindowRoot`, held weakly.
@MainActor
enum MainWindowRegistry {
    private static let windows = NSHashTable<NSWindow>.weakObjects()

    static func add(_ window: NSWindow) {
        windows.add(window)
    }

    /// Brings the most recent main window forward (out of the Dock when it is there): the empty window a new repository
    /// shows in (qa-12b).
    static func bringForward() {
        let all = windows.allObjects
        guard let window = all.first(where: { $0.isVisible }) ?? all.first(where: { $0.isMiniaturized }) else { return }
        if window.isMiniaturized { window.deminiaturize(nil) }
        NSApp.activate()
        window.makeKeyAndOrderFront(nil)
    }

    /// True when a main window is on screen, or in the Dock when `includingMiniaturized`.
    static func hasMainWindow(includingMiniaturized: Bool) -> Bool {
        windows.allObjects.contains { $0.isVisible || (includingMiniaturized && $0.isMiniaturized) }
    }
}

private struct FocusedRepo: Equatable {
    var repoID: String?
    var isActive: Bool
}

/// The `-PlumbOpenDoc` route, handed once to the first shell window that appears.
@MainActor
enum ReaderLaunchHandoff {
    private static var route = ReaderLaunchOptions.parse(arguments: ProcessInfo.processInfo.arguments).openDoc

    /// True until the first shell window takes the route.
    static var isPending: Bool { route != nil }

    static func take() -> DocumentRoute? {
        defer { route = nil }
        return route
    }
}

import PlumbClient
import SwiftUI

/// A window that can show the palette (⌘K). `WindowModel` adopts it; the Reader's window does not, so ⌘K is disabled
/// there.
@MainActor
public protocol PaletteHosting: WindowCommandTarget {
    var isPaletteVisible: Bool { get set }
}

extension WindowModel: PaletteHosting {}

/// Hands the view's `openWindow` action to the palette's command list and its Open in New Tab and New Window.
@MainActor
final class PaletteHostBox {
    var openWindow: OpenWindowAction?
}

/// The palette of one window: the panel over the window's content, 18 % below its top edge (APP_DESIGN 4.5.18), and
/// what Return does with each kind of row. It keeps one `PaletteModel` for the window, so the catalog it read stays
/// until the repository or scope changes.
struct PaletteLayer: ViewModifier {
    let window: WindowModel
    let environment: ShellEnvironment
    let sidebar: SidebarModel
    let scope: ScopeModel
    let connection: ConnectionModel
    let focus: KnowledgeFocus
    @State private var model: PaletteModel
    @State private var box: PaletteHostBox
    @Environment(\.openWindow) private var openWindow
    @Environment(\.motionPolicy) private var motionPolicy

    init(
        window: WindowModel, environment: ShellEnvironment, sidebar: SidebarModel, scope: ScopeModel, connection: ConnectionModel,
        focus: KnowledgeFocus
    ) {
        self.window = window
        self.environment = environment
        self.sidebar = sidebar
        self.scope = scope
        self.connection = connection
        self.focus = focus
        let box = PaletteHostBox()
        _box = State(initialValue: box)
        _model = State(initialValue: Self.makeModel(window: window, environment: environment, sidebar: sidebar, scope: scope, connection: connection, box: box))
    }

    func body(content: Content) -> some View {
        content
            .overlay {
                if window.isPaletteVisible {
                    GeometryReader { proxy in
                        ZStack(alignment: .top) {
                            // A click outside the panel closes it (nearly invisible, so it still takes the click).
                            Color.black.opacity(0.001).contentShape(Rectangle()).onTapGesture { close() }
                            PalettePanel(model: model, close: close)
                                .padding(.top, proxy.size.height * 0.18)
                                .transition(motionPolicy.reduces ? .identity : .opacity.combined(with: .scale(scale: 0.98, anchor: .top)))
                        }
                    }
                    .onAppear {
                        model.open()
                        // Words typed in the toolbar's repository search (Search/RepositorySearch).
                        if let seed = RepositorySearch.takeSeed(for: window) { model.query = seed }
                    }
                    .onDisappear { model.close() }
                    .accessibilityAddTraits(.isModal)
                }
            }
            .animation(motionPolicy.reduces ? nil : .easeOut(duration: 0.12), value: window.isPaletteVisible)
            .background {
                // ⇧⌘P is the same palette (APP_DESIGN 4.7); the menu item carries ⌘K.
                Button("") { window.isPaletteVisible.toggle() }
                    .keyboardShortcut("p", modifiers: [.shift, .command])
                    .opacity(0).frame(width: 0, height: 0).accessibilityHidden(true)
            }
            .task {
                box.openWindow = openWindow
                model.onActivate = { item, modifiers in perform(item, modifiers: modifiers) }
            }
            .environment(\.knowledgeFocus, focus)
    }

    private func close() {
        window.isPaletteVisible = false
    }

    // MARK: Model

    private static func makeModel(
        window: WindowModel, environment: ShellEnvironment, sidebar: SidebarModel, scope: ScopeModel, connection: ConnectionModel,
        box: PaletteHostBox
    ) -> PaletteModel {
        PaletteModel(
            source: BackendPaletteSource(backend: environment.backend),
            context: { paletteContext(window: window, sidebar: sidebar) },
            commands: { PaletteCommands.items(in: commandContext(window: window, scope: scope, box: box), lens: window.lens) },
            isOffline: { connection.isOffline },
            isIndexing: { sidebar.isIndexing },
            defaults: environment.makeDefaults()
        )
    }

    private static func paletteContext(window: WindowModel, sidebar: SidebarModel) -> PaletteContext {
        guard let repoID = window.repo.repoID else {
            return PaletteContext(title: String(localized: ShellText.palette("palette.footer.all")))
        }
        let repo = sidebar.currentRepo
        let name = repo?.name ?? repoID
        let place = sidebar.scopeName ?? repo?.defaultBranch
        let title = place.map { "\(name) · \($0)" } ?? name
        let mainCheckout: Bool = switch window.scope {
        case .defaultBranch, .workingTree: true
        default: false
        }
        return PaletteContext(
            repoID: repoID, scope: window.scope.scope(repoID: repoID), repoRoot: repo?.localRoot, title: title,
            textSearchMatchesScope: mainCheckout
        )
    }

    private static func commandContext(window: WindowModel, scope: ScopeModel, box: PaletteHostBox) -> CommandContext {
        CommandContext(window: window, scopePicker: scope, host: commandHost(box))
    }

    private static func commandHost(_ box: PaletteHostBox) -> CommandHost {
        CommandHost(
            openWindow: { route in box.openWindow?(value: route.inNewInstance()) },
            openTab: { route in
                guard let open = box.openWindow else { return }
                WindowTabbing.open { open(value: route.inNewInstance()) }
            },
            showKeyboardShortcuts: { box.openWindow?(id: KeyboardShortcutsScene.windowID) }
        )
    }

    // MARK: Return

    /// Opens what a row names, where the keys held say (LinkOpener's rules: ⌘ a new tab, ⌥ a new window, otherwise
    /// Settings > Reading > Open links in), and closes the palette.
    private func perform(_ item: PaletteItem, modifiers: LinkClickModifiers) {
        close()
        switch item.target {
        case let .document(docUID, path, anchor):
            guard let repoID = window.repo.repoID, let opening = environment.documentOpening else {
                window.show(.documents)
                return
            }
            opening(DocumentOpening.Request(repoID: repoID, docUID: docUID, path: path, anchor: anchor), modifiers: modifiers)
        case let .system(key): show(.systems, key: key, modifiers: modifiers)
        case let .decision(key): show(.decisions, key: key, modifiers: modifiers)
        case let .idea(key): show(.ideas, key: key, modifiers: modifiers)
        case let .command(id):
            let context = Self.commandContext(window: window, scope: scope, box: box)
            // After the panel has gone, so a command that opens a picker or a window finds the window's own focus.
            DispatchQueue.main.async { ShellCommandHandlers.perform(id, in: context) }
        }
    }

    private func show(_ destination: SidebarDestination, key: String, modifiers: LinkClickModifiers) {
        let placement = LinkOpener.placement(modifiers: modifiers, preference: LinkOpenPreference.current(in: environment.makeDefaults()))
        switch placement {
        case .sameTab:
            focus.request(destination, key: key)
            window.show(destination)
        case .newTab, .newWindow:
            // The new window has its own screen to select in; it opens on the list (the row is one click away).
            let route = WindowRoute(repo: window.repo, scope: window.scope, destination: destination)
            let host = Self.commandHost(box)
            if placement == .newTab { host.openTab(route) } else { host.openWindow(route) }
        }
    }
}

extension View {
    /// Adds the window's command palette over this view.
    func commandPalette(
        window: WindowModel, environment: ShellEnvironment, sidebar: SidebarModel, scope: ScopeModel, connection: ConnectionModel,
        focus: KnowledgeFocus
    ) -> some View {
        modifier(PaletteLayer(window: window, environment: environment, sidebar: sidebar, scope: scope, connection: connection, focus: focus))
    }
}

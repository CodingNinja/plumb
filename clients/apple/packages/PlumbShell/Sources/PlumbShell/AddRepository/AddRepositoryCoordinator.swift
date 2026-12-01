import AppKit
import Observation
import PlumbClient
import SwiftUI

/// The app's one Add Repository action. Every entry point (File > Add Repository…, the welcome pane, the sidebar's
/// repository switcher, the menu bar panel) calls `begin`; the host sets it up once with `configure`.
@MainActor
@Observable
public final class AddRepositoryCoordinator {
    public static let shared = AddRepositoryCoordinator()

    @ObservationIgnored private var model: AddRepositoryModel?
    @ObservationIgnored private var host: Host?
    @ObservationIgnored private let presenter = AddRepositorySheetPresenter()
    @ObservationIgnored private var running: Task<Void, Never>?
    @ObservationIgnored private var droppedBatch: [URL] = []
    @ObservationIgnored private var batching: Task<Void, Never>?

    /// What the app host provides for showing a new repository (see `AddRepositoryWindowRule`).
    public struct Host {
        /// True while Plumb knows no repository (the welcome pane, or All repositories with nothing in it).
        public var hasNoRepositories: @MainActor () -> Bool
        /// True while a Plumb window is open.
        public var windowIsOpen: @MainActor () -> Bool
        /// Opens a new window on the repository.
        public var openInNewWindow: @MainActor (String) -> Void
        /// Brings the empty window forward.
        public var showEmptyWindow: @MainActor () -> Void

        public init(
            hasNoRepositories: @escaping @MainActor () -> Bool, windowIsOpen: @escaping @MainActor () -> Bool,
            openInNewWindow: @escaping @MainActor (String) -> Void, showEmptyWindow: @escaping @MainActor () -> Void
        ) {
            self.hasNoRepositories = hasNoRepositories
            self.windowIsOpen = windowIsOpen
            self.openInNewWindow = openInNewWindow
            self.showEmptyWindow = showEmptyWindow
        }
    }

    public init() {}

    /// True once a host with a backend that can register repositories has configured the flow.
    public var isConfigured: Bool { model != nil }

    /// True once configured, and no add is running.
    public var isAvailable: Bool { model.map { !$0.isBusy } ?? false }

    /// - Parameters:
    ///   - backend: adds repositories when it adopts `RepositoryAdding`; otherwise the flow stays unavailable.
    ///   - host: shows a new repository in the right window.
    public func configure(backend: any ShellBackend, host: Host) {
        guard let adder = backend as? any RepositoryAdding else { return }
        configure(adder: adder, chooser: OpenPanelFolderChooser(), host: host)
    }

    func configure(adder: any RepositoryAdding, chooser: any FolderChoosing, host: Host) {
        let model = AddRepositoryModel(adder: adder, chooser: chooser)
        model.stateDidChange = { [presenter, weak model] state in
            guard let model else { return }
            presenter.update(state, model: model)
        }
        self.model = model
        self.host = host
    }

    /// Chooses a folder and adds it. `opening` selects the new repository in the caller's window; it is used only when
    /// that window is empty, otherwise the repository opens in a new window (`AddRepositoryWindowRule`).
    public func begin(opening: (@MainActor (String) -> Void)? = nil) {
        begin(from: opening == nil ? .outsideWindow : .window, opening: opening)
    }

    /// `begin` from a named place: `.settings` always hands the new repository to `opening` (Settings › Repositories
    /// selects it there) and opens no window.
    public func begin(from origin: AddRepositoryOrigin, opening: (@MainActor (String) -> Void)?) {
        guard let model, !model.isBusy else { return }
        let target = firstRun(target(origin: origin, selecting: opening))
        running = Task { await model.begin(opening: target) }
    }

    /// Adds folders that were dropped on a window (`opening` as for `begin`). A drop during an add joins it.
    public func add(folders: [URL], opening: (@MainActor (String) -> Void)? = nil) {
        add(folders: folders, from: opening == nil ? .outsideWindow : .window, opening: opening)
    }

    /// `add(folders:)` from a named place (see `begin(from:opening:)`).
    public func add(folders: [URL], from origin: AddRepositoryOrigin, opening: (@MainActor (String) -> Void)?) {
        guard let model else { return }
        if model.isBusy || model.hasPending {
            model.enqueue(folders)
            return
        }
        let target = firstRun(target(origin: origin, selecting: opening))
        running = Task { await model.add(folders: folders, opening: target) }
    }

    /// Folders the system hands over one call at a time (dropped on the Dock icon): collected for a moment so several
    /// dropped together are one add, with one window.
    public func dropped(_ folders: [URL]) {
        droppedBatch.append(contentsOf: folders)
        guard batching == nil else { return }
        batching = Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(200))
            guard let self else { return }
            let batch = droppedBatch
            droppedBatch = []
            batching = nil
            add(folders: batch)
        }
    }

    /// Shows the new repository, then starts the first-run experience for it (the Repository page and its card).
    private func firstRun(_ show: @escaping @MainActor (String) -> Void) -> @MainActor (String) -> Void {
        { repoID in
            show(repoID)
            FirstRunCoordinator.shared.repositoryAdded(repoID)
        }
    }

    /// Where the first added repository shows, decided now (before the add changes what is empty).
    private func target(origin: AddRepositoryOrigin, selecting select: (@MainActor (String) -> Void)?) -> @MainActor (String) -> Void {
        if origin == .settings, let select { return select }
        guard let host else { return { _ in } }
        let placement = AddRepositoryWindowRule.placement(
            from: origin, hasNoRepositories: host.hasNoRepositories(), windowIsOpen: host.windowIsOpen()
        )
        switch placement {
        case .thisWindow:
            return select ?? { _ in host.showEmptyWindow() }
        case .existingEmptyWindow:
            return { _ in host.showEmptyWindow() }
        case .newWindow:
            return host.openInNewWindow
        }
    }

    /// The same action as a plain closure, for hooks that take `() -> Void` (the welcome pane, the menu bar panel).
    public var action: @MainActor @Sendable () -> Void {
        { [weak self] in self?.begin() }
    }
}

/// Shows the progress and failure view as a sheet of the frontmost window, or as a small panel when no window is open.
@MainActor
final class AddRepositorySheetPresenter {
    private var window: NSWindow?
    private weak var parent: NSWindow?

    func update(_ state: AddRepositoryState, model: AddRepositoryModel) {
        guard state != .idle else {
            dismiss()
            return
        }
        guard window == nil else { return }  // the sheet's own content follows the model
        let host = NSHostingController(rootView: AddRepositorySheetContent(model: model))
        host.sizingOptions = [.preferredContentSize]
        let sheet = NSPanel(contentViewController: host)
        sheet.styleMask = [.titled, .fullSizeContentView]
        sheet.titleVisibility = .hidden
        sheet.titlebarAppearsTransparent = true
        window = sheet
        if let parent = NSApp.keyWindow ?? NSApp.mainWindow, parent.isVisible {
            self.parent = parent
            parent.beginSheet(sheet)
        } else {
            sheet.center()
            NSApp.activate()
            sheet.makeKeyAndOrderFront(nil)
        }
    }

    private func dismiss() {
        guard let sheet = window else { return }
        window = nil
        if let parent, parent.sheets.contains(sheet) {
            parent.endSheet(sheet)
        }
        sheet.orderOut(nil)
        parent = nil
    }
}

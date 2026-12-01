import AppKit
import Observation
import PlumbClient

/// How the Repository menu shows a folder in the system: Reveal in Finder and Open in Terminal. Tests inject
/// recorders.
public struct LocalFolderOpening: Sendable {
    public var reveal: @MainActor @Sendable (URL) -> Void
    public var openInTerminal: @MainActor @Sendable (URL) -> Void

    public init(
        reveal: @escaping @MainActor @Sendable (URL) -> Void,
        openInTerminal: @escaping @MainActor @Sendable (URL) -> Void
    ) {
        self.reveal = reveal
        self.openInTerminal = openInTerminal
    }

    /// Finder and Terminal.app through `NSWorkspace`.
    public static let system = LocalFolderOpening(
        reveal: { url in NSWorkspace.shared.activateFileViewerSelecting([url]) },
        openInTerminal: { url in
            guard let terminal = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "com.apple.Terminal") else { return }
            NSWorkspace.shared.open([url], withApplicationAt: terminal, configuration: NSWorkspace.OpenConfiguration())
        }
    )
}

/// The Repository and Switch Repository commands of one window, over the sidebar's repository list.
@MainActor
@Observable
public final class RepositoryCommandModel: RepositoryCommandTarget {
    public let sidebar: SidebarModel
    @ObservationIgnored private let backend: any ShellBackend
    @ObservationIgnored private let writeMeta: WriteMetaFactory
    @ObservationIgnored private let folders: LocalFolderOpening

    /// True while a reconcile request is in flight.
    public private(set) var isReconciling = false
    /// The last reconcile failure, cleared by the next attempt.
    public private(set) var error: ShellError?

    public init(
        sidebar: SidebarModel,
        backend: any ShellBackend,
        writeMeta: WriteMetaFactory = WriteMetaFactory(),
        folders: LocalFolderOpening = .system
    ) {
        self.sidebar = sidebar
        self.backend = backend
        self.writeMeta = writeMeta
        self.folders = folders
    }

    public var repositories: [RepositoryChoice] {
        sidebar.switcherRepos.map { RepositoryChoice(id: $0.id, name: $0.name) }
    }

    public var reconcileError: ShellError? { error }

    // MARK: Rebuild (ix-01)

    /// Why the window's repository can't use its saved results as they are; nil when it can.
    public var versionIssue: RepoVersionIssue? {
        sidebar.currentRepo.flatMap { RepoVersionIssue($0.state) }
    }

    /// True while the request to rebuild is on its way to the daemon.
    public private(set) var isStartingRebuild = false
    /// The last rebuild request that failed, cleared by the next attempt.
    public private(set) var rebuildError: ShellError?
    /// True while the confirmation sheet is up (the menu item and the notice's button both open it).
    public var isConfirmingRebuild = false

    public var canRebuild: Bool { currentRepoID != nil && versionIssue == .needsRebuild && !isStartingRebuild }

    public func requestRebuild() {
        guard canRebuild else { return }
        rebuildError = nil
        isConfirmingRebuild = true
    }

    /// The sheet's Rebuild button: asks the daemon to back up the old results and build fresh ones. Progress then
    /// shows in the Indexing Activity popover like any index run; if it doesn't finish, the daemon puts the old
    /// results back and this repository says so and offers the rebuild again.
    public func rebuildNow() {
        guard let repoID = currentRepoID, canRebuild else { return }
        isConfirmingRebuild = false
        isStartingRebuild = true
        rebuildError = nil
        let params = ReposUpgradeIndexParams(repoID: repoID, meta: writeMeta.newWrite(repoID: repoID))
        Task { [backend] in
            do {
                _ = try await backend.reposUpgradeIndex(params)
            } catch {
                self.rebuildError = ShellError(client: error)
            }
            self.isStartingRebuild = false
        }
    }

    public var currentRepoID: String? { sidebar.window.repo.repoID }

    public var currentLocalRoot: URL? {
        sidebar.currentRepo?.localRoot.map { URL(fileURLWithPath: $0, isDirectory: true) }
    }

    public func select(_ selection: RepoSelection) {
        sidebar.selectRepo(selection)
    }

    /// Asks the daemon to reconcile now. One menu choice is one intent: it carries one idempotency key.
    public func reconcileNow() {
        guard let repoID = currentRepoID, !isReconciling else { return }
        isReconciling = true
        error = nil
        let params = ReposReconcileParams(repoID: repoID, meta: writeMeta.newWrite(repoID: repoID))
        Task { [backend] in
            do {
                _ = try await backend.reposReconcile(params)
                self.isReconciling = false
            } catch {
                self.error = ShellError(client: error)
                self.isReconciling = false
            }
        }
    }

    /// The repositories the window shows: its own, or every one in "All repositories".
    private var repositoriesInScope: [RepoRow] {
        if let id = currentRepoID { return sidebar.repos.filter { $0.repoID == id } }
        return sidebar.repos
    }

    public var isWatchingPaused: Bool {
        let rows = repositoriesInScope
        return !rows.isEmpty && rows.allSatisfy { $0.health == .paused || $0.state == .paused }
    }

    /// Pauses or resumes watching for the window's repository, or for every repository in "All repositories". One
    /// menu choice is one intent, one idempotency key (the menu bar panel's switch is the same call).
    public func setWatching(paused: Bool) {
        let repoID = currentRepoID
        let params = ReposSetWatchingParams(repoID: repoID, paused: paused, meta: writeMeta.newWrite(repoID: repoID))
        Task { [backend] in
            do {
                _ = try await backend.reposSetWatching(params)
                self.error = nil
            } catch {
                self.error = ShellError(client: error)
            }
        }
    }

    public func revealInFinder() {
        currentLocalRoot.map(folders.reveal)
    }

    public func openInTerminal() {
        currentLocalRoot.map(folders.openInTerminal)
    }
}

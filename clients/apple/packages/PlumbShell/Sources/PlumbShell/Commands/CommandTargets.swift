import PlumbDesign
import SwiftUI

/// What the Window-level commands need beyond `WindowCommandTarget` (Core): the lens, which rows exist, and the
/// panel state that picks "Show" or "Hide" in the title. `WindowModel` conforms below.
@MainActor
public protocol ShellWindowControlling: WindowCommandTarget {
    var lensID: String { get }
    /// The window's lens: ⌘1-⌘9 open the Nth row of `lens.numberedSidebarRows`.
    var lens: LensDefinition { get }
    func setLens(_ id: String)
    /// False for a destination the window cannot show (everything but Today in "All repositories").
    func isAvailable(_ destination: SidebarDestination) -> Bool
    var isSidebarVisible: Bool { get }
    var inspectorVisible: Bool { get }
}

extension WindowModel: ShellWindowControlling {
    public var isSidebarVisible: Bool { sidebarVisibility != .detailOnly }
}

/// The focused card also moves between cards and expands its evidence: Why? ?, Next Item ↓, Previous Item ↑. The
/// triage controller (m7a-09) adopts it next to `TriageTarget`; a target that does not leaves those three disabled.
@MainActor
public protocol TriageNavigating: TriageTarget {
    var canShowWhy: Bool { get }
    var canMoveNext: Bool { get }
    var canMovePrevious: Bool { get }
    func showWhy()
    func moveNext()
    func movePrevious()
}

/// The object a ⌘C copies a `plumb://` link for (a focused Today card, finding, document or system).
@MainActor
public protocol CopyLinkTarget: AnyObject, Sendable {
    /// Nil when the focused thing has no link.
    var plumbLink: PlumbLink? { get }
}

/// The Scope pill's picker (Switch Scope…, Not Yet in Main).
@MainActor
public protocol ScopePickerTarget: AnyObject, Sendable {
    /// False in "All repositories" (no scope).
    var canOpenPicker: Bool { get }
    func openPicker()
}

extension ScopeModel: ScopePickerTarget {
    public var canOpenPicker: Bool { !window.isAllRepositories }
    public func openPicker() { open() }
}

/// One repository in the Switch Repository menu.
public struct RepositoryChoice: Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String

    public init(id: String, name: String) {
        self.id = id
        self.name = name
    }
}

/// What the Go and Repository menus need from the repository list.
@MainActor
public protocol RepositoryCommandTarget: AnyObject, Sendable {
    var repositories: [RepositoryChoice] { get }
    /// The repository the window shows; nil in "All repositories".
    var currentRepoID: String? { get }
    /// Absolute checkout path; nil without the `local_files` capability or for "All repositories".
    var currentLocalRoot: URL? { get }
    func select(_ selection: RepoSelection)
    /// True while a Reconcile Now request is in flight; the menu item is disabled meanwhile.
    var isReconciling: Bool { get }
    /// The last Reconcile Now failure, for the window's error banner; nil after a success or a new attempt.
    var reconcileError: ShellError? { get }
    /// Repository ▸ Reconcile Now.
    func reconcileNow()
    /// Repository ▸ Rebuild (ix-01): true when the window's repository needs its saved results rebuilt and nothing
    /// is rebuilding them. A target that predates it answers false.
    var canRebuild: Bool { get }
    /// Asks the person to confirm (a sheet saying how long it may take and that a backup is kept); the rebuild
    /// starts only from the sheet's button.
    func requestRebuild()
    func revealInFinder()
    func openInTerminal()
    /// True when watching is paused for what the window shows: its repository, or every repository in "All repositories".
    var isWatchingPaused: Bool { get }
    /// Repository > Pause Watching or Resume Watching: the same switch as the menu bar panel's.
    func setWatching(paused: Bool)
}

public extension RepositoryCommandTarget {
    var isWatchingPaused: Bool { false }
    func setWatching(paused _: Bool) {}
}

/// The page on screen that has something to copy for an AI tool and, for the System page, something to show in code
/// (b2-24; pp-19): Edit > Copy for an AI Assistant / Agent (⇧⌘C) and Document > Show Implementation (⌃⌘J, the
/// reader's own item, which falls back to this target when no reader window has the focus). The System page's
/// context capsule, a decision's or an idea's brief and the Agents page's brief all answer to the one Edit item.
@MainActor
public protocol SystemCommandTarget {
    var canCopyForAI: Bool { get }
    var canShowImplementation: Bool { get }
    func performCopyForAI()
    func performShowImplementation()
}

public struct SystemCommandTargetKey: FocusedValueKey {
    public typealias Value = any SystemCommandTarget
}

/// The connection to plumbd as a command sees it: Repository > Reconnect to Background Service.
@MainActor
public protocol ConnectionCommandTarget: AnyObject, Sendable {
    /// True while the client is backing off or the service is not running.
    var canReconnect: Bool { get }
    func reconnectNow()
}

extension ConnectionModel: ConnectionCommandTarget {}

public struct ConnectionCommandTargetKey: FocusedValueKey {
    public typealias Value = any ConnectionCommandTarget
}

public struct CopyLinkTargetKey: FocusedValueKey {
    public typealias Value = any CopyLinkTarget
}

public struct ScopePickerTargetKey: FocusedValueKey {
    public typealias Value = any ScopePickerTarget
}

public struct RepositoryCommandTargetKey: FocusedValueKey {
    public typealias Value = any RepositoryCommandTarget
}

public extension FocusedValues {
    /// The focused object ⌘C copies a link for (published by the screen that has the focus).
    var copyLinkTarget: (any CopyLinkTarget)? {
        get { self[CopyLinkTargetKey.self] }
        set { self[CopyLinkTargetKey.self] = newValue }
    }

    /// The System page on screen (published by the page).
    var systemCommandTarget: (any SystemCommandTarget)? {
        get { self[SystemCommandTargetKey.self] }
        set { self[SystemCommandTargetKey.self] = newValue }
    }

    /// The window's Scope pill (published by the window root).
    var scopePickerTarget: (any ScopePickerTarget)? {
        get { self[ScopePickerTargetKey.self] }
        set { self[ScopePickerTargetKey.self] = newValue }
    }

    /// The window's connection to plumbd (published by every window that has one: shell and reader).
    var connectionCommandTarget: (any ConnectionCommandTarget)? {
        get { self[ConnectionCommandTargetKey.self] }
        set { self[ConnectionCommandTargetKey.self] = newValue }
    }

    /// The window's repository list and actions (published by the window root).
    var repositoryCommandTarget: (any RepositoryCommandTarget)? {
        get { self[RepositoryCommandTargetKey.self] }
        set { self[RepositoryCommandTargetKey.self] = newValue }
    }
}

/// What a window-level command needs from the app host, passed in by `ShellCommands`.
public struct CommandHost: Sendable {
    /// Opens a main window on `route` (File > New Window).
    public var openWindow: @MainActor @Sendable (WindowRoute) -> Void
    /// Opens a main window on `route` as a native tab of the key window (File > New Tab).
    public var openTab: @MainActor @Sendable (WindowRoute) -> Void
    /// Help > Keyboard Shortcuts.
    public var showKeyboardShortcuts: @MainActor @Sendable () -> Void
    /// Puts text on the general pasteboard.
    public var copy: @MainActor @Sendable (String) -> Void
    /// Opens a web address or a mail link in the system's app (Help > Plumb Help, Send Feedback…).
    public var openURL: @MainActor @Sendable (URL) -> Void
    /// Opens the Settings window on a pane (File > Manage Repositories…).
    public var showSettings: @MainActor @Sendable (SettingsPane) -> Void

    public init(
        openWindow: @escaping @MainActor @Sendable (WindowRoute) -> Void,
        openTab: @escaping @MainActor @Sendable (WindowRoute) -> Void,
        showKeyboardShortcuts: @escaping @MainActor @Sendable () -> Void,
        copy: @escaping @MainActor @Sendable (String) -> Void = { text in
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(text, forType: .string)
        },
        openURL: @escaping @MainActor @Sendable (URL) -> Void = { url in NSWorkspace.shared.open(url) },
        showSettings: @escaping @MainActor @Sendable (SettingsPane) -> Void = { pane in
            UserDefaults.standard.set(pane.rawValue, forKey: SettingsPane.storageKey)
            NSApp.sendAction(Selector(("showSettingsWindow:")), to: nil, from: nil)
        }
    ) {
        self.openWindow = openWindow
        self.openTab = openTab
        self.showKeyboardShortcuts = showKeyboardShortcuts
        self.copy = copy
        self.showSettings = showSettings
        self.openURL = openURL
    }
}

/// Everything a command may look at: the focused values of the key window plus the host.
@MainActor
public struct CommandContext {
    public var window: (any WindowCommandTarget)?
    public var triage: (any TriageTarget)?
    public var repository: (any RepositoryCommandTarget)?
    public var scopePicker: (any ScopePickerTarget)?
    public var linkTarget: (any CopyLinkTarget)?
    public var system: (any SystemCommandTarget)?
    public var connection: (any ConnectionCommandTarget)?
    /// What Edit > Find acts on: the reader's text or the list's search field (b2-34).
    public var find: (any FindCommandTarget)?
    public var host: CommandHost

    public init(
        window: (any WindowCommandTarget)? = nil,
        triage: (any TriageTarget)? = nil,
        repository: (any RepositoryCommandTarget)? = nil,
        scopePicker: (any ScopePickerTarget)? = nil,
        linkTarget: (any CopyLinkTarget)? = nil,
        system: (any SystemCommandTarget)? = nil,
        connection: (any ConnectionCommandTarget)? = nil,
        find: (any FindCommandTarget)? = nil,
        host: CommandHost
    ) {
        self.window = window
        self.triage = triage
        self.repository = repository
        self.scopePicker = scopePicker
        self.linkTarget = linkTarget
        self.system = system
        self.connection = connection
        self.find = find
        self.host = host
    }

    var controlling: (any ShellWindowControlling)? { window as? any ShellWindowControlling }
    var navigating: (any TriageNavigating)? { triage as? any TriageNavigating }
    /// The Findings screens' own commands (Copy Archive Commands, Mark Document as History), when one has the focus.
    var findingsCommands: (any FindingsCommandTarget)? { triage as? any FindingsCommandTarget }
}

/// A window that shows one document of a folder and can step to the one before or after it in that folder (the
/// reader: Go › Previous Document ⌃⌘↑, Next Document ⌃⌘↓, b2-40). `offset` is -1 or +1.
@MainActor
public protocol DocumentNeighbourNavigating: WindowCommandTarget {
    func canGoToNeighbour(_ offset: Int) -> Bool
    func goToNeighbour(_ offset: Int)
}

public extension RepositoryCommandTarget {
    var canRebuild: Bool { false }
    func requestRebuild() {}
}

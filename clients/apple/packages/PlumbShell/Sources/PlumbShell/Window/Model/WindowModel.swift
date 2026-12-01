import AppKit
import PlumbDesign
import Foundation
import Observation
import SwiftUI

/// The state of one main window or tab (APP_DESIGN §4.2): route, repository selection, scope per repository,
/// destination, back/forward history, sidebar and inspector visibility, hypotheses toggle and lens. Each window
/// and each tab owns its own model. Pure model: views read it, the Go and View menus drive it through
/// `WindowCommandTarget`.
@Observable @MainActor
public final class WindowModel: WindowCommandTarget {
    /// Back stack bound (⌘[); the oldest entries drop first.
    public static let historyLimit = 100
    /// The per-device lens default lives under this key of the injected defaults suite.
    public static let lensDefaultsKey = "plumb.shell.lens"
    public static let defaultLens = "build"

    /// What the window shows; also the `WindowGroup(for:)` value, so what state restoration saves.
    public private(set) var route: WindowRoute
    /// The back stack, oldest first; the last entry is where ⌘[ goes.
    public private(set) var backStack: [WindowRoute] = []
    public private(set) var forwardStack: [WindowRoute] = []
    /// Scope remembered for each repository visited in this window (default: the repository's default branch).
    public private(set) var scopes: [String: ScopeSelection] = [:]
    /// True for a window that is new (not restored, and no scope chosen yet): the first scope list may move it from the
    /// default branch to the branch the working copy has checked out (spec 4.2). A restored window, or one where the
    /// person picked a scope, never moves.
    public private(set) var opensOnCheckedOut = true
    /// What the user chose with ⌃⌘S, in every repository selection.
    public private(set) var preferredSidebarVisibility: NavigationSplitViewVisibility = .all
    /// True while the sidebar is out of the way only because an item is open (the drill-in hides it for this drill; it never
    /// touches `preferredSidebarVisibility`, so Back shows the sidebar as the person left it).
    public private(set) var drillHidesSidebar = false
    /// Set once the person shows the sidebar during a drill: from then on this window no longer hides it on drill-in, as Notes
    /// keeps what you last chose. Saved with the window.
    public private(set) var drillAutoHideStopped = false
    /// Whether the person wants the narrow list of siblings while an item is open (View › Show Systems List, ⌃⌘L).
    public var showsDrillColumn = true
    /// Whether the detail pane is wide enough for the page at its minimum width plus the narrow column. Measured by the
    /// window's view; while it is false the column is hidden and the breadcrumb's collection segment offers a menu.
    public private(set) var drillColumnFits = true
    /// What the open page lists, for the breadcrumb: the names of the open item and its siblings. Told by the page's
    /// container; it belongs to `drillDescriptionDestination`.
    private(set) var drillDescription: DrillDescription?
    private var drillDescriptionDestination: SidebarDestination?
    /// The names of cards opened from an item's page, as their pages told us.
    private var drillNestedTitles: [DrillItemRef: String] = [:]
    public var inspectorVisible = false
    /// ⇧⌘H, per window, default on.
    public var showsHypotheses = true
    /// True while the command palette (⌘K) is open over this window. Not part of restoration: a window never reopens
    /// with the palette showing.
    public var isPaletteVisible = false
    /// True while "Why did it say no?" (⇧⌘R) is open over this window, and the text to start it with (the Services
    /// item's selection). Not part of restoration.
    public var isRefusalReportVisible = false
    public var refusalReportText = ""
    /// The lens of this window (per-window; the choice also becomes the per-device default for new windows).
    public private(set) var lensID: String

    private let defaults: UserDefaults
    /// Resolves `lensID` to its definition (the catalog; a test injects a second lens).
    @ObservationIgnored private let lensFor: @MainActor (String) -> LensDefinition

    public init(
        route: WindowRoute = WindowRoute(repo: .all), defaults: UserDefaults = .standard,
        lensFor: @escaping @MainActor (String) -> LensDefinition = LensCatalog.lens(id:)
    ) {
        self.defaults = defaults
        self.lensFor = lensFor
        lensID = defaults.string(forKey: Self.lensDefaultsKey) ?? Self.defaultLens
        self.route = Self.normalized(route)
        drillHidesSidebar = self.route.drill != nil
        if case let .repo(id) = self.route.repo {
            scopes[id] = self.route.scope
        }
    }

    // MARK: Derived

    /// The window's lens definition: its sidebar order drives the rows and the ⌘1-⌘9 numbers.
    public var lens: LensDefinition { lensFor(lensID) }

    public var repo: RepoSelection { route.repo }
    public var scope: ScopeSelection { route.scope }
    public var destination: SidebarDestination { route.destination }
    public var isAllRepositories: Bool { route.repo == .all }

    /// "All repositories" shows Today only; Search arrives with M7c, so every other destination is unavailable.
    public func isAvailable(_ destination: SidebarDestination) -> Bool {
        !isAllRepositories || destination == .today
    }

    /// What the user chose with ⌃⌘S. "All repositories" keeps the sidebar: its rows collapse to Today and the
    /// repository list (APP_DESIGN §4.4), and its header holds the switcher, the only way back to one repository.
    /// Hiding it there left the window with no way to pick a repository (PO bug "All repos breaks repos").
    ///
    /// While an item is open the sidebar slides away (unless the person has shown it again in this window), without
    /// changing what they chose.
    public var sidebarVisibility: NavigationSplitViewVisibility {
        drillHidesSidebar ? .detailOnly : preferredSidebarVisibility
    }

    public var canGoBack: Bool { !backStack.isEmpty }
    public var canGoForward: Bool { !forwardStack.isEmpty }
    /// ⌘↑: out of a deeper card, out of an open item, or up to the destination's parent.
    public var canGoUp: Bool { route.drill != nil || (route.destination.parent.map { isAvailable($0) } ?? false) }
    /// True while an item of a collection page is open.
    public var isDrilledIn: Bool { route.drill != nil }
    /// The open item's name, from the list the page told us about; nil until it has.
    var drillItemTitle: String? { title(ofDrillKey: route.drill?.item) }
    /// The name of the card opened from the item's page, when its page has told us; nil otherwise.
    var drillNestedTitle: String? { route.drill?.nested.flatMap { drillNestedTitles[$0] } }

    /// The names the open page listed for the breadcrumb, only while they belong to this destination.
    var currentDrillDescription: DrillDescription? {
        drillDescriptionDestination == route.destination ? drillDescription : nil
    }

    private func title(ofDrillKey key: String?) -> String? {
        guard let key else { return nil }
        return currentDrillDescription?.siblings.first { $0.key == key }?.title
    }

    // MARK: Navigation

    /// Shows `destination` (⌘1-⌘9, sidebar clicks, links) and records it. Unavailable destinations are ignored.
    public func show(_ destination: SidebarDestination) {
        guard isAvailable(destination) else { return }
        // Clicking the page you are drilled into (the breadcrumb's collection, its sidebar row) is Back to its overview.
        if destination == route.destination, route.drill != nil {
            leaveDrill(to: nil)
            return
        }
        navigate(to: WindowRoute(repo: route.repo, scope: route.scope, destination: destination))
    }

    /// Switches repository (repo switcher). The scope is the one remembered for that repository, else its default
    /// branch; "All repositories" falls back to Today.
    public func select(_ repo: RepoSelection) {
        guard repo != route.repo else { return }
        switch repo {
        case .all:
            navigate(to: WindowRoute(repo: .all))
        case let .repo(id):
            navigate(to: WindowRoute(repo: repo, scope: scopes[id] ?? .defaultBranch, destination: route.destination))
        }
    }

    /// Changes the scope of the current repository (⇧⌘B, Scope pill) and remembers it for that repository.
    public func setScope(_ scope: ScopeSelection) {
        guard case .repo = route.repo else { return }
        opensOnCheckedOut = false
        guard scope != route.scope else { return }
        navigate(to: WindowRoute(repo: route.repo, scope: scope, destination: route.destination))
    }

    /// A new window on the default branch moves to the working copy when the service says the main checkout is on
    /// another branch. It replaces the route (no Back step): the window simply opened there.
    func adoptCheckedOut() {
        guard opensOnCheckedOut, case .repo = route.repo, route.scope == .defaultBranch, route.drill == nil else { return }
        opensOnCheckedOut = false
        var moved = route
        moved.scope = .workingTree
        if case let .repo(id) = route.repo { scopes[id] = .workingTree }
        replace(with: moved)
    }

    /// Opens an arbitrary route (a link, a notification) as one history step.
    public func open(_ newRoute: WindowRoute) {
        navigate(to: Self.normalized(newRoute))
    }

    public func goBack() {
        guard let previous = backStack.popLast() else { return }
        forwardStack.append(route)
        apply(previous)
    }

    public func goForward() {
        guard let next = forwardStack.popLast() else { return }
        backStack.append(route)
        trimBackStack()
        apply(next)
    }

    /// ⌘↑ (Go › Enclosing): out of a drill, a saved Findings filter up to Findings, a file or folder up to its folder.
    public func goUp() {
        // Inside a drill ⌘↑ climbs one level first: a deeper card to its item, an item to the overview.
        if let drill = route.drill {
            leaveDrill(to: drill.nested == nil ? nil : DrillPath(item: drill.item))
            return
        }
        guard let parent = route.destination.parent, isAvailable(parent) else { return }
        // Going up from a file or a folder lands on the folder with where you came from highlighted, as Finder's
        // enclosing folder does.
        var came: String?
        switch route.destination {
        case let .file(path), let .folder(path): came = path.isEmpty ? nil : path
        default: break
        }
        navigate(to: WindowRoute(repo: route.repo, scope: route.scope, destination: parent, select: came))
    }

    // MARK: View state

    public func toggleSidebar() {
        if sidebarVisibility == .detailOnly {
            // Showing it. Doing so during a drill is the person saying what they want: stop hiding it on every drill-in.
            preferredSidebarVisibility = .all
            drillHidesSidebar = false
            if route.drill != nil { drillAutoHideStopped = true }
        } else {
            preferredSidebarVisibility = .detailOnly
        }
    }

    /// View › Show Systems List (⌃⌘L). When the window is too narrow for the sidebar, the list and the page together,
    /// showing the list slides the sidebar away for this drill (it comes back on Back) rather than doing nothing.
    public func toggleDrillColumn() {
        guard route.drill != nil else { return }
        if drillColumnIsShowing {
            showsDrillColumn = false
            return
        }
        showsDrillColumn = true
        if !drillColumnFits, sidebarVisibility != .detailOnly {
            Self.animated(true) { drillHidesSidebar = true }
        }
    }

    /// True while the narrow list is on screen: wanted, and there is room for it.
    public var drillColumnIsShowing: Bool { route.drill != nil && showsDrillColumn && drillColumnFits }

    /// The window's view reports whether the detail pane has room for the page and the narrow column.
    func setDrillColumnFits(_ fits: Bool) {
        if drillColumnFits != fits { drillColumnFits = fits }
    }

    /// The page's container tells the window what it lists (names and order), for the breadcrumb.
    func setDrillDescription(_ description: DrillDescription, for destination: SidebarDestination) {
        guard drillDescription != description || drillDescriptionDestination != destination else { return }
        drillDescription = description
        drillDescriptionDestination = destination
    }

    func setDrillNestedTitle(_ title: String, for ref: DrillItemRef) {
        if drillNestedTitles[ref] != title { drillNestedTitles[ref] = title }
    }

    // MARK: Drill-in (design/ideas.drill-in-navigation.md section 3)

    /// Opens an item from the overview: one history step, and the sidebar slides away with the page's own spring.
    func enterDrill(_ item: String) {
        guard route.drill?.item != item || route.drill?.nested != nil else { return }
        navigate(to: route.withDrill(DrillPath(item: item)))
    }

    /// Picks another item in the narrow column: replaces the current step, so ⌘[ goes back to the overview and not through
    /// every row the person passed (Mail has no such history). A card opened from the old item's page is dropped with it.
    func selectDrill(_ item: String) {
        guard route.drill != nil, route.drill?.item != item || route.drill?.nested != nil else { return }
        if let drill = route.drill, drill.nested != nil, backStack.last == route.withDrill(DrillPath(item: drill.item)) {
            backStack.removeLast()
        }
        replace(with: route.withDrill(DrillPath(item: item)))
    }

    /// Opens a card from the open item's page (a decision on a System page): one step; only the right side changes.
    func enterNestedDrill(_ ref: DrillItemRef) {
        guard let drill = route.drill, drill.nested != ref else { return }
        navigate(to: route.withDrill(DrillPath(item: drill.item, nested: ref)))
    }

    /// Goes up to `target` (nil is the overview). Takes the window's Back when the last step was that place, so Forward
    /// returns into the drill; otherwise it opens it as a step.
    func leaveDrill(to target: DrillPath?) {
        guard route.drill != nil, route.drill != target else { return }
        let place = route.withDrill(target)
        if backStack.last == place { goBack() } else { navigate(to: place) }
    }

    /// False on screens with nothing to inspect (the scaffold screens): ⌥⌘I and the toolbar button are then off, as an
    /// inspector with nothing in it would only be an empty pane.
    public var canToggleInspector: Bool { WindowDestinationKind(route.destination).providesInspector }

    public func toggleInspector() {
        guard canToggleInspector else { return }
        inspectorVisible.toggle()
    }

    /// Sets the window's lens and remembers it as this device's default for new windows.
    public func setLens(_ id: String) {
        lensID = id
        defaults.set(id, forKey: Self.lensDefaultsKey)
    }

    // MARK: State restoration

    /// Everything a restored window needs beyond its route (which is the scene value itself).
    public struct Restoration: Codable, Equatable, Sendable {
        public var route: WindowRoute
        public var backStack: [WindowRoute]
        public var forwardStack: [WindowRoute]
        public var scopes: [String: ScopeSelection]
        public var sidebarHidden: Bool
        public var inspectorVisible: Bool
        public var showsHypotheses: Bool
        public var lensID: String
        /// Optional so a window saved before the drill-in still decodes.
        public var drillAutoHideStopped: Bool?
        public var drillColumnHidden: Bool?
    }

    public var restoration: Restoration {
        Restoration(
            route: route, backStack: backStack, forwardStack: forwardStack, scopes: scopes,
            sidebarHidden: preferredSidebarVisibility == .detailOnly, inspectorVisible: inspectorVisible,
            showsHypotheses: showsHypotheses, lensID: lensID, drillAutoHideStopped: drillAutoHideStopped,
            drillColumnHidden: !showsDrillColumn
        )
    }

    public convenience init(restoring state: Restoration, defaults: UserDefaults = .standard) {
        self.init(route: state.route, defaults: defaults)
        opensOnCheckedOut = false
        backStack = Array(state.backStack.suffix(Self.historyLimit))
        forwardStack = state.forwardStack
        scopes.merge(state.scopes) { current, _ in current }
        preferredSidebarVisibility = state.sidebarHidden ? .detailOnly : .all
        inspectorVisible = state.inspectorVisible
        showsHypotheses = state.showsHypotheses
        lensID = state.lensID
        // A relaunch reopens drilled in with no motion: the flags are set before the first frame.
        drillAutoHideStopped = state.drillAutoHideStopped ?? false
        showsDrillColumn = !(state.drillColumnHidden ?? false)
        drillHidesSidebar = route.drill != nil && !drillAutoHideStopped
    }

    /// The saved state as the bytes `@SceneStorage` keeps; nil only if encoding fails.
    public var restorationData: Data? { try? JSONEncoder().encode(restoration) }

    /// Decodes `restorationData`; nil for bytes from an older build that no longer decode (the window then opens on
    /// its route alone, never on a broken state).
    public static func restoration(from data: Data?) -> Restoration? {
        data.flatMap { try? JSONDecoder().decode(Restoration.self, from: $0) }
    }

    /// Replaces where a window opened before the user has done anything in it: a launch window shows at once on the
    /// place it remembers, then moves to the default once plumbd answers (WIN-05). Not a history step, and once the
    /// user has navigated it does nothing, so nothing moves under their hands.
    @discardableResult
    public func settle(on newRoute: WindowRoute) -> Bool {
        guard backStack.isEmpty, forwardStack.isEmpty else { return false }
        let normalized = Self.normalized(newRoute)
        guard normalized != route else { return false }
        apply(normalized, animated: false)
        return true
    }

    // MARK: Private

    private func navigate(to newRoute: WindowRoute) {
        guard newRoute != route else { return }
        backStack.append(route)
        trimBackStack()
        forwardStack.removeAll()
        apply(newRoute)
    }

    private func apply(_ newRoute: WindowRoute, animated: Bool = true) {
        // Going into or out of a drill moves the page and the sidebar together, with the drill's one spring.
        let movesSidebar = (route.drill == nil) != (newRoute.drill == nil)
        Self.animated(animated && movesSidebar) {
            route = newRoute
            drillHidesSidebar = newRoute.drill != nil && !drillAutoHideStopped
        }
        if case let .repo(id) = newRoute.repo {
            scopes[id] = newRoute.scope
        }
    }

    /// Replaces the current step with `newRoute`, adding nothing to the history.
    private func replace(with newRoute: WindowRoute) {
        guard newRoute != route else { return }
        apply(newRoute)
    }

    /// Runs `change` in the drill's spring (no animation under Reduce Motion, where the sidebar hides without motion).
    private static func animated(_ animates: Bool, _ change: () -> Void) {
        if animates {
            DrillMotion.perform(reduceMotion: MotionPolicy.current.reduces, change)
        } else {
            change()
        }
    }

    private func trimBackStack() {
        if backStack.count > Self.historyLimit {
            backStack.removeFirst(backStack.count - Self.historyLimit)
        }
    }

    /// "All repositories" shows Today at the default branch only.
    /// The scene value's `instance` (what makes a tab a tab of its own) is not part of where the window is.
    private static func normalized(_ route: WindowRoute) -> WindowRoute {
        var route = route.repo == .all ? WindowRoute(repo: .all) : route
        route.instance = nil
        return route
    }
}

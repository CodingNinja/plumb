import PlumbClient
import SwiftUI

/// What the Judge menu acts on: the focused Today card (or selection) of the key window. Published as a
/// `FocusedValue` by the triage controller (m7a-09) and read by the menus (m7a-12), so a menu item exists only for
/// an action the focused item allows.
@MainActor
public protocol TriageTarget: AnyObject, Sendable {
    /// The quick actions the focused item (or every item of the selection) allows, in the item's order.
    var availableActions: [TodayAction] { get }
    /// Performs one action on the focused item or selection. Failures surface in the window, not to the caller.
    func perform(_ action: TodayAction, extent: JudgmentExtent)
}

/// What the Go and View menus act on: the key window's model (m7a-04 conforms `WindowModel`; m7a-12 calls it).
@MainActor
public protocol WindowCommandTarget: AnyObject, Sendable {
    var route: WindowRoute { get }
    /// Shows `destination` in this window and records it in the back stack (⌘1-⌘9, sidebar clicks).
    func show(_ destination: SidebarDestination)
    var canGoBack: Bool { get }
    var canGoForward: Bool { get }
    /// True when the destination has a parent (a saved filter goes up to Findings, ⌘↑).
    var canGoUp: Bool { get }
    func goBack()
    func goForward()
    func goUp()
    /// ⌃⌘S.
    func toggleSidebar()
    /// ⌥⌘I.
    func toggleInspector()
    /// ⇧⌘H, per window, default on.
    var showsHypotheses: Bool { get set }
}

public struct TriageTargetKey: FocusedValueKey {
    public typealias Value = any TriageTarget
}

public struct WindowCommandTargetKey: FocusedValueKey {
    public typealias Value = any WindowCommandTarget
}

public extension FocusedValues {
    /// The focused Today item's triage actions (the Judge menu).
    var triageTarget: (any TriageTarget)? {
        get { self[TriageTargetKey.self] }
        set { self[TriageTargetKey.self] = newValue }
    }

    /// The key window's model (the Go and View menus).
    var windowCommandTarget: (any WindowCommandTarget)? {
        get { self[WindowCommandTargetKey.self] }
        set { self[WindowCommandTargetKey.self] = newValue }
    }
}

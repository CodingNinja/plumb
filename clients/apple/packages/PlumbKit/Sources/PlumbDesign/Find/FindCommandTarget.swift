import SwiftUI

/// What Edit > Find acts on: the screen that has something to search (b2-34). A reader window's text, or a list's
/// toolbar search field. The screen publishes it with `.focusedSceneValue(\.findCommandTarget, ...)`, so the menu
/// (Find…, Find Next, Find Previous, Use Selection for Find) reaches whatever is on screen without knowing which kind
/// it is, and every item is disabled when nothing on screen can be searched.
@MainActor
public protocol FindCommandTarget: AnyObject {
    /// Find… can open the find bar or focus the search field.
    var canFind: Bool { get }
    /// Find Next and Find Previous step through matches (the reader, once something is being searched for).
    var canStepMatches: Bool { get }
    /// Use Selection for Find has a selection to take (the reader).
    var canUseSelectionForFind: Bool { get }
    func showFind()
    func findNext()
    func findPrevious()
    func useSelectionForFind()
}

private struct FindCommandTargetKey: FocusedValueKey {
    typealias Value = any FindCommandTarget
}

public extension FocusedValues {
    /// The searchable thing on screen in the key window; nil when nothing in it can be searched.
    var findCommandTarget: (any FindCommandTarget)? {
        get { self[FindCommandTargetKey.self] }
        set { self[FindCommandTargetKey.self] = newValue }
    }
}

/// The menu's Find commands, in the order Edit > Find shows them. Pure, so routing and enablement are tested without
/// a menu.
public enum FindCommand: CaseIterable, Sendable {
    case find, findNext, findPrevious, useSelectionForFind

    /// Whether the command is enabled for `target` (nil: nothing searchable is on screen).
    @MainActor
    public func isEnabled(for target: (any FindCommandTarget)?) -> Bool {
        guard let target else { return false }
        switch self {
        case .find: return target.canFind
        case .findNext, .findPrevious: return target.canStepMatches
        case .useSelectionForFind: return target.canUseSelectionForFind
        }
    }

    /// Does the command on `target`; nothing happens when it is disabled.
    @MainActor
    public func perform(on target: (any FindCommandTarget)?) {
        guard isEnabled(for: target), let target else { return }
        switch self {
        case .find: target.showFind()
        case .findNext: target.findNext()
        case .findPrevious: target.findPrevious()
        case .useSelectionForFind: target.useSelectionForFind()
        }
    }
}

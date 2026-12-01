import Foundation

/// A window that can show or hide the narrow list beside an open page (View › Show Systems List, ⌃⌘L). `WindowModel`
/// adopts it; a window with nothing to drill into (the Reader's) does not, so the item is off there.
@MainActor
public protocol DrillListHosting: WindowCommandTarget {
    /// True while an item of a collection page is open: the only time the list exists.
    var isDrilledIn: Bool { get }
    /// True while the list is on screen (wanted, and the window has room for it).
    var drillColumnIsShowing: Bool { get }
    func toggleDrillColumn()
}

extension WindowModel: DrillListHosting {}

/// The words of View › Show *Systems* List: the item names the page it belongs to, as Mail's "Show Message List" does.
@MainActor
enum DrillListCommand {
    /// True while the list is showing, so the item reads "Hide Systems List".
    static func isShowing(_ context: CommandContext) -> Bool {
        (context.window as? any DrillListHosting)?.drillColumnIsShowing ?? false
    }

    /// "Show Systems List" or "Hide Systems List", named for the page in front; nil when no window can say.
    static func title(_ context: CommandContext, register: WordRegister) -> String? {
        guard let window = context.controlling else { return nil }
        let page = PageNames.string(of: window.route.destination, register: register, lens: window.lens)
        let key = isShowing(context) ? "cmd.view.drillList.alt.named" : "cmd.view.drillList.named"
        return String(format: CommandText.string("\(key) %@"), page)
    }
}

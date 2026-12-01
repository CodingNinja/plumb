import AppKit

/// The menu Plumb's Dock icon shows (qa-01, MBX-02): New Window, and Pause or Resume Watching. A Mac with a notch can hide
/// the menu bar icon, so what the icon's panel does is also here and in the Repository menu. The host's
/// `applicationDockMenu` returns `DockMenu.make(...)`; the items are rebuilt on every right-click, so their words are
/// always the current ones.
@MainActor
public enum DockMenu {
    /// What the Dock menu needs from the app: whether watching is paused everywhere, and the two actions.
    public struct Actions {
        public var isWatchingPaused: @MainActor () -> Bool
        public var newWindow: @MainActor () -> Void
        public var setWatching: @MainActor (_ paused: Bool) -> Void

        public init(
            isWatchingPaused: @escaping @MainActor () -> Bool,
            newWindow: @escaping @MainActor () -> Void,
            setWatching: @escaping @MainActor (_ paused: Bool) -> Void
        ) {
            self.isWatchingPaused = isWatchingPaused
            self.newWindow = newWindow
            self.setWatching = setWatching
        }
    }

    /// The titles, from the same catalog keys as the menus (File > New Window, Repository > Pause Watching).
    static func titles(paused: Bool) -> (newWindow: String, watching: String) {
        let newWindow = ShellCommandRegistry.entry("file.newWindow").map { CommandText.title($0) } ?? ""
        guard let entry = ShellCommandRegistry.entry("repository.pauseWatching") else { return (newWindow, "") }
        return (newWindow, CommandText.title(entry, alternate: paused))
    }

    public static func make(_ actions: Actions) -> NSMenu {
        let paused = actions.isWatchingPaused()
        let titles = titles(paused: paused)
        let menu = NSMenu()
        menu.addItem(ClosureMenuItem(title: titles.newWindow) { actions.newWindow() })
        menu.addItem(ClosureMenuItem(title: titles.watching) { actions.setWatching(!paused) })
        return menu
    }
}

/// A menu item that runs a closure when chosen.
@MainActor
private final class ClosureMenuItem: NSMenuItem {
    private let body: @MainActor () -> Void

    init(title: String, body: @escaping @MainActor () -> Void) {
        self.body = body
        super.init(title: title, action: #selector(run), keyEquivalent: "")
        target = self
    }

    required init(coder: NSCoder) { fatalError("not decoded") }

    @objc private func run() { body() }
}

import AppKit
import SwiftUI

/// Native window tabs (APP_DESIGN §4.2): the main windows and the reader windows share one tab group, so a tab can
/// hold a screen or a document. ⌘T, ⌘W, ⌃Tab, ⌘⇧[ and ⌘⇧], Window > Merge All Windows and Move Tab to New Window,
/// and the tab bar itself come from AppKit once a window has a tabbing identifier.
@MainActor
public enum WindowTabbing {
    /// Every Plumb window carries this identifier, so Merge All Windows can merge a screen and a document.
    public static let identifier = NSWindow.TabbingIdentifier("app.plumb.tabs")

    /// How long to wait for SwiftUI to present the window `open` asks for.
    static let presentationTimeout: Duration = .seconds(2)

    /// A window that can be a tab: titled, not a panel (the menu bar extra's window, popovers).
    static func isTabbable(_ window: NSWindow) -> Bool {
        !(window is NSPanel) && window.canBecomeMain && window.styleMask.contains(.titled)
    }

    /// Runs `open` (which asks SwiftUI for a window), then adds the window that appears to `host`'s tabs. In front by
    /// default; `inBackground` leaves the host's tab selected (⌘-click opens behind, ⌘⇧-click in front, as in Safari).
    /// A request that only focuses an existing window (an equal route) adds nothing. Without a host it is just `open`.
    public static func open(asTabOf host: NSWindow? = NSApp.keyWindow, inBackground: Bool = false, _ open: () -> Void) {
        guard let host, isTabbable(host) else {
            open()
            return
        }
        let before = Set(NSApp.windows.map(ObjectIdentifier.init))
        open()
        Task { @MainActor in
            let deadline = ContinuousClock.now + presentationTimeout
            while ContinuousClock.now < deadline {
                if let tab = NSApp.windows.first(where: { !before.contains(ObjectIdentifier($0)) && isTabbable($0) && $0.isVisible }) {
                    if !(host.tabGroup?.windows.contains(tab) ?? false) {
                        host.addTabbedWindow(tab, ordered: .above)
                    }
                    if inBackground {
                        host.tabGroup?.selectedWindow = host
                        host.makeKeyAndOrderFront(nil)
                    } else {
                        tab.makeKeyAndOrderFront(nil)
                    }
                    return
                }
                try? await Task.sleep(for: .milliseconds(40))
            }
        }
    }
}

extension View {
    /// Gives the window this view is in the app's tabbing identifier (see `WindowTabbing`). The tab mode stays
    /// automatic, so ⌘N is a window and the system's "Prefer tabs" setting still applies; tabs the app opens are
    /// added explicitly.
    public func nativeWindowTabs() -> some View {
        background(TabbingIdentifierSetter())
    }
}

private struct TabbingIdentifierSetter: NSViewRepresentable {
    final class Anchor: NSView {
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            window?.tabbingIdentifier = WindowTabbing.identifier
        }
    }

    func makeNSView(context: Context) -> Anchor { Anchor() }
    func updateNSView(_: Anchor, context: Context) {}
}

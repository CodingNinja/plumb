import AppKit
import PlumbShell
import SwiftUI

/// Opens the main shell window from AppKit code (APP_DESIGN 4.8: reopening Plumb always shows a window, and a launch
/// with nothing restored shows the main window, like Mail and Finder). SwiftUI only hands `openWindow` to views, so
/// `ShellAppModel.attach` registers it here; a request made before that is kept and runs on registration.
@MainActor
final class MainWindowOpener {
    static let shared = MainWindowOpener()

    private var opener: (@MainActor () -> Void)?
    private var requested = false

    /// Registered once a scene view has `openWindow` (the menu bar label, from launch, or the first window).
    func register(_ opener: @escaping @MainActor () -> Void) {
        self.opener = opener
        if requested {
            requested = false
            opener()
        }
    }

    /// What the Dock menu does (New Window, Pause or Resume Watching): registered by `ShellAppModel.attach`, nil until the
    /// scenes are up (the Dock then shows only the system's items).
    var dockMenuActions: DockMenu.Actions?

    /// Opens a main window (the default route), now or as soon as the scenes are up.
    func request() {
        if let opener {
            opener()
        } else {
            requested = true
        }
    }
}

/// App-level events SwiftUI's `App` does not surface: the Dock reopen and the end of launch.
final class AppDelegate: NSObject, NSApplicationDelegate {
    /// How long a launch waits for SwiftUI to restore or present its own windows before it opens one.
    static let launchGrace: Duration = .milliseconds(700)

    /// A window the user can see or find: not a panel, popover or the menu bar extra's window.
    @MainActor
    static func hasDocumentLikeWindow(includingMiniaturized: Bool) -> Bool {
        NSApp.windows.contains { window in
            guard !(window is NSPanel), window.canBecomeMain, window.styleMask.contains(.titled) else { return false }
            return window.isVisible || (includingMiniaturized && window.isMiniaturized)
        }
    }

    /// `-PlumbOpenDoc` opens a document window on purpose; a test host shows no windows of its own.
    static func launchOpensItsOwnWindow(arguments: [String], environment: [String: String]) -> Bool {
        arguments.contains("-PlumbOpenDoc") || environment["XCTestConfigurationFilePath"] != nil
    }

    @MainActor
    func applicationWillFinishLaunching(_ notification: Notification) {
        // Settings > General > Appearance, before the first window is drawn.
        AppearancePreference.applyStored()
    }

    /// Settings > General > "Keep running in menu bar": with the menu bar icon shown and that turned off, closing the
    /// last window quits; otherwise Plumb stays open, as Mail does.
    @MainActor
    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        ShellPreferences.quitsAfterLastWindowCloses()
    }

    @MainActor
    func applicationDidFinishLaunching(_ notification: Notification) {
        let info = ProcessInfo.processInfo
        // The on-device AI worker runs while Plumb runs (AM1 5.7), whatever windows the launch shows.
        OnDeviceAI.start(arguments: info.arguments, environment: info.environment)
        guard !Self.launchOpensItsOwnWindow(arguments: info.arguments, environment: info.environment) else { return }
        // A launch in the background (open -g, XCUITest) can finish with no window at all; check once after SwiftUI
        // has had its turn to restore or present one.
        Task { @MainActor in
            try? await Task.sleep(for: Self.launchGrace)
            if !Self.hasDocumentLikeWindow(includingMiniaturized: true) {
                MainWindowOpener.shared.request()
            }
        }
    }

    /// The Dock icon's menu (MBX-02): New Window, and Pause or Resume Watching, for a Mac whose menu bar icon is hidden
    /// (under the notch, or turned off). Built on every right-click, so its words are always current.
    @MainActor
    func applicationDockMenu(_ sender: NSApplication) -> NSMenu? {
        MainWindowOpener.shared.dockMenuActions.map { DockMenu.make($0) }
    }

    /// Quitting stops the on-device AI worker; plumbd puts a job it held back in the queue.
    @MainActor
    func applicationWillTerminate(_ notification: Notification) {
        OnDeviceAI.stop()
    }

    @MainActor
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        // A main window is on screen, or in the Dock: the system brings it back. Otherwise open one, even when only a
        // reader or Keyboard Shortcuts window is open: a Dock click always shows the main window (WIN-06).
        if MainWindowRegistry.hasMainWindow(includingMiniaturized: true) { return true }
        MainWindowOpener.shared.request()
        return false
    }
}

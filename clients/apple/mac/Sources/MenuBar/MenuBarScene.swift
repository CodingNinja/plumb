import AppKit
import PlumbShell
import SwiftUI

/// The menu bar extra (APP_DESIGN 4.10): the plumb bob template image for the current state, and the panel in a
/// window-style popover. It stays while the last window is closed.
struct MenuBarScene: Scene {
    let app: ShellAppModel
    /// Settings > General > Show in menu bar.
    @AppStorage(ShellPreferences.showInMenuBarKey) private var showInMenuBar = true

    var body: some Scene {
        // One-way: only Settings writes the preference. macOS may hide the extra itself (System Settings > Menu Bar,
        // a crowded menu bar); writing that back into the binding made SwiftUI and the status item fight in a loop
        // that hung the app at launch (lead-109). The spec allows for the system hiding it (APP_DESIGN 4.10).
        MenuBarExtra(isInserted: Binding(get: { showInMenuBar }, set: { _ in })) {
            MenuBarPanelHost(app: app)
        } label: {
            MenuBarLabel(app: app)
        }
        .menuBarExtraStyle(.window)
    }
}

/// The panel. It reads the app's menu bar models here, in a view of its own, so the scene body reads nothing
/// observable but the show-in-menu-bar preference and does not re-run on unrelated app changes (b2-44).
private struct MenuBarPanelHost: View {
    let app: ShellAppModel

    var body: some View {
        MenuBarPanel(model: app.menuBar, opening: app.menuBarOpening, close: {
            NSApp.keyWindow?.orderOut(nil)
        }, addRepository: AddRepositoryCoordinator.shared.action)
    }
}

/// The extra's label. It exists from launch, so it is where a launch with no window starts the connection and hands
/// `openWindow` to the model (a notification tap can then open a window).
private struct MenuBarLabel: View {
    let app: ShellAppModel
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        MenuBarGlyph(model: app.menuBar)
            .task {
                app.attach { openWindow(value: $0) }
                app.start()
            }
    }
}

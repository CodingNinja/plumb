import PlumbCore
import PlumbDesign
import PlumbShell
import SwiftUI

@main
struct PlumbApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate

    init() {
        // Once per process, not per window: registers and supervises the plumbd LaunchAgent (AM1 §3, V58).
        DaemonReconnect.beginLaunch()
    }

    var body: some Scene {
        ShellScenes()
        DocumentWindowScene()
        #if DEBUG
            Window("Design system", id: "ds-catalog") {
                DSCatalogView()
                    .frame(minWidth: 560, minHeight: 480)
            }
        #endif
    }
}

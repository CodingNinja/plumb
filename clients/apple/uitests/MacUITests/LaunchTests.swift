import XCTest

final class LaunchTests: XCTestCase {
    /// The app opens a window against the worktree's demo daemon. UITestApp refuses the launch if it could touch the
    /// installed Plumb (same bundle id, or no demo socket).
    @MainActor func testAppLaunchesToAWindow() throws {
        let app = try UITestApp.make()
        UITestApp.launch(app)
        XCTAssertTrue(app.windows.firstMatch.waitForExistence(timeout: 30))
    }

    /// The safety facts themselves, so a run that would endanger the installed app says so by name.
    func testTheAppUnderTestIsNotTheInstalledApp() {
        XCTAssertEqual(UITestApp.targetBundleID, UITestApp.debugBundleID, "the Debug build's bundle id (decisions/uit-01-debug-bundle-id.md)")
        XCTAssertFalse(UITestApp.socketPath.isEmpty, "the demo daemon's socket is passed in")
        XCTAssertFalse(UITestApp.socketPath.contains("Library/Application Support/Plumb"), "never the installed daemon's socket")
    }
}

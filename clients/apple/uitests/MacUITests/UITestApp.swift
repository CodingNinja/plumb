import AppKit
import XCTest

/// The one way a Mac UI test gets an app to launch (decisions/uit-01-debug-bundle-id.md).
///
/// The PO's installed Plumb (/Applications/Plumb.app, bundle id `app.plumb.mac`) and its daemon run on the same Mac
/// as these tests. `XCUIApplication.launch()` terminates every running app with the target's bundle id first, and an
/// app launched without `-PlumbSocket` connects to `~/Library/Application Support/Plumb/run/plumb.sock`, the
/// installed daemon. So every launch:
/// - refuses to start when the app under test carries the installed app's bundle id (the Debug build must be
///   `app.plumb.mac.dev`);
/// - refuses to start without the worktree's demo daemon (`PLUMB_SOCKET`, set by the `make ui*` targets);
/// - gives the app the worktree's data folder (`PLUMB_DATA_DIR`), so nothing it writes lands in the installed app's
///   Application Support;
/// - ignores saved window state, so runs are independent.
enum UITestApp {
    /// The installed app's bundle id: never the app under test.
    static let installedBundleID = "app.plumb.mac"
    /// The Debug build's bundle id.
    static let debugBundleID = "app.plumb.mac.dev"

    static var socketPath: String { ProcessInfo.processInfo.environment["PLUMB_SOCKET"] ?? "" }
    static var dataDirectory: String { ProcessInfo.processInfo.environment["PLUMB_DATA_DIR"] ?? "" }

    /// `Plumb.app` beside the runner (`…/Debug/PlumbMacUITests-Runner.app/Contents/PlugIns/PlumbMacUITests.xctest`).
    static var targetAppURL: URL {
        Bundle(for: Marker.self).bundleURL
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appending(path: "Plumb.app")
    }

    /// The bundle id the built app under test carries.
    static var targetBundleID: String? {
        Bundle(url: targetAppURL)?.bundleIdentifier
    }

    /// Why a launch would be unsafe, or nil when it is safe.
    static var unsafeReason: String? {
        guard let id = targetBundleID else {
            return "the app under test was not found at \(targetAppURL.path)"
        }
        if id == installedBundleID {
            return "the app under test has the installed app's bundle id \(id): launching it would quit the installed Plumb"
        }
        if socketPath.isEmpty {
            return "PLUMB_SOCKET is not set: run the UI tests through `make ui` / `make ui-reader` / `make ui-today`, which start the worktree's demo daemon (without it the app would talk to the installed daemon)"
        }
        return nil
    }

    /// A configured app, not yet launched. Throws (and so skips nothing silently: the test fails) when unsafe.
    /// `deadSocket`: point the app at a socket beside the demo daemon's where nothing listens (the offline state).
    /// `restoresState`: let macOS restore the windows of the last quit (window restoration, audit row 40). Off by
    /// default so a test always starts from the window its arguments ask for. On, the Debug app's own saved state is used
    /// and "close windows when quitting" is turned off for this launch only (the argument domain), so ⌘Q keeps them.
    @MainActor static func make(arguments: [String] = [], deadSocket: Bool = false, restoresState: Bool = false, file: StaticString = #filePath, line: UInt = #line) throws -> XCUIApplication {
        if let reason = unsafeReason {
            XCTFail("UI test refused to launch: \(reason)", file: file, line: line)
            throw UnsafeLaunch(reason: reason)
        }
        let app = XCUIApplication()
        let socket = deadSocket ? (socketPath as NSString).deletingLastPathComponent + "/nobody-listens.sock" : socketPath
        let persistence = restoresState ? ["-NSQuitAlwaysKeepsWindows", "YES"] : ["-ApplePersistenceIgnoreState", "YES"]
        app.launchArguments = persistence + ["-PlumbSocket", socket] + arguments
        if !dataDirectory.isEmpty {
            app.launchEnvironment["PLUMB_DATA_DIR"] = dataDirectory
        }
        return app
    }

    /// Launches `app`, brings it to the front and waits for a window.
    @MainActor static func launch(_ app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) {
        app.launch()
        // macOS 14+ does not let a launched app take focus from the frontmost one; keystrokes would go there.
        app.activate()
        XCTAssertTrue(app.wait(for: .runningForeground, timeout: 30), "Plumb comes to the front", file: file, line: line)
    }

    struct UnsafeLaunch: Error, CustomStringConvertible {
        let reason: String
        var description: String { "UI test refused to launch: \(reason)" }
    }

    private final class Marker {}
}

// MARK: Input only while Plumb is in front

/// Every key and click a UI test sends goes through these (uit-02). The PO works at this Mac while suites run; when
/// another app's window covers Plumb, XCUITest's synthesized keys and clicks land in that app (seen 2026-11-28: ⌘7–⌘9
/// went to another app). So a key is sent only while Plumb is the active app and its front window is hittable (an AX
/// hit test at the window's point finds Plumb), and a click only while the element itself is hittable. Otherwise the
/// test fails with a sentence saying so and nothing is sent.
extension UITestApp {
    /// Brings `app` to the front (up to three tries) and proves it is there, or fails the test and throws.
    /// `menuOpen`: a menu of Plumb's is open (it covers the window, and activating would close it), so only the
    /// active-app check applies.
    @MainActor static func front(_ app: XCUIApplication, menuOpen: Bool = false, file: StaticString = #filePath, line: UInt = #line) throws {
        func inFront() -> Bool {
            guard app.state == .runningForeground else { return false }
            if menuOpen { return true }
            let window = app.windows.firstMatch
            return window.exists && window.isHittable
        }
        if inFront() { return }
        for _ in 1 ... 3 {
            app.activate()
            let held = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in inFront() }, object: nil)
            if XCTWaiter().wait(for: [held], timeout: 10) == .completed { return }
        }
        XCTFail("Plumb is not in front (another app's window covers it, or it has no window); no key or click sent", file: file, line: line)
        throw UnsafeLaunch(reason: "Plumb is not frontmost")
    }

    /// Fails and throws unless `element` can be clicked where it is: Plumb in front and nothing over the element.
    @MainActor static func clickable(_ element: XCUIElement, in app: XCUIApplication, menuOpen: Bool, file: StaticString, line: UInt) throws {
        try front(app, menuOpen: menuOpen, file: file, line: line)
        let hittable = XCTNSPredicateExpectation(predicate: NSPredicate(format: "isHittable == true"), object: element)
        guard XCTWaiter().wait(for: [hittable], timeout: 10) == .completed else {
            XCTFail("\(element.description) is covered or off screen; not clicked", file: file, line: line)
            throw UnsafeLaunch(reason: "element not hittable")
        }
    }
}

extension XCUIApplication {
    /// `typeKey` once Plumb is proven in front.
    @MainActor func safeKey(_ key: String, _ flags: XCUIElement.KeyModifierFlags = [], menuOpen: Bool = false, file: StaticString = #filePath, line: UInt = #line) throws {
        try UITestApp.front(self, menuOpen: menuOpen, file: file, line: line)
        typeKey(key, modifierFlags: flags)
    }

    @MainActor func safeKey(_ key: XCUIKeyboardKey, _ flags: XCUIElement.KeyModifierFlags = [], menuOpen: Bool = false, file: StaticString = #filePath, line: UInt = #line) throws {
        try UITestApp.front(self, menuOpen: menuOpen, file: file, line: line)
        typeKey(key, modifierFlags: flags)
    }

    /// `typeText` once Plumb is proven in front.
    @MainActor func safeType(_ text: String, file: StaticString = #filePath, line: UInt = #line) throws {
        try UITestApp.front(self, file: file, line: line)
        typeText(text)
    }
}

extension XCUIElement {
    /// `click` once Plumb is in front and the element is hittable.
    @MainActor func safeClick(in app: XCUIApplication, menuOpen: Bool = false, file: StaticString = #filePath, line: UInt = #line) throws {
        try UITestApp.clickable(self, in: app, menuOpen: menuOpen, file: file, line: line)
        click()
    }

    /// `typeText` into this element once Plumb is in front.
    @MainActor func safeType(_ text: String, in app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) throws {
        try UITestApp.front(app, file: file, line: line)
        typeText(text)
    }
}

extension XCUICoordinate {
    /// A click at this point once Plumb is in front and the element the point is measured from is hittable.
    @MainActor func safeClick(in app: XCUIApplication, menuOpen: Bool = false, file: StaticString = #filePath, line: UInt = #line) throws {
        try UITestApp.clickable(referencedElement, in: app, menuOpen: menuOpen, file: file, line: line)
        click()
    }
}

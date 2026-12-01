import AppKit
import XCTest

/// Launch, reading and checking helpers for the main-window (shell) suites. Launches go through `UITestApp`.
enum ShellHarness {
    static let slow: TimeInterval = 30

    /// The repository root of this worktree (from `#filePath`), so a run reads its own fixtures and catalogs.
    static var root: URL {
        URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
    }

    /// The demo repository with the most documents: the richest pages.
    static var richestRepo: String? {
        let data = (try? Data(contentsOf: root.appending(path: "fixtures-demo/world/repos.json"))) ?? Data()
        let list = (try? JSONSerialization.jsonObject(with: data)) as? [[String: Any]] ?? []
        return list.max { ($0["doc_count"] as? Int ?? 0) < ($1["doc_count"] as? Int ?? 0) }?["id"] as? String
    }

    /// Launches the main window on `repo` (nil: All repositories) in `appearance` ("light" / "dark"): the app's own
    /// Settings > General > Appearance key, given in the argument domain so nothing is stored.
    @MainActor static func launch(repo: String? = richestRepo, appearance: String = "light", extra: [String] = [], deadSocket: Bool = false) throws -> XCUIApplication {
        var arguments = ["-PlumbFixedClock", TodayFixtures.asOf, "-app.appearance", appearance]
        if let repo { arguments += ["-PlumbOpenRoute", "plumb://repo/\(repo)"] }
        let app = try UITestApp.make(arguments: arguments + extra, deadSocket: deadSocket)
        UITestApp.launch(app)
        XCTAssertTrue(app.windows.firstMatch.waitForExistence(timeout: slow), "a window opens")
        XCTAssertTrue(sidebar(app).waitForExistence(timeout: slow), "the sidebar is on screen")
        return app
    }

    /// Brings Plumb to the front and proves it is there before a key or click is sent (UITestApp.front: Plumb active
    /// and its front window hittable). Not the sidebar: a page may hide it (a drill-in page, a narrow window), and
    /// uit-02's first run failed ⌘2 that way although Plumb was in front.
    @MainActor static func front(_ app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) throws {
        try UITestApp.front(app, file: file, line: line)
    }

    static func sidebar(_ app: XCUIApplication) -> XCUIElement {
        app.windows.firstMatch.outlines.firstMatch
    }

    // MARK: Reading the screen

    struct Text: CustomStringConvertible {
        let text: String
        let frame: CGRect
        let type: XCUIElement.ElementType
        let identifier: String
        var description: String { "'\(text.prefix(120))' [\(type.rawValue) id=\(identifier)]" }
    }

    /// Every label, value and title under `element`, read in one accessibility snapshot (fast, and consistent).
    @MainActor static func texts(in element: XCUIElement) -> [Text] {
        guard let snapshot = try? element.snapshot() else { return [] }
        var out: [Text] = []
        func walk(_ node: XCUIElementSnapshot) {
            var seen = Set<String>()
            for raw in [node.label, node.title, (node.value as? String) ?? ""] {
                let text = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !text.isEmpty, seen.insert(text).inserted else { continue }
                out.append(Text(text: text, frame: node.frame, type: node.elementType, identifier: node.identifier))
            }
            node.children.forEach(walk)
        }
        walk(snapshot)
        return out
    }

    /// Whether any element under `element` is a spinner (a loading state still showing).
    @MainActor static func isLoading(_ element: XCUIElement) -> Bool {
        element.progressIndicators.count > 0 && element.progressIndicators.firstMatch.isHittable
    }

    /// Every key of the app's string catalogs (PlumbShell's resources and the Mac app's): a key on screen means a string
    /// that failed to resolve.
    static let catalogKeys: Set<String> = {
        let folders = [
            root.appending(path: "clients/apple/packages/PlumbShell/Sources/PlumbShell/Resources"),
            root.appending(path: "clients/apple/mac/Resources"),
            root.appending(path: "clients/apple/packages/PlumbKit/Sources"),
        ]
        var keys = Set<String>()
        for folder in folders {
            guard let walker = FileManager.default.enumerator(at: folder, includingPropertiesForKeys: nil) else { continue }
            for case let url as URL in walker where url.pathExtension == "xcstrings" {
                guard let data = try? Data(contentsOf: url),
                      let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                      let strings = object["strings"] as? [String: Any] else { continue }
                // Only dotted keys: a plain key ("Cancel") is its own English text.
                keys.formUnion(strings.keys.filter { $0.contains(".") && !$0.contains(" ") })
            }
        }
        return keys
    }()

    /// Words that only appear when something failed underneath and leaked to the screen.
    static let errorMarks = [
        "Error Domain=", "NSCocoaErrorDomain", "NSPOSIXErrorDomain", "couldn’t be completed", "couldn't be completed",
        "Optional(", "unknown method", "method not found", "-32601", "-32602", "internal error", "nil", "(null)", "%@", "%lld",
    ]

    /// An honest "not built yet: <task>" note (memory: no hiding unbuilt features): reported, never a failure.
    static func unbuiltNotes(in texts: [Text]) -> [String] {
        texts.filter { $0.text.localizedCaseInsensitiveContains("not built yet") }.map(\.text)
    }

    /// What is wrong with the texts a person sees: raw catalog keys, leaked errors.
    static func problems(in texts: [Text], allowing allowed: [String] = []) -> [String] {
        var found: [String] = []
        for item in texts {
            if catalogKeys.contains(item.text) {
                found.append("raw string key \(item)")
                continue
            }
            for mark in errorMarks where !allowed.contains(mark) {
                let hit = mark == "nil" ? item.text == "nil" || item.text.hasSuffix(" nil") : item.text.localizedCaseInsensitiveContains(mark)
                if hit { found.append("'\(mark)' on screen: \(item)") }
            }
        }
        return found
    }

    /// Attaches a screenshot (kept; `make ui` exports it into design/Renders/ui/).
    @MainActor static func capture(_ element: XCUIElement, named name: String, in test: XCTestCase) {
        let screenshot = element.screenshot()
        // Also as design/Renders/ui/<name>.png (gitignored), so a person can look without opening the result bundle.
        let folder = root.appending(path: "design/Renders/ui")
        try? FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        try? screenshot.pngRepresentation.write(to: folder.appending(path: "\(name).png"))
        let attachment = XCTAttachment(screenshot: screenshot)
        attachment.name = name
        attachment.lifetime = .keepAlways
        test.add(attachment)
    }

    /// Attaches text (kept), for a failure that needs what the screen said.
    static func note(_ text: String, named name: String, in test: XCTestCase) {
        let attachment = XCTAttachment(string: text)
        attachment.name = name
        attachment.lifetime = .keepAlways
        test.add(attachment)
    }

    /// Waits until `condition` holds or `timeout` passes (test-side waiting, the XCTest way).
    @MainActor @discardableResult static func eventually(timeout: TimeInterval = slow, _ condition: @escaping () -> Bool) -> Bool {
        let expectation = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in condition() }, object: nil)
        return XCTWaiter().wait(for: [expectation], timeout: timeout) == .completed
    }
}

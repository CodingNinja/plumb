import XCTest

/// The smoke suite (uit-01, design/plans/ui-tests-audit.md rows 2, 3, 30, 43): against the demo daemon, open every
/// sidebar destination (⌘1…⌘9, the rows the window's lens shows) and every Settings pane, and check that each shows
/// real content or its designed empty / loading / offline sentence: never a blank page, a raw string key or a leaked
/// error. A screenshot of each is kept (exported to design/Renders/ui/), in light and in dark.
final class ShellSmokeTests: XCTestCase {
    override func setUp() {
        // A walk with accessibility audits takes minutes on a busy Mac; the per-test hang deadline is the Makefile's
        // maximum (UI_TEST_MAX, 10 min), not the 5-minute default, which these walks passed without hanging (uit-03 run).
        executionTimeAllowance = 600
        continueAfterFailure = true
    }

    // MARK: Sidebar destinations

    @MainActor func testEveryDestinationShowsContentLight() throws {
        try walkDestinations(appearance: "light", audit: false)
    }

    @MainActor func testEveryDestinationShowsContentDark() throws {
        try walkDestinations(appearance: "dark", audit: false)
    }

    @MainActor func testEveryDestinationPassesTheAccessibilityAuditLight() throws {
        try walkDestinations(appearance: "light", audit: true)
    }

    @MainActor func testEveryDestinationPassesTheAccessibilityAuditDark() throws {
        try walkDestinations(appearance: "dark", audit: true)
    }

    /// ⌘1…⌘9 open the Nth sidebar row of the window's lens (decisions/lead-23-shortcuts-follow-sidebar.md).
    @MainActor private func walkDestinations(appearance: String, audit: Bool) throws {
        let app = try ShellHarness.launch(appearance: appearance)
        let window = app.windows.firstMatch
        let sidebar = ShellHarness.sidebar(app)
        var unbuilt: [String] = []
        for row in 1 ... 9 {
            // macOS 26 can take the app out of the foreground between steps (another app's window, the audit).
            try ShellHarness.front(app)
            try app.safeKey("\(row)", .command)
            let name = selectedRowName(sidebar) ?? "row\(row)"
            // A page may say it is loading for a moment; it must settle into content or a sentence.
            let settled = ShellHarness.eventually { !ShellHarness.isLoading(window) }
            let slug = "\(row)-" + slugged(name)
            ShellHarness.capture(window, named: "smoke-\(slug)-\(appearance)", in: self)
            XCTAssertTrue(settled, "⌘\(row) \(name): still loading after \(Int(ShellHarness.slow)) s")
            let page = detailTexts(window: window, sidebar: sidebar)
            XCTAssertFalse(page.isEmpty, "⌘\(row) \(name): the page is blank (no text beside the sidebar)")
            let problems = ShellHarness.problems(in: page)
            XCTAssertTrue(problems.isEmpty, "⌘\(row) \(name): \(problems.joined(separator: " | "))")
            unbuilt += ShellHarness.unbuiltNotes(in: page).map { "\(name): \($0)" }
            if !problems.isEmpty || page.isEmpty {
                ShellHarness.note(page.map(\.description).joined(separator: "\n"), named: "smoke-\(slug)-\(appearance)-texts", in: self)
            }
            if audit {
                try XCTContext.runActivity(named: "audit \(name) \(appearance)") { _ in try ReaderHarness.audit(app) }
            }
        }
        if !unbuilt.isEmpty {
            ShellHarness.note(unbuilt.joined(separator: "\n"), named: "smoke-unbuilt-\(appearance)", in: self)
        }
    }

    // MARK: Settings

    @MainActor func testEverySettingsPaneShowsContentLight() throws {
        try walkSettings(appearance: "light", audit: false)
    }

    @MainActor func testEverySettingsPaneShowsContentDark() throws {
        try walkSettings(appearance: "dark", audit: false)
    }

    @MainActor func testEverySettingsPanePassesTheAccessibilityAudit() throws {
        try walkSettings(appearance: "light", audit: true)
    }

    /// Opens Plumb > Settings… and clicks every pane in the window's toolbar. Nothing in a pane is pressed: Settings ›
    /// Agents & Command Line's Install writes ~/.local/bin, which a test must never do on this Mac.
    @MainActor private func walkSettings(appearance: String, audit: Bool) throws {
        let app = try ShellHarness.launch(appearance: appearance)
        try ShellHarness.front(app)
        try ReaderHarness.choose(app, "Plumb", "Settings…")
        let settings = settingsWindow(app)
        XCTAssertTrue(paneButtons(settings).count >= 6, "Plumb > Settings… opens the Settings window")
        let panes = paneButtons(settings)
        XCTAssertGreaterThanOrEqual(panes.count, 6, "the Settings toolbar lists its panes: \(panes.map(\.label))")
        for index in panes.indices {
            let pane = paneButtons(settings)[index]
            app.activate()
            XCTAssertTrue(ShellHarness.eventually(timeout: 10) { pane.isHittable }, "Settings is in front before pane \(index + 1)")
            try pane.safeClick(in: app)
            let window = settingsWindow(app)
            // The toolbar buttons of a SwiftUI Settings scene carry no label; the window takes the selected pane's
            // title ("General", "Repositories"…), as System Settings and Mail's Settings do.
            let name = [pane.label, pane.title, window.title].first { !$0.isEmpty } ?? "pane\(index + 1)"
            let settled = ShellHarness.eventually { !ShellHarness.isLoading(window) }
            ShellHarness.capture(window, named: "settings-\(slugged(name))-\(appearance)", in: self)
            XCTAssertTrue(settled, "Settings › \(name): still loading after \(Int(ShellHarness.slow)) s")
            let toolbarBottom = window.toolbars.firstMatch.exists ? window.toolbars.firstMatch.frame.maxY : window.frame.minY + 80
            let body = ShellHarness.texts(in: window).filter { $0.frame.minY >= toolbarBottom - 1 }
            XCTAssertFalse(body.isEmpty, "Settings › \(name): the pane is blank")
            let problems = ShellHarness.problems(in: body)
            XCTAssertTrue(problems.isEmpty, "Settings › \(name): \(problems.joined(separator: " | "))")
            if !problems.isEmpty || body.isEmpty {
                ShellHarness.note(body.map(\.description).joined(separator: "\n"), named: "settings-\(slugged(name))-texts", in: self)
            }
            if audit {
                try XCTContext.runActivity(named: "audit Settings \(name)") { _ in try ReaderHarness.audit(app) }
            }
        }
    }

    // MARK: Agents › Sessions (m89-11)

    /// The Agents page's Sessions lens lists the repository's assistant sessions (wired by nd-02, 8002cb66).
    @MainActor func testAgentsSessionsList() throws {
        let app = try ShellHarness.launch()
        let window = app.windows.firstMatch
        let sidebar = ShellHarness.sidebar(app)
        // The Agents row, whichever number the lens gives it.
        let agents = sidebar.cells.containing(NSPredicate(format: "label BEGINSWITH[c] %@ OR label BEGINSWITH[c] %@", "Agents", "AI assistants")).firstMatch
        XCTAssertTrue(agents.waitForExistence(timeout: ShellHarness.slow), "the sidebar has the Agents row")
        try ShellHarness.front(app)
        try agents.safeClick(in: app)
        ShellHarness.capture(window, named: "smoke-agents-light", in: self)
        // A lens capsule reads "Sessions, 3 of 3" (its place in the bar, then its count): match the name before the comma.
        // Seen 2026-11-28 (fp-08a): the accessibility tree also holds a copy of the page with no frame ({inf, inf}), and
        // element-by-element lookups lose track while the page redraws. So each check reads one snapshot of the window,
        // keeps only what is on screen, and the click lands where the capsule is.
        let isSessionsLens: (XCUIElementSnapshot) -> Bool = {
            $0.elementType == .button && ($0.label == "Sessions" || $0.label.hasPrefix("Sessions,"))
        }
        var spot: CGRect?
        ShellHarness.eventually { spot = Self.onScreen(in: window, where: isSessionsLens)?.frame.intersection(window.frame); return spot != nil }
        guard let spot else { return XCTFail("the Agents page offers a Sessions lens a person can click") }
        let origin = window.coordinate(withNormalizedOffset: .zero)
        try origin.withOffset(CGVector(dx: spot.midX - window.frame.minX, dy: spot.midY - window.frame.minY)).safeClick(in: app)
        XCTAssertTrue(
            ShellHarness.eventually(timeout: 10) { Self.onScreen(in: window, where: isSessionsLens)?.isSelected == true },
            "a click on Sessions chooses it"
        )
        let listed = ShellHarness.eventually { Self.onScreen(in: window) { $0.identifier == "agents.sessions" } != nil }
        XCTAssertTrue(listed, "the Sessions list (agents.sessions) is on screen")
        if !listed, let root = try? window.snapshot() {
            var lines: [String] = []
            var stack: [(XCUIElementSnapshot, Int)] = [(root, 0)]
            while let (node, depth) = stack.popLast() {
                if !node.frame.isInfinite, depth < 14 {
                    lines.append(String(repeating: " ", count: depth) + "\(node.elementType.rawValue) id=\(node.identifier) label=\(node.label.prefix(60)) \(node.frame)")
                }
                stack.append(contentsOf: node.children.reversed().map { ($0, depth + 1) })
            }
            ShellHarness.note(lines.joined(separator: "\n"), named: "smoke-agents-sessions-tree", in: self)
        }
        ShellHarness.capture(window, named: "smoke-agents-sessions-light", in: self)
        // The placeholder note from before the list was wired must be gone.
        XCTAssertNil(Self.onScreen(in: window) { $0.label.contains("ag-04") }, "the Sessions lens shows the list, not the old 'not built yet' note")
    }

    /// The first element in one snapshot of `window` that matches and shows at least partly inside the window (a copy
    /// of a view with no frame is skipped; a list taller than its pane counts). Nil when none does or the snapshot fails.
    @MainActor private static func onScreen(in window: XCUIElement, where match: (XCUIElementSnapshot) -> Bool) -> XCUIElementSnapshot? {
        guard let root = try? window.snapshot() else { return nil }
        let bounds = root.frame
        var stack: [XCUIElementSnapshot] = [root]
        while let node = stack.popLast() {
            let frame = node.frame
            if match(node), !frame.isInfinite, !frame.isNull, !frame.intersection(bounds).isEmpty {
                return node
            }
            stack.append(contentsOf: node.children.reversed())
        }
        return nil
    }

    // MARK: Helpers

    /// The selected sidebar row's name (its label up to the first comma).
    @MainActor private func selectedRowName(_ sidebar: XCUIElement) -> String? {
        let selected = sidebar.cells.matching(NSPredicate(format: "isSelected == true")).firstMatch
        guard selected.waitForExistence(timeout: 5) else { return nil }
        let label = selected.label.isEmpty ? selected.staticTexts.firstMatch.label : selected.label
        return label.components(separatedBy: ",").first?.trimmingCharacters(in: .whitespaces)
    }

    /// The texts of the page beside the sidebar, below the toolbar.
    @MainActor private func detailTexts(window: XCUIElement, sidebar: XCUIElement) -> [ShellHarness.Text] {
        let left = sidebar.exists ? sidebar.frame.maxX : window.frame.minX
        let top = window.frame.minY + 52
        return ShellHarness.texts(in: window).filter { $0.frame.minX >= left - 1 && $0.frame.minY >= top && $0.frame.width > 0 }
    }

    /// The Settings window: the one whose toolbar holds the panes (it takes the selected pane's title, so not by title).
    @MainActor private func settingsWindow(_ app: XCUIApplication) -> XCUIElement {
        var found: XCUIElement?
        ShellHarness.eventually {
            found = app.windows.allElementsBoundByIndex.first { self.paneButtons($0).count >= 6 }
            return found != nil
        }
        return found ?? app.windows.firstMatch
    }

    @MainActor private func paneButtons(_ settings: XCUIElement) -> [XCUIElement] {
        let toolbar = settings.toolbars.firstMatch
        let buttons = toolbar.buttons.allElementsBoundByIndex
        return buttons.isEmpty ? toolbar.radioButtons.allElementsBoundByIndex : buttons
    }

    private func slugged(_ name: String) -> String {
        name.lowercased().map { $0.isLetter || $0.isNumber ? $0 : "-" }.reduce(into: "") { $0.append($1) }
            .replacingOccurrences(of: "--", with: "-").trimmingCharacters(in: CharacterSet(charactersIn: "-"))
    }
}

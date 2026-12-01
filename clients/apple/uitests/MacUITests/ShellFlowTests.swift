import XCTest

/// The main window's everyday flows from the keyboard (design/plans/ui-tests-audit.md rows 31, 32, 41): the ⌘K
/// palette, the search fields, and the offline state. Each flow is checked for what a person sees (no blank, no raw
/// key, no leaked error), passes the accessibility audit, and is kept as a screenshot in light and dark.
/// Runs under `make ui SUITE=ShellFlowTests`.
final class ShellFlowTests: XCTestCase {
    override func setUp() {
        // A walk with accessibility audits takes minutes on a busy Mac; the per-test hang deadline is the Makefile's
        // maximum (UI_TEST_MAX, 10 min), not the 5-minute default, which these walks passed without hanging (uit-03 run).
        executionTimeAllowance = 600
        continueAfterFailure = false
    }

    // MARK: ⌘K palette (row 31)

    @MainActor func testPaletteLight() throws { try palette(appearance: "light") }
    @MainActor func testPaletteDark() throws { try palette(appearance: "dark") }

    /// ⌘K opens the palette ("Search and commands") with its field focused; typing a word lists results; ↩ opens the
    /// first and closes the palette; Go › Command Palette… opens it too, and Esc closes it.
    @MainActor private func palette(appearance: String) throws {
        let app = try ShellHarness.launch(appearance: appearance)
        let window = app.windows.firstMatch
        let panel = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Search and commands")).firstMatch
        try app.safeShortcut("k", .command)
        XCTAssertTrue(panel.waitForExistence(timeout: ShellHarness.slow), "⌘K opens the palette")
        let field = app.textFields.matching(NSPredicate(format: "placeholderValue BEGINSWITH %@", "Search")).firstMatch
        XCTAssertTrue(field.waitForExistence(timeout: 10), "the palette has its search field")
        ShellHarness.capture(window, named: "palette-empty-\(appearance)", in: self)
        let empty = ShellHarness.texts(in: panel)
        XCTAssertTrue(ShellHarness.problems(in: empty).isEmpty, "empty palette: \(ShellHarness.problems(in: empty))")
        try XCTContext.runActivity(named: "audit palette \(appearance)") { _ in try ReaderHarness.audit(app) }

        // Typing goes into the field (it has the focus): a word every demo repository has.
        try app.safeType("readme")
        XCTAssertTrue(ShellHarness.eventually { (field.value as? String)?.lowercased() == "readme" }, "the typed word is in the field")
        let results = panel.buttons.matching(NSPredicate(format: "label != ''"))
        XCTAssertTrue(ShellHarness.eventually { results.count > 0 }, "the palette lists results for “readme”")
        ShellHarness.capture(window, named: "palette-results-\(appearance)", in: self)
        let listed = ShellHarness.texts(in: panel)
        XCTAssertTrue(ShellHarness.problems(in: listed).isEmpty, "palette results: \(ShellHarness.problems(in: listed))")

        let windows = app.windows.count
        let before = ShellHarness.texts(in: window).map(\.text)
        try app.safeKey(.return, [])
        XCTAssertTrue(ShellHarness.eventually { !panel.exists }, "↩ opens the first result and closes the palette")
        XCTAssertTrue(
            ShellHarness.eventually { app.windows.count > windows || ShellHarness.texts(in: window).map(\.text) != before },
            "↩ went somewhere: a reader window opened or the page changed"
        )

        // The menu path and Esc.
        try ReaderHarness.choose(app, "Go", "Command Palette…")
        XCTAssertTrue(panel.waitForExistence(timeout: ShellHarness.slow), "Go › Command Palette… opens the palette")
        try app.safeKey(.escape, [])
        XCTAssertTrue(ShellHarness.eventually { !panel.exists }, "Esc closes the palette")
    }

    /// "How does ___ work?" is answered on this Mac above the results when Apple Intelligence is on, and leaves no
    /// trace when it is off (m89-15). Either way the palette shows no error and stays usable.
    @MainActor func testPaletteHowDoesQuestion() throws {
        let app = try ShellHarness.launch()
        let window = app.windows.firstMatch
        let panel = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Search and commands")).firstMatch
        try app.safeShortcut("k", .command)
        XCTAssertTrue(panel.waitForExistence(timeout: ShellHarness.slow), "⌘K opens the palette")
        try app.safeType("how does trim work?")
        // Give an on-device answer time to arrive (a spinner while it thinks).
        ShellHarness.eventually(timeout: 20) { !ShellHarness.isLoading(panel) }
        ShellHarness.capture(window, named: "palette-how-does-light", in: self)
        let texts = ShellHarness.texts(in: panel)
        ShellHarness.note(texts.map(\.description).joined(separator: "\n"), named: "palette-how-does-texts", in: self)
        XCTAssertTrue(ShellHarness.problems(in: texts).isEmpty, "“how does trim work?”: \(ShellHarness.problems(in: texts))")
        try app.safeKey(.escape, [])
        XCTAssertTrue(ShellHarness.eventually { !panel.exists }, "Esc closes the palette")
    }

    // MARK: Search fields (row 32)

    /// ⇧⌘F (Edit › Search Repository…) puts the cursor in a search field; what is typed goes there; Esc leaves it.
    /// ⌥⌘F (Edit › Focus Search Field) does the same on a page with a search box. ⌘F (Edit › Find…) is checked through
    /// its menu item being there and enabled where a page can find.
    @MainActor func testSearchFieldsTakeTheKeyboard() throws {
        let app = try ShellHarness.launch()
        let window = app.windows.firstMatch
        func focusedField() -> XCUIElement {
            app.descendants(matching: .any).matching(NSPredicate(format: "(elementType == %d OR elementType == %d) AND hasKeyboardFocus == true",
                                                                 XCUIElement.ElementType.searchField.rawValue,
                                                                 XCUIElement.ElementType.textField.rawValue)).firstMatch
        }
        try app.safeShortcut("f", [.command, .shift])
        XCTAssertTrue(focusedField().waitForExistence(timeout: ShellHarness.slow), "⇧⌘F puts the cursor in a search field")
        try app.safeType("trim")
        XCTAssertTrue(ShellHarness.eventually { ((focusedField().value as? String) ?? "").lowercased().contains("trim") }, "the word goes into the search field")
        ShellHarness.eventually(timeout: 10) { !ShellHarness.isLoading(window) }
        ShellHarness.capture(window, named: "search-repository-light", in: self)
        let texts = ShellHarness.texts(in: window)
        XCTAssertTrue(ShellHarness.problems(in: texts).isEmpty, "repository search: \(ShellHarness.problems(in: texts))")
        try XCTContext.runActivity(named: "audit repository search") { _ in try ReaderHarness.audit(app) }
        try app.safeKey(.escape, [])

        try app.safeShortcut("f", [.command, .option])
        XCTAssertTrue(focusedField().waitForExistence(timeout: ShellHarness.slow), "⌥⌘F puts the cursor in the page's search box")
        try app.safeKey(.escape, [])

        let find = TodayScreen.menuState(app, "Edit").first { $0.hasPrefix("Find") }
        XCTAssertNotNil(find, "Edit has Find")
    }

    // MARK: Offline (row 41)

    @MainActor func testOfflineLight() throws { try offline(appearance: "light") }
    @MainActor func testOfflineDark() throws { try offline(appearance: "dark") }

    /// With nothing listening on its socket, the window says in a sentence that Plumb's background service can't be
    /// reached and offers Reconnect Now; pressing it keeps the window calm (no error text) while it tries again.
    @MainActor private func offline(appearance: String) throws {
        let app = try ShellHarness.launch(appearance: appearance, deadSocket: true)
        let window = app.windows.firstMatch
        // A picture first: a screenshot needs no accessibility answer from the app (uit-03's run saw the window's
        // accessibility snapshot time out while offline).
        ShellHarness.eventually(timeout: 10) { false }
        ShellHarness.capture(window, named: "offline-first-\(appearance)", in: self)
        let sentence = window.descendants(matching: .any).matching(NSPredicate(
            format: "label CONTAINS[c] %@ OR label CONTAINS[c] %@ OR value CONTAINS[c] %@ OR value CONTAINS[c] %@",
            "background service", "isn't connected", "background service", "isn't connected"
        )).firstMatch
        XCTAssertTrue(sentence.waitForExistence(timeout: 60), "the window says Plumb's background service can't be reached")
        let reconnect = window.buttons["Reconnect Now"].firstMatch
        XCTAssertTrue(reconnect.waitForExistence(timeout: ShellHarness.slow), "the window offers Reconnect Now")
        ShellHarness.capture(window, named: "offline-\(appearance)", in: self)
        let texts = ShellHarness.texts(in: window)
        XCTAssertTrue(ShellHarness.problems(in: texts).isEmpty, "offline: \(ShellHarness.problems(in: texts))")
        try XCTContext.runActivity(named: "audit offline \(appearance)") { _ in try ReaderHarness.audit(app) }
        try reconnect.safeClick(in: app)
        XCTAssertTrue(ShellHarness.eventually(timeout: 10) { sentence.exists }, "after Reconnect Now it still says so (nothing listens)")
        let after = ShellHarness.texts(in: window)
        XCTAssertTrue(ShellHarness.problems(in: after).isEmpty, "after Reconnect Now: \(ShellHarness.problems(in: after))")
    }
}

// MARK: Drill-in (row 24)

extension ShellFlowTests {
    @MainActor func testSystemsDrillInLight() throws { try drillIn(appearance: "light") }
    @MainActor func testSystemsDrillInDark() throws { try drillIn(appearance: "dark") }

    /// Systems: a click on a card opens its page and the window's sidebar steps aside; ⌃⌘L shows the list of the
    /// others beside the page (View › Show … List flips to Hide); Esc comes back to the cards and the sidebar returns.
    @MainActor private func drillIn(appearance: String) throws {
        let app = try ShellHarness.launch(appearance: appearance)
        let window = app.windows.firstMatch
        let sidebar = ShellHarness.sidebar(app)
        // The row is "Project areas" in plain words, "Systems" for a developer; a cell's name is the text inside it.
        let row = sidebar.cells.containing(NSPredicate(format: "label BEGINSWITH[c] %@ OR label BEGINSWITH[c] %@", "Systems", "Project areas")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: ShellHarness.slow), "the sidebar has Systems")
        try row.safeClick(in: app)
        let card = window.descendants(matching: .any).matching(identifier: "systems.card").firstMatch
        XCTAssertTrue(card.waitForExistence(timeout: ShellHarness.slow), "Systems shows its cards")
        let name = card.label.components(separatedBy: ".").first ?? card.label
        try card.safeClick(in: app)
        XCTAssertTrue(ShellHarness.eventually { !card.isHittable }, "a click on \(name) opens its page (the cards step back)")
        XCTAssertTrue(ShellHarness.eventually { !sidebar.exists || !sidebar.isHittable }, "the window's sidebar steps aside for the page")
        ShellHarness.eventually(timeout: 10) { !ShellHarness.isLoading(window) }
        ShellHarness.capture(window, named: "systems-page-\(appearance)", in: self)
        let page = ShellHarness.texts(in: window)
        XCTAssertTrue(page.contains { $0.text.contains(name) }, "the page is about \(name)")
        XCTAssertTrue(ShellHarness.problems(in: page).isEmpty, "system page: \(ShellHarness.problems(in: page))")
        try XCTContext.runActivity(named: "audit system page \(appearance)") { _ in try ReaderHarness.audit(app) }

        try app.safeShortcut("l", [.control, .command])
        XCTAssertTrue(
            ShellHarness.eventually(timeout: 10) { TodayScreen.menuState(app, "View").contains { $0.hasPrefix("Hide") && $0.contains("List") } },
            "⌃⌘L shows the list beside the page (View offers Hide … List): \(TodayScreen.menuState(app, "View"))"
        )
        ShellHarness.capture(window, named: "systems-page-list-\(appearance)", in: self)
        try app.safeShortcut("l", [.control, .command])

        try app.safeKey(.escape, [])
        XCTAssertTrue(ShellHarness.eventually { card.exists && card.isHittable }, "Esc comes back to the cards")
        XCTAssertTrue(ShellHarness.eventually { sidebar.exists && sidebar.isHittable }, "and the sidebar comes back")
    }
}

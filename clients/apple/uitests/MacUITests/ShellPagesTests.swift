import XCTest

/// The pages behind the sidebar, one flow each (design/plans/ui-tests-audit.md rows 13, 22, 23, 25-28, 40, 42), written
/// by uit-03. Each flow opens its page the way a person does (the sidebar row, a card, a lens), keeps a screenshot in
/// light and dark, checks that what a person reads has no blank, raw key or leaked error, and runs the accessibility
/// audit. Runs under `make ui SUITE=ShellPagesTests`.
final class ShellPagesTests: XCTestCase {
    override func setUp() {
        // A walk with accessibility audits takes minutes on a busy Mac; the per-test hang deadline is the Makefile's
        // maximum (UI_TEST_MAX, 10 min), not the 5-minute default, which these walks passed without hanging (uit-03 run).
        executionTimeAllowance = 600
        continueAfterFailure = false
    }

    private static let telltale = "r_9776797959db"

    // MARK: Folder page (row 13)

    @MainActor func testFolderPageLight() throws { try folderPage(appearance: "light") }
    @MainActor func testFolderPageDark() throws { try folderPage(appearance: "dark") }

    /// A folder page opened from a link shows the folder's documents; Go › Enclosing Folder (⌘↑) goes up to the
    /// repository's own folder page.
    @MainActor private func folderPage(appearance: String) throws {
        let app = try ShellHarness.launch(repo: nil, appearance: appearance, extra: ["-PlumbOpenRoute", "plumb://repo/\(Self.telltale)/folder/docs"])
        let window = app.windows.firstMatch
        XCTAssertTrue(ShellHarness.eventually { Self.page(window).contains { $0.text.contains("docs") } }, "the page is about the docs folder: \(Self.page(window).map(\.text).prefix(20))")
        let docs = try check(window, "folder-docs-\(appearance)")
        try XCTContext.runActivity(named: "audit folder page \(appearance)") { _ in try ReaderHarness.audit(app) }
        try ShellHarness.front(app)
        try app.safeKey(.upArrow, .command)
        XCTAssertTrue(ShellHarness.eventually { Self.page(window).map(\.text) != docs.map(\.text) }, "⌘↑ goes up to the repository's folder page")
        _ = try check(window, "folder-root-\(appearance)")
    }

    // MARK: Findings lenses and the AI panel (rows 22, 23)

    @MainActor func testFindingsLensesLight() throws { try findingsLenses(appearance: "light") }
    @MainActor func testFindingsLensesDark() throws { try findingsLenses(appearance: "dark") }

    /// The Things to check page names its lenses in words (All, Safe to archive, the conflicts and assistant-file lenses,
    /// Quiet start); each one, chosen, shows its findings or a sentence saying there are none.
    @MainActor private func findingsLenses(appearance: String) throws {
        let app = try ShellHarness.launch(appearance: appearance)
        let window = app.windows.firstMatch
        try openSidebarRow(app, ["Things to check", "Findings"])
        let lenses = try categoryBar(window)
        let names = lenses.map { $0.label.components(separatedBy: ",").first ?? $0.label }
        XCTAssertGreaterThanOrEqual(lenses.count, 5, "the page offers its five lenses: \(names)")
        for expected in ["All", "Safe to archive", "Quiet start"] {
            XCTAssertTrue(names.contains(expected), "a lens is called “\(expected)”: \(names)")
        }
        try XCTContext.runActivity(named: "audit findings \(appearance)") { _ in try ReaderHarness.audit(app) }
        for (index, lens) in lenses.enumerated() {
            try lens.safeClick(in: app)
            XCTAssertTrue(ShellHarness.eventually(timeout: 10) { lens.isSelected }, "a click on \(names[index]) chooses it")
            _ = try check(window, "findings-lens-\(index + 1)-\(Self.slug(names[index]))-\(appearance)")
        }
    }

    /// A finding chosen in the list shows its card on the right; with on-device AI on, the card carries Plumb's reading of
    /// it (the AI panel, m89). Either way the card reads as words, and the panel never shows an error.
    @MainActor func testFindingCardAndAIPanel() throws {
        let app = try ShellHarness.launch()
        let window = app.windows.firstMatch
        try openSidebarRow(app, ["Things to check", "Findings"])
        let sidebar = ShellHarness.sidebar(app)
        let rows = window.descendants(matching: .any).matching(NSPredicate(format: "elementType == %d OR elementType == %d",
                                                                             XCUIElement.ElementType.cell.rawValue, XCUIElement.ElementType.button.rawValue))
        // The first finding row: a cell beside the sidebar whose label is a sentence (the row's spoken text).
        var first: XCUIElement?
        ShellHarness.eventually {
            first = rows.allElementsBoundByIndex.first {
                $0.frame.minX > sidebar.frame.maxX && $0.label.count > 25 && !$0.label.hasPrefix("All,") && $0.isHittable
            }
            return first != nil
        }
        let row = try XCTUnwrap(first, "the page lists findings")
        let before = Self.page(window).map(\.text)
        try row.safeClick(in: app)
        XCTAssertTrue(ShellHarness.eventually { Self.page(window).map(\.text) != before }, "choosing \(row.label.prefix(60)) shows its card")
        // Give an on-device reading time to arrive.
        ShellHarness.eventually(timeout: 20) { !ShellHarness.isLoading(window) }
        let card = try check(window, "findings-card-ai-light")
        ShellHarness.note(card.map(\.description).joined(separator: "\n"), named: "findings-card-ai-texts", in: self)
        try XCTContext.runActivity(named: "audit finding card") { _ in try ReaderHarness.audit(app) }
    }

    // MARK: Project areas map (row 25)

    @MainActor func testProjectAreasMapLight() throws { try projectAreasMap(appearance: "light") }
    @MainActor func testProjectAreasMapDark() throws { try projectAreasMap(appearance: "dark") }

    /// Project areas › Map draws the areas and a key that says, in words, what its two kinds of line mean.
    @MainActor private func projectAreasMap(appearance: String) throws {
        let app = try ShellHarness.launch(appearance: appearance)
        let window = app.windows.firstMatch
        try openSidebarRow(app, ["Project areas", "Systems"])
        let map = window.descendants(matching: .any).matching(NSPredicate(format: "label == %@ AND (elementType == %d OR elementType == %d)", "Map",
                                                                          XCUIElement.ElementType.button.rawValue, XCUIElement.ElementType.radioButton.rawValue)).firstMatch
        XCTAssertTrue(map.waitForExistence(timeout: ShellHarness.slow), "the page offers Map")
        try map.safeClick(in: app)
        let legend = window.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Key to the lines on the map")).firstMatch
        XCTAssertTrue(legend.waitForExistence(timeout: ShellHarness.slow), "the map has its key")
        let texts = try check(window, "systems-map-\(appearance)")
        for line in ["Documents link to each other", "Code uses other code"] {
            XCTAssertTrue(texts.contains { $0.text.contains(line) }, "the key says “\(line)”")
        }
        try XCTContext.runActivity(named: "audit map \(appearance)") { _ in try ReaderHarness.audit(app) }
    }

    // MARK: Decisions and ideas (rows 26, 27)

    @MainActor func testDecisionPageLight() throws { try decisionPage(appearance: "light") }
    @MainActor func testDecisionPageDark() throws { try decisionPage(appearance: "dark") }

    /// A decision's card opens its page, which says what Plumb watches for it (m89 decision watches); Esc comes back.
    @MainActor private func decisionPage(appearance: String) throws {
        let app = try ShellHarness.launch(appearance: appearance)
        let window = app.windows.firstMatch
        try openSidebarRow(app, ["Decisions"])
        _ = try check(window, "decisions-\(appearance)")
        let page = try drill(app, card: "decisions.card", name: "decision-page-\(appearance)")
        XCTAssertTrue(page.contains { $0.text.localizedCaseInsensitiveContains("watch") }, "the decision's page says what Plumb watches for it")
        try XCTContext.runActivity(named: "audit decision page \(appearance)") { _ in try ReaderHarness.audit(app) }
        try back(app, to: "decisions.card")
    }

    @MainActor func testIdeaPageLight() throws { try ideaPage(appearance: "light") }
    @MainActor func testIdeaPageDark() throws { try ideaPage(appearance: "dark") }

    /// An idea's card opens its page, which dates the idea in words ("Written down in …" or "First seen in …", m89).
    @MainActor private func ideaPage(appearance: String) throws {
        let app = try ShellHarness.launch(appearance: appearance)
        let window = app.windows.firstMatch
        try openSidebarRow(app, ["Ideas"])
        _ = try check(window, "ideas-\(appearance)")
        let page = try drill(app, card: "ideas.card", name: "idea-page-\(appearance)")
        XCTAssertTrue(
            page.contains { $0.text.contains("Written down in") || $0.text.contains("First seen in") },
            "the idea's page says when it was written down or first seen"
        )
        try XCTContext.runActivity(named: "audit idea page \(appearance)") { _ in try ReaderHarness.audit(app) }
        try back(app, to: "ideas.card")
    }

    // MARK: Recent changes (row 28)

    @MainActor func testRecentChangesLight() throws { try recentChanges(appearance: "light") }
    @MainActor func testRecentChangesDark() throws { try recentChanges(appearance: "dark") }

    /// Recent changes lists the project's changes; choosing one shows it, and with on-device AI on, "What changed and
    /// why" (m89-15). The screenshot is kept for a person to read; the page shows no error either way.
    @MainActor private func recentChanges(appearance: String) throws {
        let app = try ShellHarness.launch(appearance: appearance)
        let window = app.windows.firstMatch
        try openSidebarRow(app, ["Recent changes", "Timeline"])
        let list = try check(window, "recent-changes-\(appearance)")
        try XCTContext.runActivity(named: "audit recent changes \(appearance)") { _ in try ReaderHarness.audit(app) }
        let sidebar = ShellHarness.sidebar(app)
        let rows = window.descendants(matching: .any).matching(NSPredicate(format: "elementType == %d OR elementType == %d",
                                                                             XCUIElement.ElementType.cell.rawValue, XCUIElement.ElementType.button.rawValue))
        let change = rows.allElementsBoundByIndex.first { $0.frame.minX > sidebar.frame.maxX && $0.label.count > 20 && $0.isHittable }
        guard let change else {
            XCTFail("Recent changes lists no change a person can choose: \(list.map(\.text).prefix(20))")
            return
        }
        try change.safeClick(in: app)
        ShellHarness.eventually(timeout: 20) { !ShellHarness.isLoading(window) }
        let chosen = try check(window, "recent-change-chosen-\(appearance)")
        let explained = chosen.contains { $0.text == "What changed and why" }
        ShellHarness.note("“What changed and why” shown: \(explained)\n" + chosen.map(\.description).joined(separator: "\n"), named: "recent-change-texts-\(appearance)", in: self)
    }

    // MARK: Indexing (row 42)

    /// While Plumb reads a repository, the sidebar says so in words: what it is doing and how far it got ("Reading files,
    /// 24 of 28 files"), never only a bar or a spinner.
    @MainActor func testIndexingSaysWhatItIsDoing() throws {
        let app = try ShellHarness.launch()
        let window = app.windows.firstMatch
        let sidebar = ShellHarness.sidebar(app)
        let footer = { ShellHarness.texts(in: window).filter { $0.frame.minX < sidebar.frame.maxX && $0.frame.minY > sidebar.frame.midY } }
        XCTAssertTrue(
            ShellHarness.eventually { footer().contains { $0.text.range(of: #"\d+ of \d+"#, options: .regularExpression) != nil } },
            "the sidebar says how far the reading got (“N of M”): \(footer().map(\.text))"
        )
        let texts = footer()
        XCTAssertTrue(texts.contains { ["Reading", "Checking", "Read ", "Find"].contains(where: $0.text.hasPrefix) }, "the sidebar says what Plumb is doing: \(texts.map(\.text))")
        XCTAssertTrue(ShellHarness.problems(in: texts).isEmpty, "indexing: \(ShellHarness.problems(in: texts))")
        ShellHarness.capture(window, named: "indexing-light", in: self)
        ShellHarness.note(texts.map(\.description).joined(separator: "\n"), named: "indexing-texts", in: self)
    }

    // MARK: Window restoration (row 40)

    /// Quit with a page open; open Plumb again: the window comes back on the same page (macOS state restoration, as in
    /// Finder and Mail). Uses the Debug app's own saved state only.
    @MainActor func testWindowComesBackAfterQuit() throws {
        let first = try UITestApp.make(arguments: ["-PlumbFixedClock", TodayFixtures.asOf], restoresState: true)
        UITestApp.launch(first)
        XCTAssertTrue(ShellHarness.sidebar(first).waitForExistence(timeout: ShellHarness.slow), "the sidebar is on screen")
        try openSidebarRow(first, ["Decisions"])
        let selected = { (app: XCUIApplication) -> String in
            let cell = ShellHarness.sidebar(app).cells.matching(NSPredicate(format: "isSelected == true")).firstMatch
            return cell.exists ? (cell.label.isEmpty ? cell.staticTexts.firstMatch.label : cell.label) : ""
        }
        XCTAssertTrue(ShellHarness.eventually { selected(first).hasPrefix("Decisions") }, "Decisions is chosen")
        try ReaderHarness.choose(first, "Plumb", "Quit Plumb")
        XCTAssertTrue(first.wait(for: .notRunning, timeout: ShellHarness.slow), "Plumb › Quit Plumb quits")

        let again = try UITestApp.make(arguments: ["-PlumbFixedClock", TodayFixtures.asOf], restoresState: true)
        UITestApp.launch(again)
        XCTAssertTrue(ShellHarness.sidebar(again).waitForExistence(timeout: ShellHarness.slow), "the window comes back")
        ShellHarness.capture(again.windows.firstMatch, named: "restored-window-light", in: self)
        XCTAssertTrue(ShellHarness.eventually { selected(again).hasPrefix("Decisions") }, "the window comes back on Decisions: now \(selected(again))")
    }

    // MARK: Helpers

    /// Clicks the sidebar row whose name starts with one of `names` (plain and developer wording).
    @MainActor private func openSidebarRow(_ app: XCUIApplication, _ names: [String]) throws {
        let sidebar = ShellHarness.sidebar(app)
        let predicate = NSCompoundPredicate(orPredicateWithSubpredicates: names.map { NSPredicate(format: "label BEGINSWITH[c] %@", $0) })
        // A sidebar cell has no label of its own: its name is the text inside it (uit-03, first run).
        let row = sidebar.cells.containing(predicate).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: ShellHarness.slow), "the sidebar has \(names[0])")
        try ShellHarness.front(app)
        try row.safeClick(in: app)
        ShellHarness.eventually { !ShellHarness.isLoading(app.windows.firstMatch) }
    }

    /// The capsules of the page's category bar ("Categories"), in order.
    @MainActor private func categoryBar(_ window: XCUIElement) throws -> [XCUIElement] {
        let bar = window.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Categories")).firstMatch
        XCTAssertTrue(bar.waitForExistence(timeout: ShellHarness.slow), "the page has its lenses")
        return bar.buttons.allElementsBoundByIndex
    }

    /// The texts of the page beside the sidebar.
    @MainActor private static func page(_ window: XCUIElement) -> [ShellHarness.Text] {
        let sidebar = window.outlines.firstMatch
        let left = sidebar.exists && sidebar.isHittable ? sidebar.frame.maxX : window.frame.minX
        return ShellHarness.texts(in: window).filter { $0.frame.minX >= left - 1 && $0.frame.minY >= window.frame.minY + 52 && $0.frame.width > 0 }
    }

    /// Waits for the page to settle, keeps a screenshot and checks what a person reads. Returns the texts.
    @MainActor @discardableResult private func check(_ window: XCUIElement, _ name: String) throws -> [ShellHarness.Text] {
        let settled = ShellHarness.eventually { !ShellHarness.isLoading(window) }
        ShellHarness.capture(window, named: name, in: self)
        XCTAssertTrue(settled, "\(name): still loading after \(Int(ShellHarness.slow)) s")
        let texts = Self.page(window)
        XCTAssertFalse(texts.isEmpty, "\(name): the page is blank")
        let problems = ShellHarness.problems(in: texts)
        if !problems.isEmpty {
            ShellHarness.note(texts.map(\.description).joined(separator: "\n"), named: "\(name)-texts", in: self)
        }
        XCTAssertTrue(problems.isEmpty, "\(name): \(problems.joined(separator: " | "))")
        return texts
    }

    /// Clicks the first card with `card` as its identifier and checks the page it opens.
    @MainActor private func drill(_ app: XCUIApplication, card id: String, name: String) throws -> [ShellHarness.Text] {
        let window = app.windows.firstMatch
        let card = window.descendants(matching: .any).matching(identifier: id).firstMatch
        XCTAssertTrue(card.waitForExistence(timeout: ShellHarness.slow), "the page shows its cards (\(id))")
        let title = card.label.components(separatedBy: CharacterSet(charactersIn: ".,")).first ?? card.label
        try card.safeClick(in: app)
        XCTAssertTrue(ShellHarness.eventually { !card.exists || !card.isHittable }, "a click on \(title) opens its page")
        let texts = try check(window, name)
        XCTAssertTrue(texts.contains { $0.text.contains(title.prefix(30)) }, "the page is about \(title)")
        return texts
    }

    /// Esc leaves a drilled-in page: the cards come back.
    @MainActor private func back(_ app: XCUIApplication, to id: String) throws {
        try ShellHarness.front(app)
        try app.safeKey(.escape, [])
        let card = app.windows.firstMatch.descendants(matching: .any).matching(identifier: id).firstMatch
        XCTAssertTrue(ShellHarness.eventually { card.exists && card.isHittable }, "Esc comes back to the cards")
    }

    private static func slug(_ name: String) -> String {
        name.lowercased().map { $0.isLetter || $0.isNumber ? $0 : "-" }.reduce(into: "") { $0.append($1) }
            .replacingOccurrences(of: "--", with: "-").trimmingCharacters(in: CharacterSet(charactersIn: "-"))
    }
}

import XCTest

/// Settings › Repositories (b2-31b "Owed" and "How to verify"; audit row 36): File > Manage Repositories… opens the
/// pane on the window's repository; the name field reverts on Esc and saves on Return; + opens the folder picker;
/// Remove… shows the real alert (its title and message, Cancel as the default button: Return cancels). Against the
/// demo daemon only. The rename is put back at the end so later tests see the fixture names.
final class SettingsRepositoriesTests: XCTestCase {
    override func setUp() {
        // A walk with accessibility audits takes minutes on a busy Mac; the per-test hang deadline is the Makefile's
        // maximum (UI_TEST_MAX, 10 min), not the 5-minute default, which these walks passed without hanging (uit-03 run).
        executionTimeAllowance = 600
        continueAfterFailure = false
    }

    private var repo: (id: String, name: String)? {
        let id = ShellHarness.richestRepo
        return TodayFixtures.repos.first { $0.id == id }.map { ($0.id, $0.name) }
    }

    @MainActor private func openPane(_ app: XCUIApplication) throws -> XCUIElement {
        try ShellHarness.front(app)
        try ReaderHarness.choose(app, "File", "Manage Repositories…")
        let pane = app.windows["Repositories"]
        XCTAssertTrue(pane.waitForExistence(timeout: ShellHarness.slow), "File > Manage Repositories… opens Settings › Repositories")
        return pane
    }

    @MainActor func testManageRepositoriesOpensOnTheWindowsRepository() throws {
        let repo = try XCTUnwrap(repo)
        let app = try ShellHarness.launch(repo: repo.id)
        let pane = try openPane(app)
        // The selected row is a list cell; its words are on the combined element inside it (uit-02: lookup, first run).
        let selected = pane.cells.matching(NSPredicate(format: "isSelected == true")).firstMatch
        XCTAssertTrue(
            ShellHarness.eventually { selected.exists && ShellHarness.texts(in: selected).contains { $0.text.contains(repo.name) } },
            "the list selects \(repo.name), the window's repository: selected \(ShellHarness.texts(in: selected))"
        )
        ShellHarness.capture(pane, named: "settings-repositories-selected", in: self)
        try ReaderHarness.audit(app)
    }

    @MainActor func testRenameRevertsOnEscAndSavesOnReturn() throws {
        let repo = try XCTUnwrap(repo)
        let app = try ShellHarness.launch(repo: repo.id)
        let pane = try openPane(app)
        // The Name field by either name it holds during the test: a query on the old name alone loses the field once the
        // rename is saved, and then the put-back (and the teardown) could not find it (uit-03, 2026-11-28 run).
        let field = pane.textFields.matching(NSPredicate(format: "value IN %@ OR placeholderValue == %@", [repo.name, "Renamed in a test"], repo.name)).firstMatch
        XCTAssertTrue(field.waitForExistence(timeout: ShellHarness.slow), "the Name field shows \(repo.name)")
        try field.safeClick(in: app)
        try app.safeKey("a", .command)
        try field.safeType("Renamed in a test", in: app)
        try app.safeKey(.escape, [])
        XCTAssertTrue(ShellHarness.eventually { (field.value as? String) == repo.name || (field.value as? String) == "" }, "Esc puts the name back")
        // The rows' words are read the way a person sees them: label, title or value (uit-02: lookup, first run).
        func listed(_ name: String) -> Bool { ShellHarness.texts(in: pane).contains { $0.text.contains(name) && $0.type != .textField } }
        XCTAssertFalse(listed("Renamed in a test"), "Esc saved nothing")
        // Whatever happens below, the demo daemon keeps the repository's own name for the tests after this one.
        addTeardownBlock { @MainActor in
            guard app.state == .runningForeground, field.exists, (field.value as? String) != repo.name else { return }
            try? field.safeClick(in: app)
            try? app.safeKey("a", .command)
            try? field.safeType("\(repo.name)\r", in: app)
        }

        try field.safeClick(in: app)
        try app.safeKey("a", .command)
        try field.safeType("Renamed in a test\r", in: app)
        XCTAssertTrue(ShellHarness.eventually { listed("Renamed in a test") }, "Return saves the new name and the list shows it")
        ShellHarness.capture(pane, named: "settings-repositories-renamed", in: self)
        // Put it back.
        try field.safeClick(in: app)
        try app.safeKey("a", .command)
        try field.safeType("\(repo.name)\r", in: app)
        XCTAssertTrue(ShellHarness.eventually { !listed("Renamed in a test") && listed(repo.name) }, "the name is put back")
    }

    @MainActor func testAddOpensTheFolderPicker() throws {
        let app = try ShellHarness.launch()
        let pane = try openPane(app)
        let add = pane.buttons["Add Repository…"].firstMatch
        XCTAssertTrue(add.waitForExistence(timeout: ShellHarness.slow), "+ (Add Repository…) is under the list")
        try add.safeClick(in: app)
        XCTAssertTrue(ShellHarness.eventually { app.sheets.count + app.dialogs.count > 0 }, "+ opens the folder picker")
        ShellHarness.capture(app.windows.firstMatch, named: "settings-repositories-add-picker", in: self)
        try app.safeKey(.escape, [])
        XCTAssertTrue(ShellHarness.eventually { app.sheets.count + app.dialogs.count == 0 }, "Esc closes the picker")
    }

    @MainActor func testRemoveShowsTheRealAlertAndReturnCancels() throws {
        let repo = try XCTUnwrap(repo)
        let app = try ShellHarness.launch(repo: repo.id)
        let pane = try openPane(app)
        let remove = pane.buttons["Remove…"].firstMatch
        XCTAssertTrue(remove.waitForExistence(timeout: ShellHarness.slow), "Remove… is offered")
        try remove.safeClick(in: app)
        XCTAssertTrue(ShellHarness.eventually { app.sheets.count + app.dialogs.count > 0 }, "Remove… asks first")
        let box = app.sheets.count > 0 ? app.sheets.firstMatch : app.dialogs.firstMatch
        ShellHarness.capture(box, named: "settings-repositories-remove-alert", in: self)
        let texts = ShellHarness.texts(in: box).map(\.text)
        XCTAssertTrue(texts.contains("Remove “\(repo.name)” from Plumb?"), "alert title: \(texts)")
        XCTAssertTrue(
            texts.contains("Plumb stops watching it and deletes its index and cache. The folder and its files are not touched. Your judgments are kept."),
            "alert message: \(texts)"
        )
        XCTAssertTrue(box.buttons["Remove"].exists, "the destructive Remove button")
        XCTAssertTrue(box.buttons["Cancel"].exists, "Cancel")
        // Cancel is the default button: Return closes the alert and removes nothing.
        try app.safeKey(.return, [])
        XCTAssertTrue(ShellHarness.eventually { app.sheets.count + app.dialogs.count == 0 }, "Return closes the alert")
        // Read the way a person sees the list: label, title or value (uit-02: lookup, first run).
        XCTAssertTrue(
            ShellHarness.eventually(timeout: 10) { ShellHarness.texts(in: pane).contains { $0.text.contains(repo.name) } },
            "Return was Cancel: \(repo.name) is still listed: \(ShellHarness.texts(in: pane).map(\.text).prefix(30))"
        )
    }
}

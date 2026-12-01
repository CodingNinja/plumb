import XCTest

/// One prominent action per screen (APP_DESIGN 5.12): counts the elements with the `ds.prominent` identifier in the whole
/// window, toolbar and content, in every Reader state; a sheet counts as its own screen.
final class DesignGateTests: XCTestCase {
    override func setUp() {
        continueAfterFailure = false
    }

    @MainActor private func assertOneProminent(_ window: XCUIElement, _ state: String, file: StaticString = #filePath, line: UInt = #line) {
        let sheets = window.sheets
        let inSheets = (0 ..< sheets.count).reduce(0) { $0 + ReaderHarness.prominentCount(in: sheets.element(boundBy: $1)) }
        let inWindow = ReaderHarness.prominentCount(in: window) - inSheets
        XCTAssertEqual(inWindow, 1, "\(state): \(inWindow) ds.prominent elements in the window outside sheets", file: file, line: line)
    }

    @MainActor func testEveryReaderStateHasExactlyOneProminentAction() throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        assertOneProminent(window, "rendered")
        for (chord, name) in [("2", "source"), ("3", "changes"), ("1", "rendered again")] {
            try app.safeKey(chord, [.option, .command])
            assertOneProminent(window, name)
        }
        for tab in ReaderHarness.inspectorTabs {
            try ReaderHarness.inspectorTab(window, tab).safeClick(in: app)
            assertOneProminent(window, "inspector \(tab)")
        }
        try ReaderHarness.choose(app, "Document", "Show Implementation")
        assertOneProminent(window, "thread")
        try ReaderHarness.choose(app, "Document", "Show Implementation")
        try ReaderHarness.choose(app, "View", "Claims Lens")
        assertOneProminent(window, "claims lens")
    }

    @MainActor func testVerifySheetCountsAsItsOwnScreen() throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        let sheet = try ReaderHarness.openVerifySheet(app, window: window)
        XCTAssertEqual(ReaderHarness.prominentCount(in: sheet), 1, "the Verify sheet must have exactly one prominent action")
        assertOneProminent(window, "window behind the Verify sheet")
    }

    @MainActor func testEmptyDocumentHasExactlyOneProminentAction() throws {
        let app = try ReaderHarness.launch(doc: "d_5ba1f5eaf883")
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.radioGroups["reader.mode"].waitForExistence(timeout: ReaderHarness.slow))
        assertOneProminent(window, "empty file")
    }
}

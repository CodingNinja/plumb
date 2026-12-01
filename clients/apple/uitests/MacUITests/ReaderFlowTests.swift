import XCTest

/// The Reader's everyday flows against the demo daemon (APP_DESIGN 4.5.9, 15.1): reading modes, the Claims lens,
/// margin pins and the evidence card, text size, the Thread. Digit and arrow chords are typed; letter chords go through
/// their menu items (see `ReaderHarness.choose`).
final class ReaderFlowTests: XCTestCase {
    override func setUp() {
        continueAfterFailure = false
    }

    @MainActor func testReadingModesFollowTheirChords() throws {
        let app = try ReaderHarness.launch()
        let window = ReaderHarness.readerWindow(app)
        XCTAssertEqual(ReaderHarness.selectedMode(in: window), "Rendered")
        try app.safeKey("2", [.option, .command])
        XCTAssertTrue(window.radioGroups["reader.mode"].radioButtons["Source"].waitForExistence(timeout: ReaderHarness.slow))
        XCTAssertEqual(ReaderHarness.selectedMode(in: window), "Source")
        try app.safeKey("3", [.option, .command])
        XCTAssertEqual(ReaderHarness.selectedMode(in: window), "Changes since verified")
        try app.safeKey("1", [.option, .command])
        XCTAssertEqual(ReaderHarness.selectedMode(in: window), "Rendered")
    }

    @MainActor func testClaimsLensAndMarginPinsOpenAnEvidenceCard() throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        try ReaderHarness.choose(app, "View", "Claims Lens")
        ReaderHarness.capture(window, named: "flow-claims-lens", in: self)
        try ReaderHarness.openFirstEvidenceCard(app, window: window, lensIsOn: true)
        let card = ReaderHarness.labelled("Record as refuted", in: window).firstMatch
        XCTAssertTrue(card.waitForExistence(timeout: ReaderHarness.slow), "no evidence card opened under the claim")
        ReaderHarness.capture(window, named: "flow-evidence-card", in: self)
    }

    @MainActor func testTextSizeGrowsShrinksAndResets() throws {
        let app = try ReaderHarness.launch()
        let window = ReaderHarness.readerWindow(app)
        let text = window.textViews.firstMatch
        XCTAssertTrue(text.waitForExistence(timeout: ReaderHarness.slow))
        // Pages arrive and lay out after the first paint, and the height is an estimate until they have: the base is
        // measured once two reads a second apart agree.
        func settledHeight() -> CGFloat {
            var last = text.frame.height
            for _ in 0 ..< 20 {
                _ = XCTWaiter().wait(for: [XCTestExpectation(description: "settle")], timeout: 1)
                let now = text.frame.height
                if now == last { return now }
                last = now
            }
            return last
        }
        let base = settledHeight()
        // The text height is an estimate that settles while the layout catches up: each check waits for its condition.
        func height(_ title: String, _ holds: @escaping (CGFloat) -> Bool, _ message: String) throws {
            try ReaderHarness.choose(app, "View", title)
            let done = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in holds(text.frame.height) }, object: nil)
            XCTAssertEqual(XCTWaiter().wait(for: [done], timeout: ReaderHarness.slow), .completed, "\(message): base \(base), now \(text.frame.height)")
        }
        // The reading column is measured in ems, so a larger size changes the height by line breaks as well as by size:
        // the height must differ from the base. It is not a reliable way back (the estimate depends on how much of the
        // text has been laid out), so the reset is checked through the menu: Actual Size is offered only off the default.
        func actualSizeIsOffered() throws -> Bool {
            try app.menuBars.menuBarItems["View"].safeClick(in: app)
            let offered = app.menuBars.menuItems["Actual Size"].isEnabled
            try app.safeKey(.escape, [], menuOpen: true)
            return offered
        }
        XCTAssertFalse(try actualSizeIsOffered(), "Actual Size is not offered at the default size")
        try height("Zoom In", { abs($0 - base) > 1 }, "Zoom In changes the text layout")
        XCTAssertTrue(try actualSizeIsOffered(), "Actual Size is offered after Zoom In")
        try ReaderHarness.choose(app, "View", "Actual Size")
        XCTAssertFalse(try actualSizeIsOffered(), "Actual Size resets the size")
        try height("Zoom Out", { abs($0 - base) > 1 }, "Zoom Out changes the text layout")
        XCTAssertTrue(try actualSizeIsOffered(), "Actual Size is offered after Zoom Out")
        try ReaderHarness.choose(app, "View", "Actual Size")
    }

    @MainActor func testThreadOpensAndClosesWithShowImplementation() throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        let before = window.scrollViews.count
        try ReaderHarness.choose(app, "Document", "Show Implementation")
        let opened = expectation(for: NSPredicate(format: "count > %d", before), evaluatedWith: window.scrollViews)
        wait(for: [opened], timeout: ReaderHarness.slow)
        ReaderHarness.capture(window, named: "flow-thread", in: self)
        try ReaderHarness.choose(app, "Document", "Show Implementation")
        let closed = expectation(for: NSPredicate(format: "count == %d", before), evaluatedWith: window.scrollViews)
        wait(for: [closed], timeout: ReaderHarness.slow)
    }
}

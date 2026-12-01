import XCTest

/// Accessibility of Today (APP_DESIGN 5.12, 15.1): the system audit on each surface and the design gate that Today has
/// no prominent action (the `ds.prominent` identifier, DS.prominentIdentifier). Rewritten by uit-02 for the Briefing
/// (qa-14 deleted the NEEDS YOU list this suite was written for). The Briefing with cards and a card's stage are
/// audited in light and dark by TodayBriefingTests; this suite adds the empty Briefing, the sidebar and the menu bar
/// panel. The audit is ReaderHarness.audit: framework-owned issues ignored, the known backlog an expected failure.
@MainActor
final class TodayAudit: XCTestCase {
    private var busiest: TodayFixtures.Repo { TodayFixtures.repos.max { $0.needsYou < $1.needsYou }! }

    override func setUp() async throws {
        continueAfterFailure = false
    }

    /// A repository with nothing waiting: the Briefing goes straight to its ending ("That's everything for today.").
    func testAuditOfTheEmptyBriefing() throws {
        let repo = try XCTUnwrap(
            TodayFixtures.repos.first { $0.needsYou == 0 && $0.heldCount == 0 }, "the demo has a repository with nothing waiting"
        )
        let app = try TodayScreen.open(repo: repo)
        let ending = TodayScreen.element(app, "today.ending")
        XCTAssertTrue(ending.waitForExistence(timeout: 30), "Today of \(repo.name) shows the ending")
        XCTAssertEqual(TodayScreen.cards(app).count, 0, "no card when nothing waits")
        ShellHarness.capture(app.windows.firstMatch, named: "today-empty-light", in: self)
        let texts = ShellHarness.texts(in: app.windows.firstMatch)
        XCTAssertTrue(ShellHarness.problems(in: texts).isEmpty, "empty Briefing: \(ShellHarness.problems(in: texts))")
        try ReaderHarness.audit(app)
    }

    func testAuditOfTheSidebar() throws {
        let app = try TodayScreen.open(repo: busiest)
        XCTAssertTrue(TodayScreen.sidebar(app).waitForExistence(timeout: 30))
        try ReaderHarness.audit(app)
    }

    /// The menu bar panel, in the window `-PlumbOpenMenuBarPanel YES` opens (the status item cannot be clicked
    /// reliably: testMenuBarExtra). The audit covers the whole app, so the main window's known issues show too.
    func testAuditOfTheMenuBarPanel() throws {
        let app = try TodayScreen.openMenuBarPanel()
        try ReaderHarness.audit(app)
    }

    /// Today has no prominent action: nothing on the Briefing or on a card's stage carries the `ds.prominent` identifier.
    func testDesignGate() throws {
        let app = try TodayScreen.open(repo: busiest)
        XCTAssertTrue(TodayScreen.cards(app).firstMatch.waitForExistence(timeout: 30))
        let prominent = app.descendants(matching: .any).matching(identifier: "ds.prominent")
        XCTAssertEqual(prominent.count, 0, "the Briefing has no element with the ds.prominent identifier")
        try TodayScreen.openFirstCardByKeyboard(app)
        XCTAssertEqual(prominent.count, 0, "a card's stage has no element with the ds.prominent identifier")
    }
}

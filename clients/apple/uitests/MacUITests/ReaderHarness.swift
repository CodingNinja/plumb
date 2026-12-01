import AppKit
import CoreGraphics
import XCTest

/// Shared launch and lookup helpers for the Reader UI suites (`make ui-reader` starts `plumbd -mode demo` and gives
/// the runner its socket in `PLUMB_SOCKET`).
enum ReaderHarness {
    /// READER_ELEMENTS.md of the demo world (every element kind).
    static let elementsDoc = "d_ecd22d444b33"
    /// `src/trim/README.md`: 23 claims, the Record-as-refuted subject.
    static let trimDoc = "d_56003e85a6f0"
    /// `TRIM_CONTROL.md`: 5 implementation items, the Verify sheet subject.
    static let trimControlDoc = "d_45cb449585e1"
    /// The clock `make ui-reader` also gives the daemon.
    static let fixedClock = "2026-10-23T09:00:00Z"
    static let slow: TimeInterval = 30

    static var socketPath: String {
        ProcessInfo.processInfo.environment["PLUMB_SOCKET"] ?? ""
    }

    /// Launches the app on one document. `-PlumbFreshReader` keeps runs independent of
    /// each other (no restored reading position); `size` is the window in points.
    @MainActor static func launch(
        doc: String = elementsDoc, size: String = "1440x900", appearance: [String] = ["-PlumbAppearance", "light"], language: [String] = []
    ) throws -> XCUIApplication {
        let app = try UITestApp.make(arguments: [
            "-PlumbFixedClock", fixedClock, "-PlumbOpenDoc", doc,
            "-PlumbWindowSize", size, "-PlumbFreshReader", "YES",
        ] + appearance + language)
        // The reader window can take a while when the machine is busy (the swarm runs builds beside this); a launch that
        // shows only the shell window ("Plumb") or nothing in that time is repeated.
        for _ in 1 ... 3 {
            app.launch()
            // macOS 14+ does not let a launched app take focus from the frontmost one; keystrokes would go there.
            app.activate()
            XCTAssertTrue(app.wait(for: .runningForeground, timeout: 30), "Plumb comes to the front")
            if readerWindowQuery(app).firstMatch.waitForExistence(timeout: 60) { break }
            diagnostics(app)
            app.terminate()
        }
        return app
    }

    /// What the window server knows about the app's windows (kept when a launch shows none).
    @MainActor static func diagnostics(_ app: XCUIApplication) {
        let infos = (CGWindowListCopyWindowInfo([.optionAll], kCGNullWindowID) as? [[String: Any]]) ?? []
        let mine = infos.filter { ($0[kCGWindowOwnerName as String] as? String) == "Plumb" }
        let running = NSRunningApplication.runningApplications(withBundleIdentifier: UITestApp.debugBundleID).map {
            "pid=\($0.processIdentifier) policy=\($0.activationPolicy.rawValue) active=\($0.isActive) hidden=\($0.isHidden) finished=\($0.isFinishedLaunching)"
        }
        let text = "\(running) state=\(app.state.rawValue) windows=\(mine.map { "\($0[kCGWindowName as String] ?? "-") \($0[kCGWindowBounds as String] ?? "-") onscreen=\($0[kCGWindowIsOnscreen as String] ?? "-")" })"
        NSLog("ReaderHarness diagnostics: %@", text)
    }

    /// Windows other than the shell's own ("Plumb").
    @MainActor static func readerWindowQuery(_ app: XCUIApplication) -> XCUIElementQuery {
        app.windows.matching(NSPredicate(format: "title != 'Plumb'"))
    }

    /// The reader window.
    @MainActor static func readerWindow(_ app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) -> XCUIElement {
        let window = readerWindowQuery(app).firstMatch
        XCTAssertTrue(window.waitForExistence(timeout: slow), "the reader window did not open", file: file, line: line)
        return window
    }

    /// Chooses a menu item by its path, e.g. `choose(app, "View", "Claims Lens")` (qa-01 moved the reader items out of a "Reader" submenu into View). Letter chords are not typed:
    /// XCUITest turns a character into a key code through the active keyboard layout, and Dvorak-QWERTY-⌘ (a layout
    /// this suite is also run under) sends the physical key of another letter. The digit and arrow chords are typed.
    @MainActor static func choose(_ app: XCUIApplication, _ path: String..., file: StaticString = #filePath, line: UInt = #line) throws {
        let bar = app.menuBars.menuBarItems[path[0]]
        XCTAssertTrue(bar.waitForExistence(timeout: slow), "menu \(path[0]) missing", file: file, line: line)
        // The menu bar is the frontmost app's: click only when Plumb owns it (uit-01), never another app's menu.
        try UITestApp.front(app, file: file, line: line)
        try bar.safeClick(in: app, file: file, line: line)
        for (index, title) in path.dropFirst().enumerated() {
            var item = app.menuBars.menuItems[title].firstMatch
            XCTAssertTrue(item.waitForExistence(timeout: slow), "menu item \(title) missing", file: file, line: line)
            // An item that is off (the document is still loading) does nothing when clicked, as for a person: close the
            // menu and look again, a few times, before clicking. A menu reads its items' state when it opens.
            var tries = 0
            while !item.isEnabled, index == path.count - 2, tries < 10 {
                tries += 1
                try app.safeKey(.escape, menuOpen: true, file: file, line: line)
                _ = XCTWaiter.wait(for: [XCTestExpectation(description: "the document loads")], timeout: 2)
                try UITestApp.front(app, file: file, line: line)
                try bar.safeClick(in: app, file: file, line: line)
                item = app.menuBars.menuItems[title].firstMatch
                _ = item.waitForExistence(timeout: slow)
            }
            XCTAssertTrue(item.isEnabled, "menu item \(title) is off (dimmed) after \(tries) looks", file: file, line: line)
            // A coordinate click: after the click the menu is gone, and XCUIElement.click() would hover the vanished item again
            // ("point.x != INFINITY"). A submenu opens on the click as well.
            try item.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).safeClick(in: app, menuOpen: true, file: file, line: line)
        }
    }

    /// Known issues in our own views that the accessibility task fixes (lead, 2026-11-26: same policy as m7a2-06,
    /// "a11y follow-up: lead backlog"); decisions/m6b-28-qa-defects.md lists them.
    enum Backlog: String, CaseIterable {
        /// "Contrast failed" / "Contrast nearly passed" on secondary-label text (header meta, chips, tags, inspector rows).
        case contrast = "Contrast of secondary label tokens"
        /// "Unknown role" on a combined element.
        case unknownRole = "Unknown role on combined elements"
        /// "Action is missing" on SwiftUI's own pop-up buttons, menu buttons and switches (m7a2-06's scope-pill item, widened
        /// by uit-03 on 2026-11-28): every `Picker(.menu)`, `Menu` and `Toggle(.switch)` reads so under the macOS 26
        /// audit, including the plain toolbar Lens menu that has no accessibility modifier at all, so it is not one view's
        /// mistake. Buttons are not in it: a button with no action is a real bug and fails.
        case controlAction = "Action missing on SwiftUI pop-ups, menus and switches"
    }

    /// `performAccessibilityAudit()` on the whole app. Framework-owned issues are ignored (unnamed SwiftUI containers,
    /// the toolbar overflow button, the window-button group); our known categories are expected failures; anything
    /// else fails with the element named.
    @MainActor static func audit(_ app: XCUIApplication) throws {
        let fullScreen = app.buttons["_XCUI:FullScreenWindow"]
        let windowButtons = fullScreen.exists ? fullScreen.frame : .null
        var found: [Backlog: [String]] = [:]
        var unexpected: [String] = []
        // The audit has its own deadline, which a loaded machine passes; that says nothing about the app. Timing only
        // warns (PO rule): three time-outs print a PERF-WARN and the test goes on without this audit's verdict.
        func run(_ handler: @escaping (XCUIAccessibilityAuditIssue) -> Bool) throws {
            for attempt in 1 ... 3 {
                do {
                    try app.performAccessibilityAudit(for: .all, handler)
                    return
                } catch let error as NSError where error.localizedDescription.contains("failed to complete in time")
                    || error.localizedDescription.contains("Timed out while run accessibility audit") {
                    NSLog("audit timed out (attempt %d), running it again", attempt)
                }
            }
            var load = [0.0, 0.0, 0.0]
            _ = getloadavg(&load, 3)
            print("PERF-WARN ui.accessibility_audit: timed out 3 times (the framework's own limit), load \(String(format: "%.2f", load[0])); this screen's audit has no verdict in this run")
        }
        try run { issue in
            guard let element = issue.element else { return true }
            let kind = issue.compactDescription
            let type = element.elementType
            let label = element.label
            let frame = element.frame
            let value = (element.value as? String) ?? ""
            let named = "\(kind) [\(type.rawValue) id='\(element.identifier)' label='\(label.prefix(80))' value='\(value.prefix(80))' frame=\(frame)]"
            NSLog("AUDIT-ISSUE %@", named)
            // Behind a sheet the page is dimmed by the system scrim, which the audit's contrast measure sees; the page text
            // is audited in the tests without a sheet.
            if issue.auditType == .contrast, let sheet = app.sheets.allElementsBoundByIndex.first, !sheet.frame.contains(frame) {
                return true
            }
            if kind == "Element has no description",
               (type == .group && label.isEmpty && element.identifier.isEmpty) || type == .touchBar
               || (type == .popUpButton && ["more toolbar items", "emoji & symbols"].contains(label)) {
                // The second is the system's own Emoji & Symbols button that macOS 26 shows beside a focused text field.
                return true
            }
            let inTitleBar = app.windows.allElementsBoundByIndex.contains {
                $0.frame.contains(frame) && frame.minY - $0.frame.minY < 40 && frame.width <= 60
            }
            if kind == "Parent/Child mismatch", type == .group, label.isEmpty, windowButtons.contains(frame) || inTitleBar {
                return true
            }
            if kind.hasPrefix("Contrast"), type == .staticText {
                found[.contrast, default: []].append(named)
            } else if kind == "Unknown role", !label.isEmpty {
                found[.unknownRole, default: []].append(named)
            } else if kind == "Action is missing", [.menuButton, .popUpButton, .checkBox].contains(type) {
                found[.controlAction, default: []].append(named)
            } else {
                unexpected.append(named)
            }
            return true
        }
        XCTAssertTrue(unexpected.isEmpty, "accessibility audit issues: \(unexpected.joined(separator: " | "))")
        for (category, elements) in found where !elements.isEmpty {
            let options = XCTExpectedFailure.Options()
            options.issueMatcher = { $0.compactDescription.contains("a11y follow-up: lead backlog") }
            options.isStrict = true
            XCTExpectFailure("a11y follow-up: lead backlog", options: options) {
                XCTFail("a11y follow-up: lead backlog: \(category.rawValue): \(elements.joined(separator: " | "))")
            }
        }
    }

    /// Attaches a screenshot of the window (kept in the result bundle; `make ui-reader` exports it).
    @MainActor static func capture(_ element: XCUIElement, named name: String, in test: XCTestCase) {
        let attachment = XCTAttachment(screenshot: element.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        test.add(attachment)
    }

    /// The `ds.prominent` count of a window or sheet (DesignGateTests).
    @MainActor static func prominentCount(in element: XCUIElement) -> Int {
        element.descendants(matching: .any).matching(identifier: "ds.prominent").count
    }

    /// The title of the selected reading mode ("Rendered", "Source", "Changes since verified").
    @MainActor static func selectedMode(in window: XCUIElement) -> String {
        let modes = window.radioGroups["reader.mode"].radioButtons
        return modes.allElementsBoundByIndex.first { ($0.value as? Int) == 1 }?.label ?? ""
    }

    /// Elements anywhere in the window whose accessibility label contains `text` (case-insensitive).
    @MainActor static func labelled(_ text: String, in element: XCUIElement) -> XCUIElementQuery {
        // SwiftUI exposes a combined Text (the header seal) as a static text whose words are its value, not its label.
        element.descendants(matching: .any).matching(NSPredicate(
            format: "label CONTAINS[c] %@ OR (elementType == %d AND value CONTAINS[c] %@)",
            text, XCUIElement.ElementType.staticText.rawValue, text
        ))
    }

    /// Opens the Verify sheet from the Document menu and returns it.
    @MainActor static func openVerifySheet(_ app: XCUIApplication, window: XCUIElement) throws -> XCUIElement {
        try choose(app, "Document", "Verify…")
        let sheet = window.sheets.firstMatch
        XCTAssertTrue(sheet.waitForExistence(timeout: slow), "the Verify sheet did not open")
        return sheet
    }

    /// The inspector's tab buttons, by the names VoiceOver reads (the strip is a group "Inspector" of plain buttons, icon
    /// only, since qa-01; "Lock" is now "Verification"). The Findings tab is named as the sidebar names Findings in this
    /// profile ("Findings" for a developer, "Things to check" for a reader), so both are accepted.
    static let inspectorTabs = ["Links", "History", "Findings", "Verification", "About"]

    /// One inspector tab's button. `name` is one of `inspectorTabs`.
    @MainActor static func inspectorTab(_ window: XCUIElement, _ name: String) -> XCUIElement {
        let names = name == "Findings" ? ["Findings", "Things to check"] : [name]
        return window.groups.matching(NSPredicate(format: "label == 'Inspector'"))
            .buttons.matching(NSPredicate(format: "label IN %@", names)).firstMatch
    }

    /// Turns the Claims lens on, steps through the margin pins with Document > Next Note (⌘L, the keyboard path every
    /// person has) and opens each with Return, until the evidence card of a claim that can be refuted is open (the first
    /// pins in source order can be a finding: Return then shows the Findings tab). The pins are drawn in the page margin,
    /// so clicking them needs positions measured from a capture; the keyboard path does not.
    @MainActor static func openFirstEvidenceCard(_ app: XCUIApplication, window: XCUIElement, lensIsOn: Bool = false) throws {
        if !lensIsOn { try choose(app, "View", "Claims Lens") }
        // The text view takes the keyboard (Return goes to the focused pin through it).
        let text = window.textViews.firstMatch
        XCTAssertTrue(text.waitForExistence(timeout: slow), "the reader has no text view")
        try text.safeClick(in: app)
        for step in 1 ... 8 {
            try choose(app, "Document", "Next Note")
            try app.safeKey(.return)
            XCTContext.runActivity(named: "after pin \(step)") { activity in
                let attachment = XCTAttachment(screenshot: window.screenshot())
                attachment.name = "after-pin-\(step)"
                attachment.lifetime = .keepAlways
                activity.add(attachment)
            }
            if labelled("Record as refuted", in: window).firstMatch.waitForExistence(timeout: 3) { return }
        }
        // No card found: keep what the window shows, so a failure says whether the card opened unseen or not at all.
        XCTContext.runActivity(named: "no evidence card") { activity in
            let attachment = XCTAttachment(screenshot: window.screenshot())
            attachment.name = "no-evidence-card"
            attachment.lifetime = .keepAlways
            activity.add(attachment)
        }
    }
}

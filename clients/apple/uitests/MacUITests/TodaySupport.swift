import AppKit
import Carbon.HIToolbox
import Foundation
import XCTest

/// The facts Today UI tests need from the checked-out repository: the fixed clock (the fixtures-demo manifest's
/// `as_of`) and the demo repositories (`fixtures-demo/world/repos.json`). The path comes from `#filePath`, so a
/// worktree reads its own fixtures.
enum TodayFixtures {
    struct Repo {
        let id: String
        let name: String
        let heldCount: Int
        let needsYou: Int
    }

    private static var root: URL {
        URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
    }

    static var asOf: String {
        let data = (try? Data(contentsOf: root.appendingPathComponent("fixtures-demo/manifest.json"))) ?? Data()
        let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any]
        return object?["as_of"] as? String ?? "2026-10-23T09:00:00Z"
    }

    static var repos: [Repo] {
        let data = (try? Data(contentsOf: root.appendingPathComponent("fixtures-demo/world/repos.json"))) ?? Data()
        let list = (try? JSONSerialization.jsonObject(with: data)) as? [[String: Any]] ?? []
        return list.compactMap { entry in
            guard let id = entry["id"] as? String, let name = entry["name"] as? String else { return nil }
            let quiet = entry["quiet_start"] as? [String: Any]
            let bar = entry["menu_bar"] as? [String: Any]
            return Repo(id: id, name: name, heldCount: quiet?["held"] as? Int ?? 0, needsYou: bar?["needs_you"] as? Int ?? 0)
        }
    }
}

@MainActor
extension XCUIApplication {
    /// Launches the Mac app against the demo daemon of `make ui-today` (TEST_RUNNER_PLUMB_SOCKET becomes PLUMB_SOCKET
    /// here), with the fixed clock, optionally on a route and with simulated VoiceOver quick nav.
    static func launchToday(
        repo: String? = nil,
        quickNav: Bool = false,
        extra: [String] = []
    ) throws -> XCUIApplication {
        // UITestApp adds the demo daemon's socket and -ApplePersistenceIgnoreState (a fresh launch must not restore the
        // windows of the last, terminated one: with none saved, no window opens).
        var arguments = ["-PlumbFixedClock", TodayFixtures.asOf]
        if let repo {
            arguments += ["-PlumbOpenRoute", "plumb://repo/\(repo)"]
        }
        if quickNav {
            arguments += ["-PlumbSimulateQuickNav", "YES"]
        }
        let app = try UITestApp.make(arguments: arguments + extra)
        app.launch()
        // macOS 14+ does not let a launched app take focus from the frontmost one; keystrokes would go there.
        app.activate()
        XCTAssertTrue(app.wait(for: .runningForeground, timeout: 30), "Plumb comes to the front")
        return app
    }
}

// MARK: Waiting

@MainActor
extension XCTestCase {
    /// Waits for `element` to satisfy `format` (an NSPredicate over the element, for example `label != "x"`), up to
    /// `timeout` seconds, and returns the moment it does. The deadline is generous on purpose: the land gate runs at
    /// high machine load, so a short fixed wait would fail other agents' gates (design/steward/lessons.md, rule 9).
    @discardableResult
    func wait(for element: XCUIElement, _ format: String, _ arguments: Any..., timeout: TimeInterval = 30) -> Bool {
        let predicate = NSPredicate(format: format, argumentArray: arguments)
        let expectation = XCTNSPredicateExpectation(predicate: predicate, object: element)
        return XCTWaiter().wait(for: [expectation], timeout: timeout) == .completed
    }
}

// MARK: Today screen

/// What a Today UI test reads from the screen: the Briefing (qa-14 replaced the NEEDS YOU list). Found by the
/// identifiers the shell sets: `today.briefing` (the list of cards), `today.briefing.card` (one card),
/// `today.briefing.focus` (one card on its own stage), `today.ending` (nothing waits), `today.quietStart`.
@MainActor
enum TodayScreen {
    static func element(_ app: XCUIApplication, _ identifier: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: identifier).firstMatch
    }

    static func briefing(_ app: XCUIApplication) -> XCUIElement { element(app, "today.briefing") }

    /// The Briefing's cards, in order.
    static func cards(_ app: XCUIApplication) -> XCUIElementQuery {
        app.descendants(matching: .any).matching(identifier: "today.briefing.card")
    }

    /// The card on its own stage (nil-safe: check `exists`).
    static func stage(_ app: XCUIApplication) -> XCUIElement { element(app, "today.briefing.focus") }

    /// Everything the stage says, joined: what a person reads to tell one card's stage from the next.
    static func stageText(_ app: XCUIApplication) -> String {
        ShellHarness.texts(in: stage(app)).map(\.text).joined(separator: " | ")
    }

    /// The labels of the Briefing's cards right now.
    static func cardLabels(_ app: XCUIApplication) -> [String] {
        cards(app).allElementsBoundByIndex.map(\.label)
    }

    /// The sidebar list: the outline that holds the Today row.
    static func sidebar(_ app: XCUIApplication) -> XCUIElement {
        let candidates = [app.outlines.firstMatch, app.tables.firstMatch]
        return candidates.first { $0.exists } ?? candidates[0]
    }

    /// The selected sidebar row's label (its name up to the first comma), nil when none is selected.
    static func selectedSidebarRow(_ app: XCUIApplication) -> String? {
        let selected = sidebar(app).cells.matching(NSPredicate(format: "isSelected == true")).firstMatch
        guard selected.exists else { return nil }
        let label = selected.label.isEmpty ? selected.staticTexts.firstMatch.label : selected.label
        return label.components(separatedBy: ",").first?.trimmingCharacters(in: .whitespaces)
    }

    /// Opens the first card on its stage with ↩ (the first card is the window's default button), proven by the stage.
    static func openFirstCardByKeyboard(_ app: XCUIApplication) throws {
        XCTAssertTrue(cards(app).firstMatch.waitForExistence(timeout: 30), "the Briefing has a card")
        try app.safeKey(.return, [])
        XCTAssertTrue(stage(app).waitForExistence(timeout: 30), "↩ opens the first card on its own stage")
    }

    /// Launches with the menu bar panel's content in a window (`-PlumbOpenMenuBarPanel YES`) and waits for it.
    static func openMenuBarPanel() throws -> XCUIApplication {
        let app = try XCUIApplication.launchToday(extra: ["-PlumbOpenMenuBarPanel", "YES"])
        XCTAssertTrue(app.buttons["Open Today"].waitForExistence(timeout: 30), "the menu bar panel window opens")
        return app
    }

    /// The x range of the main screen the camera housing covers in the menu bar, nil on a display without one.
    static func notchSpan() -> ClosedRange<CGFloat>? {
        guard let screen = NSScreen.screens.first, let left = screen.auxiliaryTopLeftArea, let right = screen.auxiliaryTopRightArea
        else { return nil }
        return left.maxX ... right.minX
    }

    /// Opens Today of `repo` and waits for its window.
    static func open(repo: TodayFixtures.Repo, quickNav: Bool = false, extra: [String] = []) throws -> XCUIApplication {
        let app = try XCUIApplication.launchToday(repo: repo.id, quickNav: quickNav, extra: extra)
        XCTAssertTrue(app.windows.firstMatch.waitForExistence(timeout: 30), "a window opens (state \(app.state.rawValue))")
        return app
    }
}

// MARK: Polling inside a test

@MainActor
extension XCTestCase {
    /// Lets the app act on the last key for `seconds` before a test checks that nothing happened (a negative check has
    /// no condition to wait for).
    func settle(_ seconds: TimeInterval = 3) {
        RunLoop.current.run(until: Date().addingTimeInterval(seconds))
    }

    /// Returns true as soon as `condition` holds, false after `timeout` seconds (the run loop keeps turning between
    /// looks, so the app under test keeps being observed). For counts and states a predicate expectation cannot read.
    func eventually(timeout: TimeInterval = 30, _ condition: () -> Bool) -> Bool {
        let deadline = Date().addingTimeInterval(timeout)
        while Date() < deadline {
            if condition() {
                return true
            }
            RunLoop.current.run(until: Date().addingTimeInterval(0.2))
        }
        return condition()
    }
}

// MARK: The command registry as the app reports it

/// One `ShellCommandRegistry` entry, read from the JSON the app writes for `-PlumbDumpCommands` (the UI test bundle
/// does not link PlumbShell).
struct TodayCommand {
    let id: String
    let owner: String
    let menu: String?
    let title: String
    let alternateTitle: String?
    let key: String?
    let modifiers: [String]

    var titles: [String] { [title] + (alternateTitle.map { [$0] } ?? []) }

    var flags: XCUIElement.KeyModifierFlags {
        var flags: XCUIElement.KeyModifierFlags = []
        if modifiers.contains("command") {
            flags.insert(.command)
        }
        if modifiers.contains("shift") {
            flags.insert(.shift)
        }
        if modifiers.contains("option") {
            flags.insert(.option)
        }
        if modifiers.contains("control") {
            flags.insert(.control)
        }
        return flags
    }

    /// The `typeKey` string of the chord's key.
    var keyString: String? {
        switch key {
        case "upArrow": XCUIKeyboardKey.upArrow.rawValue
        case "downArrow": XCUIKeyboardKey.downArrow.rawValue
        case "delete": XCUIKeyboardKey.delete.rawValue
        case "return": XCUIKeyboardKey.return.rawValue
        case "space": " "
        case "tab": XCUIKeyboardKey.tab.rawValue
        default: key
        }
    }

    static func load(from path: String) -> [TodayCommand] {
        let data = (try? Data(contentsOf: URL(fileURLWithPath: path))) ?? Data()
        let list = (try? JSONSerialization.jsonObject(with: data)) as? [[String: Any]] ?? []
        return list.compactMap { entry in
            guard let id = entry["id"] as? String, let owner = entry["owner"] as? String, let title = entry["title"] as? String
            else { return nil }
            let chord = entry["chord"] as? [String: Any]
            return TodayCommand(
                id: id, owner: owner, menu: entry["menu"] as? String, title: title,
                alternateTitle: entry["alternateTitle"] as? String, key: chord?["key"] as? String,
                modifiers: chord?["modifiers"] as? [String] ?? []
            )
        }
    }
}

extension TodayScreen {
    /// The titles and enabled states of one top-level menu's items ("Undo Confirm: on"), read by opening it.
    static func menuState(_ app: XCUIApplication, _ menu: String) -> [String] {
        let bar = app.menuBars.menuBarItems[menu]
        guard bar.waitForExistence(timeout: 10) else { return [] }
        try? bar.safeClick(in: app)
        let state = bar.menus.firstMatch.menuItems.allElementsBoundByIndex.map { "\($0.title): \($0.isEnabled ? "on" : "off")" }
        try? app.safeKey(.escape, [], menuOpen: true)
        // Menu tracking swallows the next key until the menu has closed.
        let closed = NSPredicate(format: "exists == false")
        let wait = XCTNSPredicateExpectation(predicate: closed, object: bar.menus.firstMatch)
        _ = XCTWaiter().wait(for: [wait], timeout: 10)
        return state
    }

    /// Presses ⌘Z (or ⇧⌘Z) once Edit offers it: a judgment's undo step arrives with the daemon's answer, a moment after
    /// the card has left, and a press before that finds nothing to undo (as it would for a person).
    static func pressUndo(_ app: XCUIApplication, redo: Bool = false) {
        let prefix = redo ? "Redo " : "Undo "
        let deadline = Date().addingTimeInterval(30)
        while Date() < deadline {
            if menuState(app, "Edit").contains(where: { $0.hasPrefix(prefix) && $0.hasSuffix(": on") }) { break }
            RunLoop.current.run(until: Date().addingTimeInterval(0.5))
        }
        try? app.safeShortcut("z", redo ? [.command, .shift] : .command)
    }

    /// Prints the app's element tree without its menus (failure diagnostics).
    static func dump(_ app: XCUIApplication, _ tag: String) {
        let text = app.debugDescription.split(separator: "\n").filter { !$0.contains("Menu") }.joined(separator: "\n")
        print("TREE[\(tag)]\n\(text)\nENDTREE")
    }
}

// MARK: Timing is a warning

/// The UI test target does not link PlumbSnapshotSupport, so this mirrors `PerfWarn.check` (PO rule, 2026-11-25): a timing
/// budget prints `PERF-WARN <metric>: <measured> (budget <n>, load <avg>)`, appends a line to `.build/perf-warnings.jsonl`
/// and never fails the test.
enum TodayPerfWarn {
    static func check(_ metric: String, seconds: Double, budget: Double, filePath: String = #filePath, test: String = #function) {
        guard seconds > budget else { return }
        var load = [0.0, 0.0, 0.0]
        let average = getloadavg(&load, 3) > 0 ? String(format: "%.2f", load[0]) : "n/a"
        print("PERF-WARN \(metric): \(String(format: "%.1f", seconds)) s (budget \(Int(budget)) s, load \(average))")
        let line: [String: Any] = [
            "metric": metric, "measured": seconds, "budget": budget, "unit": "s", "load": average, "test": test,
            "time": ISO8601DateFormatter().string(from: Date())
        ]
        guard var data = try? JSONSerialization.data(withJSONObject: line, options: [.sortedKeys]) else { return }
        data.append(0x0A)
        var root = URL(fileURLWithPath: filePath).deletingLastPathComponent()
        while root.path != "/", !FileManager.default.fileExists(atPath: root.appendingPathComponent(".git").path) {
            root.deleteLastPathComponent()
        }
        let ledger = root.appendingPathComponent(".build/perf-warnings.jsonl")
        try? FileManager.default.createDirectory(at: ledger.deletingLastPathComponent(), withIntermediateDirectories: true)
        if !FileManager.default.fileExists(atPath: ledger.path) {
            FileManager.default.createFile(atPath: ledger.path, contents: nil)
        }
        guard let handle = try? FileHandle(forWritingTo: ledger) else { return }
        defer { try? handle.close() }
        _ = try? handle.seekToEnd()
        try? handle.write(contentsOf: data)
    }
}

// MARK: Shortcuts on a Dvorak keyboard


extension XCUIApplication {
    /// Types a shortcut so that the app sees `key` with the modifiers, whatever the keyboard layout. On "Dvorak - QWERTY
    /// Command" (the layout of the Mac the swarm runs on) a command chord is read at the key's QWERTY position, so
    /// `typeKey("z", .command)` arrives as ⌘/ and no menu item answers. For such layouts the character on the QWERTY
    /// position of `key` is typed instead. Keys that are not letters or punctuation (digits, arrows, return) pass through.
    func typeShortcut(_ key: String, _ flags: XCUIElement.KeyModifierFlags) {
        typeKey(flags.contains(.command) ? TodayKeyboard.character(forShortcut: key) : key, modifierFlags: flags)
    }

    /// `typeShortcut` once Plumb is proven in front (UITestApp.front).
    @MainActor func safeShortcut(_ key: String, _ flags: XCUIElement.KeyModifierFlags, file: StaticString = #filePath, line: UInt = #line) throws {
        try UITestApp.front(self, file: file, line: line)
        typeShortcut(key, flags)
    }
}

enum TodayKeyboard {
    private static let qwerty = Array("qwertyuiop[]asdfghjkl;'zxcvbnm,./")
    private static let dvorak = Array("',.pyfgcrl/=aoeuidhtns-;qjkxbmwvz")

    /// True when command chords use the QWERTY positions of a Dvorak layout.
    static var isDvorakQwertyCommand: Bool {
        guard let source = TISCopyCurrentKeyboardLayoutInputSource()?.takeRetainedValue(),
              let raw = TISGetInputSourceProperty(source, kTISPropertyLocalizedName)
        else { return false }
        let name = Unmanaged<CFString>.fromOpaque(raw).takeUnretainedValue() as String
        return name.localizedCaseInsensitiveContains("dvorak") && name.localizedCaseInsensitiveContains("qwerty")
    }

    static func character(forShortcut key: String) -> String {
        guard isDvorakQwertyCommand, key.count == 1, let index = qwerty.firstIndex(of: Character(key.lowercased()))
        else { return key }
        return String(dvorak[index])
    }
}

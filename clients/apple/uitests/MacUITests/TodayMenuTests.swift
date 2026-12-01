import XCTest

/// Every menu item and shortcut of the Mac shell, and the menu bar extra.
extension Today {
    /// Titles AppKit and SwiftUI add to the menus themselves. An item that is neither one of these nor in the
    /// registry (M7a, M6b, system rows) fails the test, so a stray item cannot slip in.
    private static let systemTitles: Set<String> = [
        "Undo", "Redo", "Cut", "Copy", "Paste", "Paste and Match Style", "Delete", "Select All", "Find", "Spelling and Grammar",
        "Substitutions", "Transformations", "Speech", "Writing Tools", "AutoFill", "Services", "Emoji & Symbols",
        "Start Dictation…", "Minimize", "Minimize All", "Zoom", "Zoom All", "Fill", "Center", "Move & Resize", "Full Screen Tile",
        // Titles macOS 26 adds: Writing Tools, window tiling and the Xcode-launch Instruments rows.
        "Show Writing Tools", "Proofread", "Rewrite", "Make Friendly", "Make Professional", "Make Concise", "Summarize",
        "Create Key Points", "Make List", "Make Table", "Compose…", "Contact…", "Passwords…", "Credit Card…",
        "Halves", "Left", "Right", "Top", "Bottom", "Quarters", "Top Left", "Top Right", "Bottom Left", "Bottom Right",
        "Arrange", "Left & Right", "Left & Quarters", "Right & Left", "Right & Quarters", "Top & Bottom", "Top & Quarters",
        "Bottom & Top", "Bottom & Quarters", "Return to Previous Size", "Left of Screen", "Right of Screen",
        "Activity Monitor", "Allocations & Leaks", "File Activity", "System Trace", "Time Profile Active Application",
        "Time Profile App Under Mouse", "Time Profile Entire System", "Toggle Instruments Recording", "Services Settings…",
        // The Debug build's design-system catalog window (PlumbApp.swift, #if DEBUG) and the View menu's Lens submenu.
        "Design system", "Lens",
        "Remove Window from Set", "Bring All to Front", "Arrange in Front", "Close", "Close All", "Close Window",
        "Enter Full Screen", "Exit Full Screen", "Show Toolbar", "Hide Toolbar", "Customize Toolbar…", "Show Tab Bar",
        "Hide Tab Bar", "Show All Tabs", "Show Previous Tab", "Show Next Tab", "Move Tab to New Window", "Merge All Windows",
        "Settings…", "Show Sidebar", "Hide Sidebar", "Show Inspector", "Hide Inspector", "Hide Others", "Show All",
        "Tile Window to Left of Screen", "Tile Window to Right of Screen", "Replace Window with Left of Screen",
        "Replace Window with Right of Screen", "Window", "Help", "Search"
    ]

    /// The reader's View-menu mode items (M6b, ReaderCommands): owned by the reader, not by M7a.
    private static let readerViewTitles: Set<String> = ["Reader", "Technical", "Editorial"]

    /// Only the items that carry the app's name: "About <app>", "Hide <app>", "Quit <app>".
    private static let systemPrefixes = ["About ", "Hide ", "Quit "]

    private func dumpCommands(into app: inout XCUIApplication) throws -> [TodayCommand] {
        let path = "/tmp/plumb-ui-today-commands-\(ProcessInfo.processInfo.processIdentifier).json"
        try? FileManager.default.removeItem(atPath: path)
        app = try XCUIApplication.launchToday(repo: repos.first { $0.needsYou > 0 }?.id, extra: ["-PlumbDumpCommands", path])
        XCTAssertTrue(app.windows.firstMatch.waitForExistence(timeout: 30))
        XCTAssertTrue(eventually { FileManager.default.fileExists(atPath: path) }, "the app wrote its command registry")
        return TodayCommand.load(from: path)
    }

    /// The titles of the items of one top-level menu, read by opening it.
    private func items(of menu: String, in app: XCUIApplication) -> [XCUIElement] {
        let bar = app.menuBars.menuBarItems[menu]
        guard bar.waitForExistence(timeout: 10) else { return [] }
        try? bar.safeClick(in: app)
        defer { try? app.safeKey(.escape, [], menuOpen: true) }
        return bar.menus.firstMatch.menuItems.allElementsBoundByIndex
    }

    private func menuItemExists(_ titles: [String], in menu: String, app: XCUIApplication) -> String? {
        let present = items(of: menu, in: app).map(\.title)
        return titles.first { present.contains($0) }
    }

    // MARK: Walk

    func testEveryMenuItemAndShortcut() throws {
        var app = XCUIApplication()
        let commands = try dumpCommands(into: &app)
        XCTAssertFalse(commands.isEmpty, "the registry dump has entries")
        let known = Set(commands.filter { ["m7a", "m6b", "system"].contains($0.owner) }.flatMap(\.titles))

        // Every item in the menu bar is system-provided or in the registry.
        var strays: [String] = []
        // The Go menu lists the sidebar rows by name (⌘1…⌘9); the registry calls them "Sidebar Row n".
        let sidebarNames = Set(TodayScreen.sidebar(app).descendants(matching: .any).allElementsBoundByIndex.map { $0.label.components(separatedBy: ",")[0] })
            .union(["All Repositories"])
        for bar in app.menuBars.menuBarItems.allElementsBoundByIndex {
            let menu = bar.title
            if menu == "Apple" {
                continue
            }
            // The Window menu also lists the open windows by title.
            let windowTitles = Set(app.windows.allElementsBoundByIndex.map(\.title))
            for item in items(of: menu, in: app).map(\.title) where !item.isEmpty {
                let isKnown = known.contains(item) || Self.systemTitles.contains(item)
                    || Self.systemPrefixes.contains { item.hasPrefix($0) } || (menu == "Window" && windowTitles.contains(item))
                    || (menu == "Go" && sidebarNames.contains(item)) || (menu == "View" && Self.readerViewTitles.contains(item))
                if !isKnown {
                    strays.append("\(menu) > \(item)")
                }
            }
        }
        XCTAssertTrue(strays.isEmpty, "menu items that are neither system nor in the registry: \(strays)")

        // Every M7a-owned item with a menu exists in it.
        for command in commands where command.owner == "m7a" {
            guard let menu = command.menu else { continue }
            // The Go menu names its ⌘1…⌘9 rows after the sidebar rows they open, not "Sidebar Row n".
            if command.id.hasPrefix("go.row") {
                XCTAssertFalse(
                    items(of: menu, in: app).map(\.title).filter { sidebarNames.contains($0) }.isEmpty,
                    "\(menu) lists the sidebar rows for \(command.id)"
                )
                continue
            }
            let found = menuItemExists(command.titles, in: menu, app: app)
            let submenuHit = app.menuBars.descendants(matching: .menuItem).matching(NSPredicate(format: "title IN %@", command.titles)).firstMatch
            XCTAssertTrue(found != nil || submenuHit.exists, "\(menu) > \(command.title) (\(command.id)) exists")
        }

        try exerciseNavigation(app, commands)
        try exerciseToggles(app, commands)
        try exerciseScopeAndReconcile(app, commands)
        try exerciseJudgeMenu(app, commands)
        try exerciseNewTab(app, commands)
        // The empty-repository check needs its own launch: end the first app before starting the second.
        app.terminate()
        try exerciseJudgeMenuWithoutCard(commands)
    }

    private func press(_ id: String, in commands: [TodayCommand], app: XCUIApplication) throws {
        let command = try XCTUnwrap(commands.first { $0.id == id }, "\(id) is in the registry")
        let key = try XCTUnwrap(command.keyString, "\(id) has a key")
        try? app.safeShortcut(key, command.flags)
    }

    private func selectedSidebarRow(_ app: XCUIApplication) -> String? {
        TodayScreen.sidebar(app).cells.allElementsBoundByIndex.enumerated().first { $0.element.isSelected }.map { "row \($0.offset)" }
    }

    // MARK: ⌘1-⌘9, ⌘[ ⌘]

    private func exerciseNavigation(_ app: XCUIApplication, _ commands: [TodayCommand]) throws {
        let go = commands.filter { $0.owner == "m7a" && $0.menu != nil && $0.id.hasPrefix("go.") && $0.flags == .command && $0.key.flatMap(Int.init) != nil }
            .sorted { Int($0.key ?? "0") ?? 0 < Int($1.key ?? "0") ?? 0 }
        XCTAssertGreaterThanOrEqual(go.count, 2, "the registry has ⌘1…⌘9 routes")
        var visited: [String] = []
        for command in go {
            try press(command.id, in: commands, app: app)
            XCTAssertTrue(
                eventually { selectedSidebarRow(app) != nil && selectedSidebarRow(app) != visited.last },
                "⌘\(command.key ?? "") routes to \(command.title)"
            )
            visited.append(selectedSidebarRow(app) ?? "")
        }
        XCTAssertEqual(Set(visited).count, visited.count, "each route selects its own row: \(visited)")
        // History: back to the one before, forward again.
        _ = TodayScreen.menuState(app, "Go")
        try press("go.back", in: commands, app: app)
        XCTAssertTrue(
            eventually { selectedSidebarRow(app) == visited[visited.count - 2] },
            "⌘[ goes back to \(visited[visited.count - 2]) (Go menu \(TodayScreen.menuState(app, "Go").prefix(6)), selected \(selectedSidebarRow(app) ?? "none"), visited \(visited))"
        )
        try press("go.forward", in: commands, app: app)
        XCTAssertTrue(eventually { selectedSidebarRow(app) == visited[visited.count - 1] }, "⌘] goes forward again")
        try press(go[0].id, in: commands, app: app)
    }

    // MARK: ⌃⌘S, ⌥⌘I, ⇧⌘H

    private func exerciseToggles(_ app: XCUIApplication, _ commands: [TodayCommand]) throws {
        for id in ["view.sidebar", "view.inspector", "view.hypotheses"] {
            let command = try XCTUnwrap(commands.first { $0.id == id })
            let menu = try XCTUnwrap(command.menu)
            let before = try XCTUnwrap(menuItemExists(command.titles, in: menu, app: app), "\(menu) shows \(command.title) or its alternate")
            try press(id, in: commands, app: app)
            XCTAssertTrue(
                eventually { menuItemExists(command.titles, in: menu, app: app).map { $0 != before } ?? false },
                "\(id): the menu title flips from \(before)"
            )
            try press(id, in: commands, app: app)
            XCTAssertTrue(eventually { menuItemExists(command.titles, in: menu, app: app) == before }, "\(id): pressed again, it flips back")
        }
    }

    // MARK: ⇧⌘B, ⌘R

    private func exerciseScopeAndReconcile(_ app: XCUIApplication, _ commands: [TodayCommand]) throws {
        try press("go.switchScope", in: commands, app: app)
        let scopeOpen = eventually(timeout: 10) {
            app.menus.count > 0 || app.popovers.count > 0 || app.sheets.count > 0
                || app.descendants(matching: .any)["Working tree"].exists
        }
        XCTAssertTrue(scopeOpen, "⇧⌘B opens the Scope menu")
        try? app.safeKey(.escape, [], menuOpen: true)

        try press("repository.reconcile", in: commands, app: app)
        let footer = app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH %@", "Indexing")).firstMatch
        XCTAssertTrue(footer.waitForExistence(timeout: 30), "⌘R starts a reconcile: the index footer appears")
    }

    // MARK: Judge menu

    private func exerciseJudgeMenu(_ app: XCUIApplication, _ commands: [TodayCommand]) throws {
        // Today shows the Briefing (qa-14): a card on its own stage is the one a judgment applies to.
        try TodayScreen.openFirstCardByKeyboard(app)
        let judge = commands.first { $0.id == "judge.confirm" }?.menu ?? "Judge"
        let focused = items(of: judge, in: app).filter { !$0.title.isEmpty }
        XCTAssertTrue(focused.contains { $0.isEnabled }, "Judge has enabled items while a card is open on its stage")
        try app.safeKey(.escape, [])
    }

    private func exerciseJudgeMenuWithoutCard(_ commands: [TodayCommand]) throws {
        let judge = commands.first { $0.id == "judge.confirm" }?.menu ?? "Judge"
        let empty = try XCTUnwrap(
            repos.first { $0.needsYou == 0 && $0.heldCount == 0 }, "the demo has a repository with nothing waiting"
        )
        let app = try TodayScreen.open(repo: empty)
        XCTAssertTrue(TodayScreen.element(app, "today.ending").waitForExistence(timeout: 30), "Today of \(empty.name) ends at once: nothing waits")
        let none = items(of: judge, in: app).filter { !$0.title.isEmpty }
        XCTAssertFalse(none.isEmpty, "the Judge menu is still drawn with no card")
        XCTAssertTrue(none.allSatisfy { !$0.isEnabled }, "every Judge item is disabled with no card focused")
        app.terminate()
    }

    // MARK: ⌘T

    private func exerciseNewTab(_ app: XCUIApplication, _ commands: [TodayCommand]) throws {
        let before = max(app.windows.count, app.tabs.count)
        try press("file.newTab", in: commands, app: app)
        XCTAssertTrue(eventually { max(app.windows.count, app.tabs.count) > before }, "⌘T opens a tab")
        XCTAssertTrue(TodayScreen.briefing(app).waitForExistence(timeout: 30), "the new tab shows its own Today")
    }

    // MARK: Menu bar extra

    /// The extra's panel, opened as an ordinary window (`-PlumbOpenMenuBarPanel YES`): the status item cannot be
    /// clicked reliably, the system may put it under the camera housing (decisions/m7a2-06-menu-bar-panel-window.md).
    func testMenuBarExtra() throws {
        let app = try TodayScreen.openMenuBarPanel()
        let openToday = app.buttons["Open Today"]
        XCTAssertTrue(openToday.waitForExistence(timeout: 30), "the panel shows its Open Today button")
        XCTAssertTrue(app.buttons["Open Plumb"].exists)
        for repo in repos where repo.needsYou > 0 {
            XCTAssertTrue(
                app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", repo.name)).firstMatch.waitForExistence(timeout: 30),
                "a row for \(repo.name)"
            )
        }
        // The stats line is a text: its string is the label or, for a bare text, the value.
        let stats = app.descendants(matching: .any).matching(NSPredicate(
            format: "(label CONTAINS %@ AND label CONTAINS %@) OR (value CONTAINS %@ AND value CONTAINS %@)", "docs", "broken", "docs", "broken"
        )).firstMatch
        // The texts are read only when the line is missing: a whole-window query can itself time out on a busy Mac.
        if !stats.waitForExistence(timeout: 30) {
            let texts = app.windows.firstMatch.descendants(matching: .staticText).allElementsBoundByIndex.map { "\($0.label)|\($0.value ?? "")" }
            XCTFail("the stats line shows: \(texts)")
        }
        try? app.safeKey(.escape, [])
        XCTAssertTrue(wait(for: openToday, "exists == false"), "Esc closes the panel")
    }

    /// The status item itself is in the menu bar. Clicking it is not tested (see testMenuBarExtra); when the system
    /// placed it under the camera housing it cannot be reached at all, so the check is skipped there.
    func testMenuBarStatusItemExists() throws {
        let app = try XCUIApplication.launchToday()
        XCTAssertTrue(app.windows.firstMatch.waitForExistence(timeout: 30))
        let extra = app.statusItems.firstMatch
        XCTAssertTrue(extra.waitForExistence(timeout: 30), "the menu bar extra is in the menu bar")
        if let notch = TodayScreen.notchSpan(), notch.contains(extra.frame.midX) {
            throw XCTSkip("the status item sits under the camera housing (x \(extra.frame.midX), notch \(notch))")
        }
        XCTAssertTrue(extra.isHittable, "the status item can be clicked")
    }
}

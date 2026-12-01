import AppKit
import Foundation
@testable import PlumbShell
import Testing

/// The §4.8 rows, typed from the spec (APP_DESIGN §4.8), one id per menu item.
private let menuRows: [ShellMenu: [String]] = [
    .app: ["app.about", "app.checkForUpdates", "app.settings", "app.installCommandLineTool", "app.pairDevice", "app.services", "app.hideQuit"],
    .file: [
        "file.newWindow", "file.newTab", "file.addRepository", "file.manageRepositories", "file.openQuickly", "file.openInNewWindow", "file.closeTab", "file.print",
        "file.export.briefing", "file.export.qualityReport", "file.export.changeReport", "file.export.capsule", "file.share",
    ],
    .edit: [
        "edit.undo", "edit.redo", "edit.cutCopyPaste", "edit.copyLink", "edit.copyForAI", "edit.copyArchiveCommands", "edit.changeIcon", "edit.copyCode", "edit.find",
        "edit.findNext", "edit.findPrevious", "edit.useSelectionForFind", "edit.focusSearchField", "edit.searchRepository", "edit.writingTools",
    ],
    .view: [
        "view.lens.build", "view.lens.learn", "view.sidebar", "view.drillList", "view.inspector", "view.reader.rendered", "view.reader.source",
        "view.reader.changes", "view.reader.claimsLens", "view.reader.style", "view.reader.wrapCode", "view.hypotheses",
        "view.markKey", "view.documents.cards", "view.documents.list", "view.documents.folders", "view.documents.attention", "view.documents.groupBy",
        "view.documents.sortBy", "view.documents.summary", "view.systems.gallery", "view.systems.map", "view.systems.list", "view.category",
        "view.decisions.stack", "view.useProfileDefault", "view.folder.overview", "view.folder.files",
        "view.actualSize", "view.zoomIn", "view.zoomOut", "view.fullScreen",
    ],
    .go: [
        // b2-28: the palette is in the Go menu as well as on ⌘K (decisions/b2-28-palette.md).
        "global.palette", "go.back", "go.forward", "go.up", "go.previousDocument", "go.nextDocument", "go.row1", "go.row2", "go.row3", "go.row4", "go.row5", "go.row6",
        "go.row7", "go.row8", "go.row9", "go.repositoryPage", "go.alignment", "go.safeToArchive", "go.notYetInMain",
        "go.switchRepository", "go.switchScope",
    ],
    .repository: [
        "repository.reconcile", "repository.reconnect", "repository.pauseWatching", "repository.rebuildIndex", "repository.understand", "repository.agentContext", "repository.whyDidItSayNo",
        "repository.reviewAgentSession", "repository.whatIf", "repository.installHooks", "repository.installPrePush",
        "repository.removeIntegrations", "repository.exportAnnotations", "repository.revealInFinder", "repository.openInTerminal",
        "repository.settings", "session.why", "session.previousTurn", "session.nextTurn",
    ],
    .document: [
        "document.openInEditor", "document.openIn", "document.showImplementation", "document.verify", "document.statements", "document.history",
        "document.compareWith", "document.goToSuccessor", "document.markAs", "document.recordRefuted", "document.audit",
        "document.revealInFinder",
    ],
    .judge: [
        "judge.confirm", "judge.verifiedCorrect", "judge.historical", "judge.intentional", "judge.intentionalDocument",
        "judge.intentionalDocsLikeThis", "judge.markDocumentHistory", "judge.dismiss", "judge.suspected", "judge.done", "judge.snooze", "judge.keep",
        "judge.markWorkingNotes", "judge.markSupersededBy", "judge.archiveCandidate", "judge.markSessionReviewed", "judge.findingOnly",
        "judge.why", "judge.next", "judge.previous",
    ],
    .proposal: ["proposal.apply", "proposal.reject", "proposal.later"],
    // window.indexingActivity (⌥⌘L) is b2-22's: not in the spec table, added with the PO's indexing activity popover.
    .window: ["window.standard", "window.indexingActivity"],
    .help: [
        "help.plumbHelp", "help.keyboardShortcuts", "help.markKey", "help.sendFeedback", "help.howPlumbMeasures", "help.privacy", "help.diagnosticBundle", "help.indexInspector",
    ],
]

/// The §4.7 shortcuts, typed from the spec: group, then the key strings of each row (alternates joined by a space).
private let shortcutRows: [ShortcutGroup: [String]] = [
    .global: [
        "⌘K ⇧⌘P", "⇧⌘O", "⌘F", "⌘G", "⇧⌘G", "⌥⌘F", "⇧⌘F", "⌘1", "⌘2", "⌘3", "⌘4", "⌘5", "⌘6", "⌘7", "⌘8", "⌘9", "⇧⌘U", "⌥⌘0", "⌘[", "⌘]",
        "⌘↑", "⌃⌘S", "⌃⌘L", "⌥⌘I", "⌘O", "⌘T", "⌘N", "⌘W", "⇧⌘B", "⌃⌘1", "⌃⌘2", "⇧⌘H", "⇧⌘R", "⌘R", "⌘,", "⌥⌘L", "⇧⌘/", "⌥⌘K",
    ],
    .lists: ["↓ J", "↑ K", "⇧↓ ⇧↑", "↩", "␣", "⌘E", "⌥⌘E", "⌥⌘C", "⇧⌘C P", "⌃⌘C", "⌥⌘1", "⌥⌘2", "⌥⌘3", "⌥⌘1", "⌥⌘2", "⌥⌘3"],
    .triage: ["C", "V", "H", "E", "⌥E", "⇧⌥E", "⌥H", "X ⌫", "S", "?", "⌘Z", "⇧⌘Z", "⌃⌘↩", "⌃⌘Z", "⌃⌘K", "⌃⌘N", "⌃⌘U", "⌃⌘B", "⌃⌘R", "⌃⌘O", "⌘↩", "⌘⌫", "⇧⌘L"],
    .reader: ["⌥⌘1", "⌥⌘2", "⌥⌘3", "⌃⌘J", "⌃⌘A", "⇧⌘V", "⇧⌘J", "⇧⌘K", "⌘↓", "⌃⌘↑", "⌃⌘↓", "⌘Y", "⇧⌘D", "⌥⌘↓", "⌥⌘↑", "⌘+", "⌘−", "⌘0", "⌥⌘O", "⌘P", "⇧⌥⌘C"],
    .session: ["⌘D", "⌥↑", "⌥↓"],
    .map: ["⌘↩", "+", "−", "⇧⌘I", "⌘+", "⌘−", "⇥"],
]

@Suite("CommandRegistry")
struct CommandRegistryTests {
    @Test("ids are unique")
    func idsAreUnique() {
        let ids = ShellCommandRegistry.all.map(\.id)
        #expect(Set(ids).count == ids.count)
    }

    @Test("every §4.8 menu item appears exactly once, in its menu")
    func everyMenuItemOnce() {
        for (menu, ids) in menuRows {
            let found = ShellCommandRegistry.all.filter { $0.menu == menu }.map(\.id)
            #expect(found == ids, "\(menu)")
        }
        let listed = Set(menuRows.values.flatMap { $0 })
        let withMenu = ShellCommandRegistry.all.filter { $0.menu != nil }
        #expect(withMenu.count == listed.count)
    }

    @Test("every §4.7 shortcut appears exactly once in its table")
    func everyShortcutOnce() {
        for (group, rows) in shortcutRows {
            let found = ShellCommandRegistry.all.filter { $0.group == group && !$0.chords.isEmpty }
            let keys = found.flatMap { $0.chords.map(\.display) }
            let expected = rows.flatMap { $0.split(separator: " ").map(String.init) }
            #expect(keys.sorted() == expected.sorted(), "\(group)")
            // The same key may appear twice in a group when the rows are for different pages (⌥⌘1 on Documents and on Systems).
            for screen in CommandScreen.allCases {
                let onScreen = found.filter { $0.effectiveScreen == screen }.flatMap { $0.chords.map(\.display) }
                #expect(Set(onScreen).count == onScreen.count, "\(group) lists a key twice on \(screen)")
            }
        }
        let grouped = ShellCommandRegistry.all.filter { !$0.chords.isEmpty }
        #expect(grouped.allSatisfy { $0.group != nil }, "a key equivalent outside §4.7")
    }

    @Test("no two enabled commands share a key equivalent, M6b's included")
    func noSharedKeys() {
        // The Map (v1.1) and the later owners are not built, so their keys are reserved, not enabled.
        let enabled = ShellCommandRegistry.all.filter { [.m7a, .m6b, .system].contains($0.owner) }
        let keys = enabled.flatMap { entry in entry.chords.map { ($0, entry.id) } }
        var seen: [KeyChord: [String]] = [:]
        for (chord, id) in keys {
            let screen = ShellCommandRegistry.entry(id)?.effectiveScreen ?? .everywhere
            // The same key on two different pages is fine (⌥⌘1); on the same page, or on a page and everywhere, it is a clash.
            for other in seen[chord] ?? [] where ShellCommandRegistry.entry(other)?.effectiveScreen.overlaps(screen) ?? true {
                Issue.record("\(chord.display) is on \(other) and \(id)")
            }
            seen[chord, default: []].append(id)
        }
    }

    @Test("no two commands on one screen share a chord: Documents, Systems, the proposal review and the reader")
    func noClashPerScreen() {
        // The proposal card's Copy Patch is a button, not a menu item, so it is not in the registry.
        let copyPatch = ("proposal.copyPatch", KeyChord(.character("c"), [.shift, .command]))
        let enabled = ShellCommandRegistry.all.filter { [.m7a, .m6b, .system].contains($0.owner) }
        for screen in CommandScreen.allCases where screen != .everywhere {
            var seen: [KeyChord: String] = [:]
            var items = enabled.filter { $0.effectiveScreen.overlaps(screen) }.flatMap { e in e.chords.map { ($0, e.id) } }
            if screen == .proposalReview { items.append((copyPatch.1, copyPatch.0)) }
            for (chord, id) in items where !(screen == .proposalReview && id == "edit.copyForAI") {
                // Copy for an AI Assistant (Shift-Command-C) yields to Copy Patch on the proposal card: the card is the thing on screen.
                #expect(seen[chord] == nil, "clash on \(screen): \(seen[chord] ?? "") and \(id) both \(chord.display)")
                seen[chord] = id
            }
        }
    }

    @Test("reserved keys of later owners never collide with enabled ones, except the Map's own zoom")
    func reservedKeysAreFree() {
        let enabled = Set(ShellCommandRegistry.all.filter { [.m7a, .m6b, .system].contains($0.owner) }.flatMap(\.chords))
        for entry in ShellCommandRegistry.all where ![.m7a, .m6b, .system].contains(entry.owner) {
            for chord in entry.chords where enabled.contains(chord) {
                #expect(entry.owner == .v11, "\(entry.id) reuses \(chord.display)")
            }
        }
    }

    @Test("⌘0 is never navigation, and ⌥⌘H and ⌥⌘D are unused")
    func reservedSystemKeys() {
        let commandZero = KeyChord(.character("0"), .command)
        let users = ShellCommandRegistry.all.filter { $0.chords.contains(commandZero) }
        #expect(users.map(\.id) == ["view.actualSize"])
        #expect(ShellCommandRegistry.all.filter { $0.menu == .go }.allSatisfy { !$0.chords.contains(commandZero) })
        let optionCommand: KeyChord.Modifiers = [.option, .command]
        for letter: Character in ["h", "d"] {
            #expect(!ShellCommandRegistry.all.contains { $0.chords.contains(KeyChord(.character(letter), optionCommand)) })
        }
    }

    @Test("every M7a-owned entry has a handler and a menu, and nothing else has a handler")
    @MainActor
    func handlersMatchOwnership() {
        // A `.screen` item is drawn and turned on by its own page's view, so it has no handler here.
        for entry in ShellCommandRegistry.m7aItems where entry.needs != .screen {
            #expect(ShellCommandHandlers.handler(for: entry.id) != nil, "\(entry.id) has no handler")
            #expect(entry.menu != nil, "\(entry.id) is M7a's but not in a menu")
        }
        for entry in ShellCommandRegistry.all where entry.owner != .m7a || entry.needs == .screen {
            #expect(ShellCommandHandlers.handler(for: entry.id) == nil, "\(entry.id) is not M7a's")
        }
    }

    @Test("the build's menus omit the later milestones' items")
    func laterItemsAbsent() {
        let present = Set(ShellCommandRegistry.present().map(\.id))
        for absent in ["view.lens.learn", "document.verify", "go.repositoryPage", "view.zoomIn", "document.openInEditor"] {
            #expect(!present.contains(absent))
        }
        #expect(present.contains("judge.confirm") && present.contains("file.closeTab"))
        #expect(ShellCommandRegistry.m7aItems.allSatisfy { $0.owner == .m7a })
    }

    @Test("the Keyboard Shortcuts window groups what exists in this build, and the Reader's keys appear when it ships")
    func shortcutSections() {
        let sections = ShortcutSection.sections()
        // The reader's previous and next document (go.previousDocument, ⌃⌘↑ and ⌃⌘↓, b2-40) are the shell's own, so .reader shows.
        #expect(sections.map(\.group) == [.global, .lists, .triage, .reader, .session])
        let keys = Set(sections.flatMap { $0.rows.flatMap { $0.chords.map(\.display) } })
        #expect(keys.contains("⇧⌘B") && keys.contains("⌥E") && keys.contains("⌘K") && !keys.contains("⌘E"))
        let withReader = ShortcutSection.sections(shipping: [.m7a, .system, .m6b])
        #expect(withReader.map(\.group).contains(.reader))
        let readerKeys = Set(sections.first { $0.group == .reader }?.rows.flatMap { $0.chords.map(\.display) } ?? [])
        #expect(readerKeys == ["⌃⌘↑", "⌃⌘↓"], "before the reader ships, only the two window-level document keys")
        #expect(withReader.flatMap { $0.rows.flatMap { $0.chords.map(\.display) } }.contains("⌘E"))
    }

    @Test("every title the build draws exists in the catalog")
    func catalogKeys() throws {
        try #require(ShellText.isCompiled(table: "Commands"), "run through make test-shell, which compiles the catalogs")
        let bundle = Bundle.module
        for entry in ShellCommandRegistry.all where [.m7a, .m6b, .system].contains(entry.owner) {
            for key in [entry.titleKey] + (entry.hasAlternateTitle ? [entry.alternateTitleKey] : []) {
                #expect(bundle.localizedString(forKey: key, value: "<missing>", table: "Commands") != "<missing>", "\(key)")
            }
        }
        for key in ShellMenu.allCases.map({ "menu.\($0.rawValue)" }) + ShortcutGroup.allCases.map({ "group.\($0.rawValue)" })
            + ["menu.view.lens", "cmd.go.switchRepository.all"] {
            #expect(bundle.localizedString(forKey: key, value: "<missing>", table: "Commands") != "<missing>", "\(key)")
        }
    }

    /// a1 (fp-26b): every item the app's menus draw, by the registry id it must have. Items that the page's own view draws
    /// (`needs == .screen`) and the numbered Go rows are included.
    @Test("every menu item the app builds has a registry entry with a title, and its keys show in the shortcuts window")
    func everyBuiltMenuItemIsRegistered() throws {
        try #require(ShellText.isCompiled(table: "Commands"), "run through make test-shell, which compiles the catalogs")
        let drawn = [
            "edit.changeIcon", "view.markKey", "help.markKey", "view.documents.cards", "view.documents.list", "view.documents.folders",
            "view.documents.groupBy", "view.documents.sortBy", "view.documents.summary", "view.systems.gallery", "view.systems.map", "view.systems.list",
            "view.drillList", "view.category", "view.decisions.stack", "view.useProfileDefault", "view.folder.overview", "view.folder.files",
            "proposal.apply", "proposal.reject", "proposal.later", "repository.rebuildIndex", "edit.copyForAI",
        ] + (1...LensCatalog.build.numberedSidebarRows.count).map { ShellCommandRegistry.goRowID($0) }
            + ShellCommandRegistry.all.filter { $0.menu == .judge }.map(\.id)
        let source = try String(contentsOfFile: #filePath.replacingOccurrences(of: "Tests/PlumbShellTests/Commands/CommandRegistryTests.swift", with: "Sources/PlumbShell/Commands/ShellCommands.swift"), encoding: .utf8)
        let literals = source.matches(of: /item\("([a-zA-Z.0-9]+)"/).map { String($0.output.1) }
        for id in drawn + literals {
            let entry = try #require(ShellCommandRegistry.entry(id), "\(id) is drawn in a menu but not in the registry")
            #expect(entry.menu != nil, "\(id) has no menu")
            #expect(!CommandText.title(entry).isEmpty && CommandText.title(entry) != entry.titleKey, "\(id) has no title")
        }
        #expect(CommandText.title(try #require(ShellCommandRegistry.entry("repository.rebuildIndex")), register: .plain) == "Rebuild Saved Results…")
        #expect(CommandText.title(try #require(ShellCommandRegistry.entry("edit.copyForAI")), register: .plain) == "Copy for an AI Assistant")
        // View > Show Mark Key (⌥⌘K) is in the Keyboard Shortcuts window.
        let shown = ShortcutSection.sections().flatMap(\.rows)
        #expect(shown.contains { $0.id == "view.markKey" && $0.chord?.display == "⌥⌘K" })
        for screen in [CommandScreen.documents, .systems] {
            #expect(shown.contains { $0.effectiveScreen == screen && $0.chord?.display == "⌥⌘1" }, "⌥⌘1 on \(screen)")
            #expect(!CommandText.screenTitle(screen).isEmpty)
        }
    }

    @Test("Copy Link never takes the system's ⌘C (qa-01, APP-02)")
    func copyLinkLeavesCommandC() {
        let commandC = KeyChord(.character("c"), .command)
        #expect(!ShellCommandRegistry.all.contains { $0.chords.contains(commandC) })
        #expect(ShellCommandRegistry.entry("edit.copyLink")?.chord?.display == "⌥⌘C")
    }

    @Test("every row action of a card has a Finding menu item (qa-01, APP-05)")
    func everyRowActionHasAMenuItem() {
        let ids = Set(ShellCommandRegistry.all.filter { $0.menu == .judge }.map(\.id))
        for id in [
            "judge.done", "judge.snooze", "judge.keep", "judge.markWorkingNotes", "judge.markSupersededBy", "judge.archiveCandidate",
            "judge.markSessionReviewed", "judge.findingOnly",
        ] {
            #expect(ids.contains(id), "\(id)")
            #expect(ShellCommandRegistry.entry(id)?.chord != nil, "\(id) has no shortcut")
        }
    }

    @Test("the Finding menu is not called Judge, in either register, and no item uses an internal word (qa-01, APP-06, APP-07)")
    func plainMenuWords() throws {
        try #require(ShellText.isCompiled(table: "Commands"), "run through make test-shell, which compiles the catalogs")
        #expect(CommandText.menuTitle(.judge) == "Finding")
        #expect(CommandText.menuTitle(.judge, register: .plain) == "Thing to Check")
        #expect(CommandText.menuTitle(.go, register: .plain) == "Go")
        let words = ["Judge", "Reconcile", "Hypothes", "Pin", "plumbd", "Technical or Editorial"]
        for entry in ShellCommandRegistry.all where [.m7a, .m6b, .system].contains(entry.owner) {
            for title in [CommandText.title(entry), CommandText.markAsTitle(entry)] + (entry.hasAlternateTitle ? [CommandText.title(entry, alternate: true)] : []) {
                for word in words {
                    #expect(!title.contains(word), "\(entry.id): \(title)")
                }
            }
        }
        #expect(CommandText.markAsTitle(try #require(ShellCommandRegistry.entry("judge.verifiedCorrect"))) == "Verified")
        #expect(CommandText.title(try #require(ShellCommandRegistry.entry("judge.findingOnly")), register: .plain) == "Only This One")
    }

    @Test("a menu with one choice is not drawn: View > Lens waits for a second lens (qa-01, APP-08)")
    func lensMenuHidden() {
        #expect(!ShellCommandRegistry.hasSeveralLenses)
    }

    @Test("chords display as the Mac writes them")
    func display() {
        #expect(KeyChord(.character("b"), [.command, .shift]).display == "⇧⌘B")
        #expect(KeyChord(.character("1"), [.command, .control]).display == "⌃⌘1")
        #expect(KeyChord(.character("e"), [.shift, .option]).display == "⇧⌥E")
        #expect(KeyChord(.upArrow, .command).display == "⌘↑")
        #expect(KeyChord(.character("-"), .command).display == "⌘−")
    }

    @Test("every alternate key the Keyboard Shortcuts window shows has a named owner that binds it")
    func alternatesHaveOwners() {
        let shown = ShellCommandRegistry.present().filter { !$0.alternates.isEmpty }
        #expect(!shown.isEmpty)
        for entry in shown {
            #expect(ShellCommandRegistry.alternateOwners[entry.id] != nil, "\(entry.id)")
        }
    }
}

@MainActor
@Suite("Dock menu")
struct DockMenuTests {
    @Test("the Dock menu offers New Window and Pause Watching, and Resume Watching once paused (qa-01, MBX-02)")
    func items() throws {
        try #require(ShellText.isCompiled(table: "Commands"), "run through make test-shell, which compiles the catalogs")
        var calls: [String] = []
        var paused = false
        let actions = DockMenu.Actions(
            isWatchingPaused: { paused }, newWindow: { calls.append("window") }, setWatching: { calls.append("watching \($0)") }
        )
        let before = DockMenu.make(actions)
        #expect(before.items.map(\.title) == ["New Window", "Pause Watching"])
        for item in before.items { _ = item.target?.perform(item.action, with: item) }
        paused = true
        let after = DockMenu.make(actions)
        #expect(after.items.map(\.title) == ["New Window", "Resume Watching"])
        for item in after.items { _ = item.target?.perform(item.action, with: item) }
        #expect(calls == ["window", "watching true", "window", "watching false"])
    }
}

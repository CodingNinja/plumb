import SwiftUI

/// The menu a command lives in (APP_DESIGN §4.8). `nil` on an entry means a shortcut with no menu item.
public enum ShellMenu: String, CaseIterable, Sendable {
    /// `judge` is the Finding menu ("Thing to Check" in the plain words): the case keeps its id so the table and the tests
    /// do not churn, only the title changed (qa-01, APP-06).
    case app, file, edit, view, go, repository, document, judge, window, help
    /// The Proposal menu: the review actions of an agent's suggestion (4.5.20), live while the review sheet is open.
    case proposal
}

/// The one screen a command belongs to, when it does not work everywhere. Two commands may share a key when their
/// screens differ (⌥⌘1 is Cards on Documents and Gallery on Systems); on one screen no two may (fp-26a, fp-26b).
public enum CommandScreen: String, CaseIterable, Sendable {
    case everywhere, documents, systems, folder, decisions, proposalReview, reader

    /// True when a key on `self` and a key on `other` can be pressed on the same screen.
    public func overlaps(_ other: CommandScreen) -> Bool {
        self == other || self == .everywhere || other == .everywhere
    }
}

/// The §4.7 table a shortcut is listed under (the Keyboard Shortcuts window groups by this).
public enum ShortcutGroup: String, CaseIterable, Sendable {
    case global, lists, triage, reader, session, map
}

/// Who builds a command. The planning label of §4.8's rows: a command whose owner has not shipped is absent from
/// the menus and from the Keyboard Shortcuts window (never-break rule 7), but stays in the registry so its shortcut
/// is reserved and cannot be handed out twice.
public enum CommandOwner: String, CaseIterable, Sendable {
    /// This task and the other M7a tasks: the shell, Today and its triage.
    case m7a
    /// The Reader in the Mac app (m6b-27).
    case m6b
    /// AppKit or SwiftUI provides it; the registry only records it.
    case system
    case m7b, m7c, m8, m10, m12, m13
    /// Planned for v1.1 (the Map).
    case v11

    /// True when this owner's commands exist in the Mac app of this build.
    public var shipsInShell: Bool { self == .m7a || self == .system }
}

/// What a command needs to be enabled: the `FocusedValue` or window action behind it.
public enum CommandNeed: String, Sendable {
    /// Always enabled (a window action such as New Window).
    case none
    /// The key window's `WindowCommandTarget` (`FocusedValues.windowCommandTarget`).
    case window
    /// The focused card's `TriageTarget` (`FocusedValues.triageTarget`), offering the command's action.
    case triage
    /// The focused card's `TriageTarget`, which also adopts `TriageNavigating`.
    case triageNavigation
    /// A `RepositoryCommandTarget` (`FocusedValues.repositoryCommandTarget`).
    case repository
    /// A repository with a `local_root` (only with the `local_files` capability).
    case localRoot
    /// The window's `ScopePickerTarget` (`FocusedValues.scopePickerTarget`).
    case scopePicker
    /// A focused object with a `plumb://` link (`FocusedValues.copyLinkTarget`).
    case linkTarget
    /// The window's `ConnectionCommandTarget` (`FocusedValues.connectionCommandTarget`), while it can reconnect.
    case connection
    /// The window's `FindCommandTarget` (`FocusedValues.findCommandTarget`): a reader's text or a list's search field.
    case find
    /// The system or a later owner decides.
    case owner
    /// The screen's own view draws the item and turns it on while that screen is in front (Documents' View as, the
    /// proposal sheet's actions). The registry records the title, key and screen; it has no handler.
    case screen
}

/// A key and its modifiers, independent of SwiftUI so the table is plain data.
public struct KeyChord: Hashable, Sendable {
    public enum Key: Hashable, Sendable {
        case character(Character)
        case upArrow, downArrow, delete, returnKey, space, tab
    }

    public struct Modifiers: OptionSet, Hashable, Sendable {
        public let rawValue: Int
        public init(rawValue: Int) { self.rawValue = rawValue }
        public static let command = Modifiers(rawValue: 1)
        public static let shift = Modifiers(rawValue: 2)
        public static let option = Modifiers(rawValue: 4)
        public static let control = Modifiers(rawValue: 8)
    }

    public var key: Key
    public var modifiers: Modifiers

    public init(_ key: Key, _ modifiers: Modifiers = []) {
        self.key = key
        self.modifiers = modifiers
    }

    /// The SwiftUI shortcut.
    public var keyboardShortcut: KeyboardShortcut {
        let equivalent: KeyEquivalent = switch key {
        case let .character(character): KeyEquivalent(character)
        case .upArrow: .upArrow
        case .downArrow: .downArrow
        case .delete: .delete
        case .returnKey: .return
        case .space: .space
        case .tab: .tab
        }
        var flags: EventModifiers = []
        if modifiers.contains(.command) { flags.insert(.command) }
        if modifiers.contains(.shift) { flags.insert(.shift) }
        if modifiers.contains(.option) { flags.insert(.option) }
        if modifiers.contains(.control) { flags.insert(.control) }
        return KeyboardShortcut(equivalent, modifiers: flags)
    }

    /// The Mac glyph string, for example `⇧⌘B` (modifiers in the order APP_DESIGN §4.7 writes them: ⌃⇧⌥⌘).
    public var display: String {
        var text = ""
        if modifiers.contains(.control) { text += "⌃" }
        if modifiers.contains(.shift) { text += "⇧" }
        if modifiers.contains(.option) { text += "⌥" }
        if modifiers.contains(.command) { text += "⌘" }
        switch key {
        case let .character(character): text += character == "-" ? "−" : String(character).uppercased(with: nil)  // key cap glyph, not text styling
        case .upArrow: text += "↑"
        case .downArrow: text += "↓"
        case .delete: text += "⌫"
        case .returnKey: text += "↩"
        case .space: text += "␣"
        case .tab: text += "⇥"
        }
        return text
    }
}

/// One row of the menu bar (§4.8) or of the shortcut map (§4.7). The title is the catalog key `cmd.<id>` in
/// `Resources/Commands.xcstrings`; an entry with `hasAlternateTitle` also has `cmd.<id>.alt` (Hide for Show).
public struct CommandEntry: Identifiable, Hashable, Sendable {
    public let id: String
    public let menu: ShellMenu?
    public let group: ShortcutGroup?
    public let chord: KeyChord?
    /// Further keys for the same action (J for ↓, ⌫ for X, ⇧⌘P for ⌘K).
    public let alternates: [KeyChord]
    public let owner: CommandOwner
    public let needs: CommandNeed
    public let hasAlternateTitle: Bool
    /// The one screen this command is for, or `.everywhere`.
    public let screen: CommandScreen

    /// The screen a key press lands on: the entry's own, or the reader's for a key in the reader's table.
    public var effectiveScreen: CommandScreen {
        screen != .everywhere ? screen : (group == .reader ? .reader : .everywhere)
    }

    public var titleKey: String { "cmd.\(id)" }
    public var alternateTitleKey: String { "cmd.\(id).alt" }

    /// Every key this entry answers to.
    public var chords: [KeyChord] { (chord.map { [$0] } ?? []) + alternates }
}

/// The one table of every §4.8 menu item and every §4.7 shortcut (decisions/m7a-12-command-registry.md).
public enum ShellCommandRegistry {
    /// Every entry, in menu order then shortcut-map order.
    public static let all: [CommandEntry] = app + file + edit + view + go + repository + document + judge + proposal + help + keysOnly

    /// The entries M7a owns: exactly the menu items this task builds. M7a2's UI test enumerates the menus against it.
    public static let m7aItems: [CommandEntry] = all.filter { $0.owner == .m7a }

    /// True once a second lens ships (the Learn lens's entry is owned by a milestone the build has). View > Lens is not
    /// drawn before: a menu with one choice is a control that does nothing (qa-01, APP-08).
    public static var hasSeveralLenses: Bool {
        present().filter { $0.id.hasPrefix("view.lens.") }.count > 1
    }

    public static func entry(_ id: String) -> CommandEntry? {
        all.first { $0.id == id }
    }

    /// The entries that exist in a build whose shipped owners are `owners` (always including `.system`).
    public static func present(shipping owners: Set<CommandOwner> = [.m7a, .system]) -> [CommandEntry] {
        all.filter { owners.contains($0.owner) || $0.owner == .system }
    }

    /// The task that binds each alternate key of a shipping entry. ShellCommands binds only the primary chord (a
    /// second menu item per alternate would show twice), so the list that owns the key handles it: J and K move
    /// the selection in the list (m7a-09), Delete dismisses the focused card (m7a-09).
    public static let alternateOwners: [String: String] = [
        "global.palette": "b2-28",
        "edit.copyForAI": "m7a-09",
        "judge.next": "m7a-09",
        "judge.previous": "m7a-09",
        "judge.dismiss": "m7a-09",
        "list.extendSelection": "system",
    ]

    // MARK: Table

    private static func entry(
        _ id: String, _ menu: ShellMenu?, _ group: ShortcutGroup?, _ chord: KeyChord?, _ owner: CommandOwner,
        needs: CommandNeed = .none, alternates: [KeyChord] = [], alternateTitle: Bool = false, screen: CommandScreen = .everywhere
    ) -> CommandEntry {
        CommandEntry(
            id: id, menu: menu, group: group, chord: chord, alternates: alternates, owner: owner, needs: needs,
            hasAlternateTitle: alternateTitle, screen: screen
        )
    }

    private static func k(_ character: Character, _ modifiers: KeyChord.Modifiers = []) -> KeyChord {
        KeyChord(.character(character), modifiers)
    }

    private static let cmd: KeyChord.Modifiers = .command
    private static let shiftCmd: KeyChord.Modifiers = [.shift, .command]
    private static let optCmd: KeyChord.Modifiers = [.option, .command]
    private static let ctrlCmd: KeyChord.Modifiers = [.control, .command]

    private static let app: [CommandEntry] = [
        entry("app.about", .app, nil, nil, .system),
        entry("app.checkForUpdates", .app, nil, nil, .m12),
        entry("app.settings", .app, .global, k(",", cmd), .m7c),
        entry("app.installCommandLineTool", .app, nil, nil, .m7a),
        entry("app.pairDevice", .app, nil, nil, .m10),
        entry("app.services", .app, nil, nil, .system),
        entry("app.hideQuit", .app, nil, nil, .system),
    ]

    private static let file: [CommandEntry] = [
        entry("file.newWindow", .file, .global, k("n", cmd), .m7a),
        entry("file.newTab", .file, .global, k("t", cmd), .m7a),
        entry("file.addRepository", .file, .global, k("o", cmd), .m7a),
        // b2-31b: Settings › Repositories on the window's repository. No shortcut: it is reached rarely, and Mail's
        // Accounts has none.
        entry("file.manageRepositories", .file, nil, nil, .m7a),
        entry("file.openQuickly", .file, .global, k("o", shiftCmd), .m7a, needs: .window),
        entry("file.openInNewWindow", .file, .reader, k("o", optCmd), .m6b),
        entry("file.closeTab", .file, .global, k("w", cmd), .system),
        // Preview's and Safari's Print (qa-01, APP-12): prints the document the reader shows. The Mac app draws it.
        entry("file.print", .file, .reader, k("p", cmd), .m6b),
        entry("file.export.briefing", .file, nil, nil, .m7a, needs: .repository),
        entry("file.export.qualityReport", .file, nil, nil, .m13),
        entry("file.export.changeReport", .file, nil, nil, .m7a),
        entry("file.export.capsule", .file, nil, nil, .m7c),
        entry("file.share", .file, nil, nil, .m13),
    ]

    private static let edit: [CommandEntry] = [
        entry("edit.undo", .edit, .triage, k("z", cmd), .system),
        entry("edit.redo", .edit, .triage, k("z", shiftCmd), .system),
        entry("edit.cutCopyPaste", .edit, nil, nil, .system),
        // ⌥⌘C, not ⌘C: ⌘C is the system's Copy and must keep copying the selected text (qa-01, APP-02; Finder's "Copy as
        // Pathname" is on the same chord). Copy Archive Commands moved to ⌃⌘C to make room.
        entry("edit.copyLink", .edit, .lists, k("c", optCmd), .m7a, needs: .linkTarget),
        // The one copy command (pp-19): acts on what is in front (the System page, a decision or idea, a finding or card).
        // P is the focused card's own key for the same thing, listed beside ⇧⌘C.
        entry("edit.copyForAI", .edit, .lists, k("c", shiftCmd), .m7a, alternates: [k("p")]),
        entry("edit.copyArchiveCommands", .edit, .lists, k("c", ctrlCmd), .m7a, needs: .triage),
        // Edit > Change Icon…: the icon of the system that is selected or open (Systems page; the same words as its context menu).
        entry("edit.changeIcon", .edit, nil, nil, .m7a, needs: .screen, screen: .systems),
        // Copies the code block the cursor is in (the reader's responder-chain action `copyCode:`; ENG-12).
        entry("edit.copyCode", .edit, .reader, k("c", [.shift, .option, .command]), .m6b),
        entry("edit.find", .edit, .global, k("f", cmd), .m7a, needs: .find),
        entry("edit.findNext", .edit, .global, k("g", cmd), .m7a, needs: .find),
        entry("edit.findPrevious", .edit, .global, k("g", shiftCmd), .m7a, needs: .find),
        // ⌘E is the Mac chord for Use Selection for Find, but Open in Editor already has it (reader, evidence cards, tooltips):
        // unbound until the lead decides (decisions/b2-34-find.md).
        entry("edit.useSelectionForFind", .edit, nil, nil, .m7a, needs: .find),
        // ⌥⌘F: Mail's and Notes' "go to the search field" (qa-15). It is Find, not the reader's own find bar, so it is
        // enabled only where a toolbar search field is on screen (a list's own field, or the window's Search Repository field).
        entry("edit.focusSearchField", .edit, .global, k("f", optCmd), .m7a, needs: .find),
        // ⇧⌘F: opens the whole-repository search, the same one as ⌘K and the toolbar field (qa-10, qa-15).
        entry("edit.searchRepository", .edit, .global, k("f", shiftCmd), .m7a, needs: .window),
        entry("edit.writingTools", .edit, nil, nil, .system),
    ]

    private static let view: [CommandEntry] = [
        entry("view.lens.build", .view, .global, k("1", ctrlCmd), .m7a, needs: .window),
        entry("view.lens.learn", .view, .global, k("2", ctrlCmd), .m13),
        entry("view.sidebar", .view, .global, k("s", ctrlCmd), .m7a, needs: .window, alternateTitle: true),
        // The narrow list beside an open page (drill-in navigation, nav-02): titled with the page's name, "Show Systems List".
        entry("view.drillList", .view, .global, k("l", ctrlCmd), .m7a, needs: .window, alternateTitle: true),
        entry("view.inspector", .view, .global, k("i", optCmd), .m7a, needs: .window, alternateTitle: true),
        entry("view.reader.rendered", .view, .reader, k("1", optCmd), .m6b, screen: .reader),
        entry("view.reader.source", .view, .reader, k("2", optCmd), .m6b, screen: .reader),
        entry("view.reader.changes", .view, .reader, k("3", optCmd), .m6b, screen: .reader),
        entry("view.reader.claimsLens", .view, .reader, k("k", shiftCmd), .m6b),
        entry("view.reader.style", .view, nil, nil, .m6b),
        entry("view.reader.wrapCode", .view, nil, nil, .m6b),
        entry("view.hypotheses", .view, .global, k("h", shiftCmd), .m7a, needs: .window, alternateTitle: true),
        // View > Show Mark Key (⌥⌘K): brings back "What the marks mean" after it hid itself (ui-02). Help has the same item, with no key.
        entry("view.markKey", .view, .global, k("k", optCmd), .m7a, needs: .screen),
        // Documents: View as (⌥⌘1 to ⌥⌘3, as Finder's View as Icons / List), the filter, and Group by, Sort by, Show summary.
        entry("view.documents.cards", .view, .lists, k("1", optCmd), .m7a, needs: .screen, screen: .documents),
        entry("view.documents.list", .view, .lists, k("2", optCmd), .m7a, needs: .screen, screen: .documents),
        entry("view.documents.folders", .view, .lists, k("3", optCmd), .m7a, needs: .screen, screen: .documents),
        entry("view.documents.attention", .view, nil, nil, .m7a, needs: .screen, screen: .documents),
        entry("view.documents.groupBy", .view, nil, nil, .m7a, needs: .screen, screen: .documents),
        entry("view.documents.sortBy", .view, nil, nil, .m7a, needs: .screen, screen: .documents),
        entry("view.documents.summary", .view, nil, nil, .m7a, needs: .screen, screen: .documents),
        // Systems: View as Gallery, Map, List on the same keys, and View > Category (⌃⌥1 to ⌃⌥6) on every page with categories.
        entry("view.systems.gallery", .view, .lists, k("1", optCmd), .m7a, needs: .screen, screen: .systems),
        entry("view.systems.map", .view, .lists, k("2", optCmd), .m7a, needs: .screen, screen: .systems),
        entry("view.systems.list", .view, .lists, k("3", optCmd), .m7a, needs: .screen, screen: .systems),
        entry("view.category", .view, nil, nil, .m7a, needs: .screen),
        entry("view.decisions.stack", .view, nil, nil, .m7a, needs: .screen, screen: .decisions),
        entry("view.useProfileDefault", .view, nil, nil, .m7a, needs: .screen),
        entry("view.folder.overview", .view, nil, nil, .m7a, needs: .screen, screen: .folder),
        entry("view.folder.files", .view, nil, nil, .m7a, needs: .screen, screen: .folder),
        entry("view.actualSize", .view, .reader, k("0", cmd), .m6b),
        entry("view.zoomIn", .view, .reader, k("+", cmd), .m6b),
        entry("view.zoomOut", .view, .reader, k("-", cmd), .m6b),
        entry("view.fullScreen", .view, nil, nil, .system),
    ]

    /// ⌘1-⌘9 are positional: `go.rowN` opens the Nth row the window's lens shows in its sidebar, whatever it is
    /// (PO decision 2026-11-25, decisions/lead-23-shortcuts-follow-sidebar.md). The menu titles each with the row's name.
    static func goRowID(_ number: Int) -> String { "go.row\(number)" }

    /// The 1-based number of a `go.rowN` id; nil for any other id.
    static func goRowNumber(of id: String) -> Int? {
        id.hasPrefix("go.row") ? Int(id.dropFirst("go.row".count)) : nil
    }

    private static let go: [CommandEntry] = [
        // ⌘K is in the Go menu so the palette is reachable without knowing the key (b2-28; the spec lists it only as a key).
        entry("global.palette", .go, .global, k("k", cmd), .m7a, needs: .window, alternates: [k("p", shiftCmd)]),
        entry("go.back", .go, .global, k("[", cmd), .m7a, needs: .window),
        entry("go.forward", .go, .global, k("]", cmd), .m7a, needs: .window),
        entry("go.up", .go, .global, KeyChord(.upArrow, cmd), .m7a, needs: .window),
        // The reader's previous and next document in the same folder (b2-40). ⌃⌘↑ and ⌃⌘↓, as Xcode's previous and next
        // counterpart: ⌘↓ is already Go to Successor, and ⌥⌘← and ⌥⌘→ are the system's tab keys.
        entry("go.previousDocument", .go, .reader, KeyChord(.upArrow, ctrlCmd), .m7a, needs: .window),
        entry("go.nextDocument", .go, .reader, KeyChord(.downArrow, ctrlCmd), .m7a, needs: .window),
        entry("go.row1", .go, .global, k("1", cmd), .m7a, needs: .window),
        entry("go.row2", .go, .global, k("2", cmd), .m7a, needs: .window),
        entry("go.row3", .go, .global, k("3", cmd), .m7a, needs: .window),
        entry("go.row4", .go, .global, k("4", cmd), .m7a, needs: .window),
        entry("go.row5", .go, .global, k("5", cmd), .m7a, needs: .window),
        entry("go.row6", .go, .global, k("6", cmd), .m7a, needs: .window),
        entry("go.row7", .go, .global, k("7", cmd), .m7a, needs: .window),
        entry("go.row8", .go, .global, k("8", cmd), .m7a, needs: .window),
        entry("go.row9", .go, .global, k("9", cmd), .m7a, needs: .window),
        entry("go.repositoryPage", .go, .global, k("u", shiftCmd), .m7a, needs: .window),
        entry("go.alignment", .go, .reader, k("a", ctrlCmd), .m13),
        entry("go.safeToArchive", .go, nil, nil, .m7a, needs: .window),
        entry("go.notYetInMain", .go, nil, nil, .m7a, needs: .scopePicker),
        entry("go.switchRepository", .go, nil, nil, .m7a, needs: .repository),
        entry("go.switchScope", .go, .global, k("b", shiftCmd), .m7a, needs: .scopePicker),
    ]

    private static let repository: [CommandEntry] = [
        entry("repository.reconcile", .repository, .global, k("r", cmd), .m7a, needs: .repository),
        entry("repository.reconnect", .repository, nil, nil, .m7a, needs: .connection),
        // Pause or resume the daemon's watching of this repository (every repository in "All repositories"), the same
        // switch as the menu bar panel's, for a Mac with no room for the menu bar icon (qa-01, MBX-02).
        entry("repository.pauseWatching", .repository, nil, nil, .m7a, needs: .repository, alternateTitle: true),
        entry("repository.rebuildIndex", .repository, nil, nil, .m7a, needs: .repository),
        entry("repository.understand", .repository, nil, nil, .m7a, needs: .window),
        entry("repository.agentContext", .repository, nil, nil, .m7a, needs: .window),
        entry("repository.whyDidItSayNo", .repository, .global, k("r", shiftCmd), .m7a, needs: .window),
        entry("repository.reviewAgentSession", .repository, nil, nil, .m7a),
        entry("repository.whatIf", .repository, nil, nil, .m13),
        entry("repository.installHooks", .repository, nil, nil, .m8),
        entry("repository.installPrePush", .repository, nil, nil, .m13),
        entry("repository.removeIntegrations", .repository, nil, nil, .m7a, needs: .window),
        entry("repository.exportAnnotations", .repository, nil, nil, .m13),
        entry("repository.revealInFinder", .repository, nil, nil, .m7a, needs: .localRoot),
        entry("repository.openInTerminal", .repository, nil, nil, .m7a, needs: .localRoot),
        entry("repository.settings", .repository, nil, nil, .m7a),
    ]

    private static let document: [CommandEntry] = [
        entry("document.openInEditor", .document, .lists, k("e", cmd), .m6b),
        entry("document.openIn", .document, .lists, k("e", optCmd), .m7b),
        entry("document.showImplementation", .document, .reader, k("j", ctrlCmd), .m6b),
        entry("document.verify", .document, .reader, k("v", shiftCmd), .m6b),
        entry("document.statements", .document, .reader, k("j", shiftCmd), .m6b),
        entry("document.history", .document, .reader, k("y", cmd), .m6b),
        entry("document.compareWith", .document, .reader, k("d", shiftCmd), .m7b),
        entry("document.goToSuccessor", .document, .reader, KeyChord(.downArrow, cmd), .m6b),
        entry("document.markAs", .document, nil, nil, .m7b),
        entry("document.recordRefuted", .document, nil, nil, .m7b),
        entry("document.audit", .document, nil, nil, .m13),
        entry("document.revealInFinder", .document, nil, nil, .m6b),
    ]

    private static let judge: [CommandEntry] = [
        entry("judge.confirm", .judge, .triage, k("c"), .m7a, needs: .triage),
        entry("judge.verifiedCorrect", .judge, .triage, k("v"), .m7a, needs: .triage),
        entry("judge.historical", .judge, .triage, k("h"), .m7a, needs: .triage),
        entry("judge.intentional", .judge, .triage, k("e"), .m7a, needs: .triage),
        entry("judge.intentionalDocument", .judge, .triage, k("e", .option), .m7a, needs: .triage),
        entry("judge.intentionalDocsLikeThis", .judge, .triage, k("e", [.shift, .option]), .m7a, needs: .triage),
        entry("judge.markDocumentHistory", .judge, .triage, k("h", .option), .m7a, needs: .triage),
        entry("judge.dismiss", .judge, .triage, k("x"), .m7a, needs: .triage, alternates: [KeyChord(.delete)]),
        entry("judge.suspected", .judge, .triage, k("s"), .m7a, needs: .triage),
        // The card's other row actions had no menu item (qa-01, APP-05): Mail's Message menu holds every one. The chords are
        // ⌃⌘ + a letter so they work with the focus anywhere (the single letters above belong to the focused card).
        entry("judge.done", .judge, .triage, KeyChord(.returnKey, ctrlCmd), .m7a, needs: .triage),
        entry("judge.snooze", .judge, .triage, k("z", ctrlCmd), .m7a, needs: .triage),
        entry("judge.keep", .judge, .triage, k("k", ctrlCmd), .m7a, needs: .triage),
        entry("judge.markWorkingNotes", .judge, .triage, k("n", ctrlCmd), .m7a, needs: .triage),
        entry("judge.markSupersededBy", .judge, .triage, k("u", ctrlCmd), .m7a, needs: .triage),
        entry("judge.archiveCandidate", .judge, .triage, k("b", ctrlCmd), .m7a, needs: .triage),
        entry("judge.markSessionReviewed", .judge, .triage, k("r", ctrlCmd), .m7a, needs: .triage),
        entry("judge.findingOnly", .judge, .triage, k("o", ctrlCmd), .m7a, needs: .triage),
        entry("judge.why", .judge, .triage, k("?"), .m7a, needs: .triageNavigation),
        entry("judge.next", .judge, .lists, KeyChord(.downArrow), .m7a, needs: .triageNavigation, alternates: [k("j")]),
        entry("judge.previous", .judge, .lists, KeyChord(.upArrow), .m7a, needs: .triageNavigation, alternates: [k("k")]),
    ]

    /// The Proposal menu (4.5.20). Apply Change and Accept are one command with two titles: a change is applied, any other
    /// suggestion is accepted, and the two never show together, so they share ⌘↩ (`hasAlternateTitle` is the Accept title).
    private static let proposal: [CommandEntry] = [
        entry("proposal.apply", .proposal, .triage, KeyChord(.returnKey, cmd), .m7a, needs: .screen, alternateTitle: true, screen: .proposalReview),
        entry("proposal.reject", .proposal, .triage, KeyChord(.delete, cmd), .m7a, needs: .screen, screen: .proposalReview),
        entry("proposal.later", .proposal, .triage, k("l", shiftCmd), .m7a, needs: .screen, screen: .proposalReview),
    ]

    private static let help: [CommandEntry] = [
        // ⇧⌘/ (shown ⇧⌘?) is the Mac's Help chord (qa-01, APP-10).
        entry("help.plumbHelp", .help, .global, k("/", shiftCmd), .m7a),
        entry("help.keyboardShortcuts", .help, nil, nil, .m7a),
        entry("help.markKey", .help, nil, nil, .m7a, needs: .screen),
        entry("help.sendFeedback", .help, nil, nil, .m7a),
        entry("help.howPlumbMeasures", .help, nil, nil, .m7a),
        entry("help.privacy", .help, nil, nil, .m7a),
        entry("help.diagnosticBundle", .help, nil, nil, .m12),
        entry("help.indexInspector", .help, nil, nil, .m12),
        entry("window.standard", .window, nil, nil, .system),
        entry("window.indexingActivity", .window, .global, k("l", optCmd), .system),
    ]

    /// §4.7 rows that have no menu item.
    private static let keysOnly: [CommandEntry] = [
        entry("global.map", nil, .global, k("0", optCmd), .v11),
        entry("list.extendSelection", nil, .lists, KeyChord(.downArrow, .shift), .system, alternates: [KeyChord(.upArrow, .shift)]),
        entry("list.open", nil, .lists, KeyChord(.returnKey), .m7b),
        entry("list.quickLook", nil, .lists, KeyChord(.space), .m7b),
        entry("reader.nextPin", nil, .reader, KeyChord(.downArrow, optCmd), .m6b),
        entry("reader.previousPin", nil, .reader, KeyChord(.upArrow, optCmd), .m6b),
        entry("session.why", .repository, .session, k("d", cmd), .m7a, needs: .window),
        entry("session.previousTurn", .repository, .session, KeyChord(.upArrow, .option), .m7a, needs: .window),
        entry("session.nextTurn", .repository, .session, KeyChord(.downArrow, .option), .m7a, needs: .window),
        entry("map.focusNode", nil, .map, KeyChord(.returnKey, cmd), .v11),
        entry("map.moreHops", nil, .map, k("+"), .v11),
        entry("map.fewerHops", nil, .map, k("-"), .v11),
        entry("map.islands", nil, .map, k("i", shiftCmd), .v11),
        entry("map.zoomIn", nil, .map, k("+", cmd), .v11),
        entry("map.zoomOut", nil, .map, k("-", cmd), .v11),
        entry("map.cycleNodes", nil, .map, KeyChord(.tab), .v11),
    ]
}

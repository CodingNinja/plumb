import AppKit
import PlumbDesign
import SwiftUI

/// The menus of the Mac shell, built from `ShellCommandRegistry` and enabled through `FocusedValues` (APP_DESIGN
/// §4.8): File (New Window, New Tab), Edit (Find, Copy Link, Copy for an AI Assistant / Agent), View (Sidebar, Inspector,
/// AI Suggestions), Go, Repository, Finding and Help. A command owned by the system or a later milestone is not drawn
/// here. Add it to a `WindowGroup` with `.commands { ShellCommands() }`.
public struct ShellCommands: Commands {
    @FocusedValue(\.windowCommandTarget) private var window
    @FocusedValue(\.triageTarget) private var triage
    @FocusedValue(\.repositoryCommandTarget) private var repository
    @FocusedValue(\.scopePickerTarget) private var scopePicker
    @FocusedValue(\.copyLinkTarget) private var linkTarget
    @FocusedValue(\.systemCommandTarget) private var system
    @FocusedValue(\.connectionCommandTarget) private var connection
    @FocusedValue(\.findCommandTarget) private var find
    @Environment(\.openWindow) private var openWindow
    @Environment(\.openSettings) private var openSettings
    /// The stored profile: the Go menu names the pages in its wording and re-words the moment it changes.
    @AppStorage(ProfileDefaults.key) private var profileRaw = UserProfile.fallback.rawValue

    public init() {}

    private var context: CommandContext {
        let openWindow = openWindow
        return CommandContext(
            window: window,
            triage: triage,
            repository: repository,
            scopePicker: scopePicker,
            linkTarget: linkTarget,
            system: system,
            connection: connection,
            find: find,
            host: CommandHost(
                // A new instance: an equal route would only focus the window that already has it.
                openWindow: { openWindow(value: $0.inNewInstance()) },
                openTab: { route in
                    WindowTabbing.open { openWindow(value: route.inNewInstance()) }
                },
                showKeyboardShortcuts: { openWindow(id: KeyboardShortcutsScene.windowID) },
                showSettings: { [openSettings] pane in pane.show(opening: openSettings) }
            )
        )
    }

    public var body: some Commands {
        let _ = RenderLoopGuard.note("ShellCommands")
        CommandGroup(after: .appSettings) {
            item("app.installCommandLineTool")
        }
        Group {
        CommandGroup(replacing: .newItem) {
            item("file.newWindow")
            item("file.newTab")
            Divider()
            item("file.addRepository")
            item("file.manageRepositories")
            Divider()
            item("file.export.briefing")
            item("file.export.changeReport")
            Divider()
            item("file.openQuickly")
        }
        CommandGroup(after: .pasteboard) {
            item("edit.copyLink")
            item("edit.copyForAI")
            item("edit.copyArchiveCommands")
            // Edit > Change Icon…: the selected or open system's icon (design/ideas.drill-in-navigation.md section 7).
            ChangeIconMenuItem()
        }
        }
        // Edit > Find: Find…, Find Next, Find Previous, Use Selection for Find, on whatever is on screen (b2-34).
        CommandGroup(replacing: .textEditing) {
            Menu(CommandText.string("menu.edit.find")) {
                item("edit.find")
                item("edit.findNext")
                item("edit.findPrevious")
                item("edit.useSelectionForFind")
                Divider()
                item("edit.focusSearchField")
            }
            item("edit.searchRepository")
        }
        CommandGroup(replacing: .sidebar) {
            // A menu with one choice is a control that does nothing (qa-01, APP-08): shown when a second lens ships.
            if ShellCommandRegistry.hasSeveralLenses {
                lensMenu
                Divider()
            }
            item("view.sidebar", alternate: context.controlling?.isSidebarVisible ?? true)
            // View > Show Systems List (⌃⌘L), while an item is open: the narrow list of the others beside its page.
            item("view.drillList", alternate: DrillListCommand.isShowing(context), title: DrillListCommand.title(context, register: PageNames.register(profile: profileRaw)))
            item("view.inspector", alternate: context.controlling?.inspectorVisible ?? false)
            item("view.hypotheses", alternate: context.window?.showsHypotheses ?? true)
            // View > Show Mark Key (⌥⌘K): brings back "What the marks mean" after it hid itself (ui-02).
            MarkKeyMenuItems()
            // Documents: View as, Group By, Sort By, Show Summary (decisions/b2-27-document-cards.md).
            DocumentsViewMenuItems()
            SystemsViewMenuItems()
            // View > Stack Replaced Decisions, as Mail's Organize by Conversation (stk-02).
            DecisionsModeMenuItems()
            DecisionsViewMenuItems()
            // View > Use Profile Default: brings back the profile's choice in this window (b2-38).
            ProfileMenuItems()
            // View > Show as Overview / Files: the folder page on screen (b2-40).
            FolderViewMenuItems()
        }
        CommandMenu(CommandText.menuTitle(.go)) {
            item("global.palette")
            Divider()
            item("go.back")
            item("go.forward")
            item("go.up")
            item("go.previousDocument")
            item("go.nextDocument")
            Divider()
            ForEach(Array((context.controlling?.lens ?? LensCatalog.build).numberedSidebarRows.enumerated()), id: \.offset) { offset, destination in
                item(ShellCommandRegistry.goRowID(offset + 1), title: PageNames.string(of: destination, register: PageNames.register(profile: profileRaw), lens: context.controlling?.lens ?? LensCatalog.build))
            }
            Divider()
            item("go.safeToArchive")
            item("go.notYetInMain")
            Divider()
            switchRepositoryMenu
            item("go.switchScope")
        }
        // Proposal: review actions for an agent's suggestion (4.5.20), live while the review sheet is open.
        ProposalMenuItems()
        CommandMenu(CommandText.menuTitle(.repository)) {
            item("repository.understand")
            Divider()
            item("repository.reconcile")
            item("repository.rebuildIndex")
            item("repository.reconnect")
            item("repository.pauseWatching", alternate: repository?.isWatchingPaused ?? false)
            Divider()
            item("repository.agentContext")
            item("repository.removeIntegrations")
            item("repository.whyDidItSayNo")
            Divider()
            item("repository.reviewAgentSession")
            item("session.why")
            item("session.previousTurn")
            item("session.nextTurn")
            Divider()
            item("repository.revealInFinder")
            item("repository.openInTerminal")
            Divider()
            item("repository.settings")
        }
        // The Finding menu (a "Thing to Check" in the plain words), as Mail's Message menu: everything a card's buttons,
        // swipes and keys do, with the keys beside it (qa-01, APP-05, APP-06).
        CommandMenu(CommandText.menuTitle(.judge, register: PageNames.register(profile: profileRaw))) {
            item("judge.why")
            item("judge.next")
            item("judge.previous")
            Divider()
            Menu(CommandText.string("menu.judge.markAs")) {
                markAsItem("judge.confirm")
                markAsItem("judge.verifiedCorrect")
                markAsItem("judge.historical")
                markAsItem("judge.suspected")
                Divider()
                markAsItem("judge.intentional")
                markAsItem("judge.intentionalDocument")
                markAsItem("judge.intentionalDocsLikeThis")
                Divider()
                markAsItem("judge.markWorkingNotes")
                markAsItem("judge.markSupersededBy")
                markAsItem("judge.markDocumentHistory")
            }
            Divider()
            item("judge.done")
            item("judge.snooze")
            item("judge.keep")
            item("judge.archiveCandidate")
            item("judge.markSessionReviewed")
            item("judge.findingOnly")
            Divider()
            item("judge.dismiss")
        }
        CommandGroup(replacing: .help) {
            item("help.plumbHelp")
            item("help.keyboardShortcuts")
            MarkKeyMenuItems(withShortcut: false)
            Divider()
            item("help.howPlumbMeasures")
            item("help.privacy")
            Divider()
            item("help.sendFeedback")
        }
        IndexingActivityCommands()
    }

    /// An item of Finding > Mark As: the entry's short title, the noun the submenu's verb already leads into.
    @ViewBuilder
    private func markAsItem(_ id: String) -> some View {
        item(id, title: ShellCommandRegistry.entry(id).map { CommandText.markAsTitle($0) })
    }

    /// One menu item drawn from its registry entry: title, key equivalent and enablement.
    @ViewBuilder
    private func item(_ id: String, alternate: Bool = false, title: String? = nil) -> some View {
        if let entry = ShellCommandRegistry.entry(id) {
            let context = context
            let register = PageNames.register(profile: profileRaw)
            let enabled = ShellCommandHandlers.isEnabled(id, in: context)
            let button = Button(title ?? CommandText.title(entry, alternate: alternate, register: register)) {
                ShellCommandHandlers.perform(id, in: context)
            }
            .disabled(!enabled)
            .help(CommandText.help(entry, enabled: enabled, register: register))
            if let chord = entry.chord {
                button.keyboardShortcut(chord.keyboardShortcut)
            } else {
                button
            }
        }
    }

    /// View > Lens: Build only until the Learn lens ships (M13).
    private var lensMenu: some View {
        Menu(CommandText.string("menu.view.lens")) {
            let isBuild = context.controlling?.lensID == "build"
            if let entry = ShellCommandRegistry.entry("view.lens.build") {
                Toggle(CommandText.title(entry), isOn: Binding(get: { isBuild }, set: { _ in
                    ShellCommandHandlers.perform(entry.id, in: context)
                }))
                .keyboardShortcut(entry.chord?.keyboardShortcut ?? KeyboardShortcut("1", modifiers: [.control, .command]))
                .disabled(!ShellCommandHandlers.isEnabled(entry.id, in: context))
            }
        }
    }

    /// Go > Switch Repository: All repositories, then every repository the daemon reports.
    private var switchRepositoryMenu: some View {
        let target = repository
        let current = target?.currentRepoID
        return Menu(CommandText.string("cmd.go.switchRepository")) {
            Button(CommandText.string("cmd.go.switchRepository.all")) { target?.select(.all) }
            Divider()
            ForEach(target?.repositories ?? []) { repo in
                Toggle(repo.name, isOn: Binding(get: { repo.id == current }, set: { _ in target?.select(.repo(id: repo.id)) }))
            }
        }
        .disabled(!ShellCommandHandlers.isEnabled("go.switchRepository", in: context))
    }
}

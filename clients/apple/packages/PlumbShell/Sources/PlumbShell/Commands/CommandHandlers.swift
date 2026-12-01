import PlumbClient
import PlumbDesign

/// What one command does and when it is enabled. `perform` is nil only for a submenu whose children act (Switch
/// Repository ▸).
struct CommandHandler {
    let isEnabled: @MainActor (CommandContext) -> Bool
    let perform: (@MainActor (CommandContext) -> Void)?
}

/// The handler of every command M7a owns, keyed by registry id. Commands owned by the system or a later milestone
/// have none (they are absent from the menus).
@MainActor
enum ShellCommandHandlers {
    static func handler(for id: String) -> CommandHandler? {
        table[id]
    }

    static func isEnabled(_ id: String, in context: CommandContext) -> Bool {
        table[id]?.isEnabled(context) ?? false
    }

    /// A new window or tab: where the window is now, on the screen Settings > General says new windows open on.
    private static func newWindowRoute(_ context: CommandContext) -> WindowRoute {
        (context.window?.route ?? WindowRoute(repo: .all)).openingOnStartScreen()
    }

    static func perform(_ id: String, in context: CommandContext) {
        guard let handler = table[id], handler.isEnabled(context) else { return }
        handler.perform?(context)
    }

    private static let manageRepositories = CommandHandler(isEnabled: { _ in true }, perform: { context in
        RepositoriesSelection.request(context.repository?.currentRepoID)
        context.host.showSettings(.repositories)
    })

    private static let table: [String: CommandHandler] = {
        var table: [String: CommandHandler] = [
            "file.newWindow": CommandHandler(isEnabled: { _ in true }, perform: { context in
                context.host.openWindow(newWindowRoute(context))
            }),
            "file.newTab": CommandHandler(isEnabled: { _ in true }, perform: { context in
                context.host.openTab(newWindowRoute(context))
            }),
            // File > Add Repository… (qa-12): the shared flow; the new repository opens in the window that asked.
            "file.addRepository": CommandHandler(isEnabled: { _ in AddRepositoryCoordinator.shared.isAvailable }, perform: { context in
                var opening: (@MainActor (String) -> Void)?
                if let target = context.repository {
                    opening = { (repoID: String) in target.select(.repo(id: repoID)) }
                }
                AddRepositoryCoordinator.shared.begin(opening: opening)
            }),
            // File > Manage Repositories… and Repository > Repository Settings… (b2-31b): Settings › Repositories on
            // the window's repository.
            "file.manageRepositories": manageRepositories,
            "repository.settings": manageRepositories,
            "edit.copyLink": CommandHandler(isEnabled: { $0.linkTarget?.plumbLink != nil }, perform: { context in
                if let link = context.linkTarget?.plumbLink { context.host.copy(link.url.absoluteString) }
            }),
            "edit.find": find(.find),
            "edit.findNext": find(.findNext),
            "edit.findPrevious": find(.findPrevious),
            "edit.useSelectionForFind": find(.useSelectionForFind),
            // Edit > Find > Focus Search Field (⌥⌘F, qa-15): only the toolbar's own fields answer it (a list's, or the window's
            // Search Repository field), never a reader's find bar, which ⌘F reaches.
            "edit.focusSearchField": CommandHandler(
                isEnabled: { $0.find is ListFindTarget }, perform: { context in
                    if context.find is ListFindTarget { context.find?.showFind() }
                }
            ),
            // Edit > Search Repository… (⇧⌘F, qa-15): the palette, empty. Already open, it stays open (a menu item that
            // closed what it names would surprise; ⌘K and the toolbar button are the toggles).
            "edit.searchRepository": CommandHandler(
                isEnabled: { ($0.window as? any PaletteHosting) != nil },
                perform: { context in
                    if let host = context.window as? any PaletteHosting, !host.isPaletteVisible { RepositorySearch.start("", in: host) }
                }
            ),
            "edit.copyForAI": copyForAI,
            "edit.copyArchiveCommands": CommandHandler(
                isEnabled: { $0.findingsCommands?.canCopyArchiveCommands ?? false }, perform: { $0.findingsCommands?.copyArchiveCommands() }
            ),
            "judge.markDocumentHistory": CommandHandler(
                isEnabled: { $0.findingsCommands?.canMarkDocumentsHistorical ?? false }, perform: { $0.findingsCommands?.markDocumentsHistorical() }
            ),
            "view.lens.build": CommandHandler(isEnabled: { $0.controlling != nil }, perform: { $0.controlling?.setLens("build") }),
            "view.sidebar": window { $0.toggleSidebar() },
            "view.drillList": CommandHandler(
                isEnabled: { ($0.window as? any DrillListHosting)?.isDrilledIn ?? false },
                perform: { ($0.window as? any DrillListHosting)?.toggleDrillColumn() }
            ),
            "view.inspector": window { $0.toggleInspector() },
            "view.hypotheses": window { $0.showsHypotheses.toggle() },
            "global.palette": CommandHandler(
                isEnabled: { ($0.window as? any PaletteHosting) != nil },
                perform: { context in
                    if let host = context.window as? any PaletteHosting { host.isPaletteVisible.toggle() }
                }
            ),
            "repository.whyDidItSayNo": CommandHandler(
                isEnabled: { ($0.window as? any RefusalReportHosting)?.canShowRefusalReport ?? false },
                perform: { ($0.window as? any RefusalReportHosting)?.showRefusalReport() }
            ),
            // Repository > Review Agent Session… and the keys inside the review (sr-05).
            "repository.reviewAgentSession": CommandHandler(
                isEnabled: { ($0.window as? any SessionReviewHosting)?.canReviewAgentSession ?? false },
                perform: { ($0.window as? any SessionReviewHosting)?.reviewAgentSession() }
            ),
            "session.why": CommandHandler(
                isEnabled: { ($0.window as? any SessionReviewHosting)?.canExplainSessionTurn ?? false },
                perform: { ($0.window as? any SessionReviewHosting)?.explainSessionTurn() }
            ),
            "session.previousTurn": CommandHandler(
                isEnabled: { ($0.window as? any SessionReviewHosting)?.canGoToPreviousSessionTurn ?? false },
                perform: { ($0.window as? any SessionReviewHosting)?.goToPreviousSessionTurn() }
            ),
            "session.nextTurn": CommandHandler(
                isEnabled: { ($0.window as? any SessionReviewHosting)?.canGoToNextSessionTurn ?? false },
                perform: { ($0.window as? any SessionReviewHosting)?.goToNextSessionTurn() }
            ),
            "go.back": CommandHandler(isEnabled: { $0.window?.canGoBack ?? false }, perform: { $0.window?.goBack() }),
            "go.forward": CommandHandler(isEnabled: { $0.window?.canGoForward ?? false }, perform: { $0.window?.goForward() }),
            "go.up": CommandHandler(isEnabled: { $0.window?.canGoUp ?? false }, perform: { $0.window?.goUp() }),
            "go.previousDocument": CommandHandler(
                isEnabled: { ($0.window as? any DocumentNeighbourNavigating)?.canGoToNeighbour(-1) ?? false },
                perform: { ($0.window as? any DocumentNeighbourNavigating)?.goToNeighbour(-1) }
            ),
            "go.nextDocument": CommandHandler(
                isEnabled: { ($0.window as? any DocumentNeighbourNavigating)?.canGoToNeighbour(1) ?? false },
                perform: { ($0.window as? any DocumentNeighbourNavigating)?.goToNeighbour(1) }
            ),
            "go.safeToArchive": destination(.findings(.safeToArchive)),
            "go.notYetInMain": scopePicker,
            "go.switchScope": scopePicker,
            "go.switchRepository": CommandHandler(isEnabled: { !($0.repository?.repositories.isEmpty ?? true) }, perform: nil),
            "repository.reconcile": CommandHandler(isEnabled: { $0.repository?.currentRepoID != nil && $0.repository?.isReconciling == false }, perform: { $0.repository?.reconcileNow() }),
            "repository.rebuildIndex": CommandHandler(isEnabled: { $0.repository?.canRebuild ?? false }, perform: { $0.repository?.requestRebuild() }),
            "repository.reconnect": CommandHandler(isEnabled: { $0.connection?.canReconnect ?? false }, perform: { $0.connection?.reconnectNow() }),
            "repository.revealInFinder": CommandHandler(isEnabled: { $0.repository?.currentLocalRoot != nil }, perform: { $0.repository?.revealInFinder() }),
            "repository.openInTerminal": CommandHandler(isEnabled: { $0.repository?.currentLocalRoot != nil }, perform: { $0.repository?.openInTerminal() }),
            "repository.pauseWatching": CommandHandler(
                isEnabled: { $0.repository?.repositories.isEmpty == false },
                perform: { context in
                    guard let repository = context.repository else { return }
                    repository.setWatching(paused: !repository.isWatchingPaused)
                }
            ),
            // Plumb > Install Command-Line Tool…: the Settings pane that installs it.
            "app.installCommandLineTool": CommandHandler(isEnabled: { _ in true }, perform: { $0.host.showSettings(.agentsAPI) }),
            // File > Open Quickly… (⇧⌘O): the palette, empty, to type a document's name.
            "file.openQuickly": CommandHandler(
                isEnabled: { ($0.window as? any PaletteHosting) != nil },
                perform: { context in
                    if let host = context.window as? any PaletteHosting, !host.isPaletteVisible { RepositorySearch.start("", in: host) }
                }
            ),
            "repository.agentContext": destination(.agentContext),
            "go.repositoryPage": destination(.repository),
            // Repository > Understand This Repository: the Repository page's Briefing (first-run's own way in).
            "repository.understand": destination(.repository),
            // Repository > Remove Plumb's Connections…: the Repository page, on its Integrations tab.
            "repository.removeIntegrations": CommandHandler(
                isEnabled: { context in
                    context.window != nil && (context.controlling?.isAvailable(.repository) ?? true)
                },
                perform: { context in
                    RepositoryPageTabRequest.shared.pending = .integrations
                    context.window?.show(.repository)
                }
            ),
            // File > Export Briefing as Markdown…: saves the briefing the page shows.
            "file.export.briefing": CommandHandler(
                isEnabled: { $0.repository?.currentRepoID != nil && FirstRunCoordinator.shared.canExport },
                perform: { context in
                    guard let id = context.repository?.currentRepoID else { return }
                    let name = context.repository?.repositories.first { $0.id == id }?.name
                    FirstRunCoordinator.shared.exportBriefing(repoID: id, repoName: name)
                }
            ),
            // File > Export Change Report…: saves the Change Report that is open (opened from a Timeline row).
            "file.export.changeReport": CommandHandler(
                isEnabled: { _ in ChangeReportCoordinator.shared.canExport },
                perform: { _ in ChangeReportCoordinator.shared.export() }
            ),
            "help.howPlumbMeasures": CommandHandler(isEnabled: { _ in true }, perform: { $0.host.openURL(HelpLinks.howItWorks) }),
            "help.privacy": CommandHandler(isEnabled: { _ in true }, perform: { $0.host.showSettings(.privacy) }),
            "help.keyboardShortcuts": CommandHandler(isEnabled: { _ in true }, perform: { $0.host.showKeyboardShortcuts() }),
            "help.plumbHelp": CommandHandler(isEnabled: { _ in true }, perform: { $0.host.openURL(HelpLinks.help) }),
            "help.sendFeedback": CommandHandler(isEnabled: { _ in true }, perform: { $0.host.openURL(HelpLinks.feedback()) }),
            "judge.confirm": triage(.confirm, extent: .item),
            "judge.verifiedCorrect": triage(.verifiedCorrect, extent: .item),
            "judge.historical": triage(.historical, extent: .item),
            "judge.intentional": triage(.intentional, extent: .item),
            "judge.intentionalDocument": triage(.intentional, extent: .document),
            "judge.intentionalDocsLikeThis": triage(.intentional, extent: .docsLikeThis),
            "judge.dismiss": triage(.dismiss, extent: .item),
            "judge.suspected": triage(.suspected, extent: .item),
            "judge.done": triage(.done, extent: .item),
            "judge.snooze": triage(.snooze, extent: .item),
            "judge.keep": triage(.keep, extent: .item),
            "judge.markWorkingNotes": triage(.markWorkingNotes, extent: .item),
            "judge.markSupersededBy": triage(.markSupersededBy, extent: .item),
            "judge.archiveCandidate": triage(.archiveCandidate, extent: .item),
            "judge.markSessionReviewed": triage(.markSessionReviewed, extent: .item),
            "judge.findingOnly": triage(.findingOnly, extent: .item),
            "judge.why": CommandHandler(isEnabled: { $0.navigating?.canShowWhy ?? false }, perform: { $0.navigating?.showWhy() }),
            "judge.next": CommandHandler(isEnabled: { $0.navigating?.canMoveNext ?? false }, perform: { $0.navigating?.moveNext() }),
            "judge.previous": CommandHandler(isEnabled: { $0.navigating?.canMovePrevious ?? false }, perform: { $0.navigating?.movePrevious() }),
        ]
        for number in 1 ... 9 {
            table[ShellCommandRegistry.goRowID(number)] = row(number)
        }
        return table
    }()

    /// Edit > Copy for an AI Assistant / Agent (⇧⌘C): acts on what is in front. A page that has something to copy (the
    /// System page's context capsule, a decision's or an idea's brief) answers first; otherwise the focused finding or
    /// Today card copies its fix prompt. Disabled when neither is in front.
    private static let copyForAI = CommandHandler(
        isEnabled: { context in
            (context.system?.canCopyForAI ?? false) || (context.triage?.availableActions.contains(.fixPrompt) ?? false)
        },
        perform: { context in
            if let system = context.system, system.canCopyForAI {
                system.performCopyForAI()
            } else {
                context.triage?.perform(.fixPrompt, extent: .item)
            }
        }
    )

    /// A Finding or Edit item that sends `action` to the focused card, enabled only while the card offers it.
    private static func triage(_ action: TodayAction, extent: JudgmentExtent) -> CommandHandler {
        CommandHandler(
            isEnabled: { $0.triage?.availableActions.contains(action) ?? false },
            perform: { $0.triage?.perform(action, extent: extent) }
        )
    }

    /// An Edit > Find item: acts on the reader text or list search field on screen, disabled when there is none.
    private static func find(_ command: FindCommand) -> CommandHandler {
        CommandHandler(isEnabled: { command.isEnabled(for: $0.find) }, perform: { command.perform(on: $0.find) })
    }

    private static func window(_ body: @escaping @MainActor (any WindowCommandTarget) -> Void) -> CommandHandler {
        CommandHandler(isEnabled: { $0.window != nil }, perform: { context in context.window.map(body) })
    }

    /// ⌘`number`: the Nth row of the window's lens. Disabled (so it does nothing) when the lens shows fewer rows.
    private static func row(_ number: Int) -> CommandHandler {
        func target(_ context: CommandContext) -> SidebarDestination? {
            context.controlling?.lens.numberedSidebarRows[safe: number - 1]
        }
        return CommandHandler(
            isEnabled: { context in
                guard let destination = target(context) else { return false }
                return context.controlling?.isAvailable(destination) ?? false
            },
            perform: { context in target(context).map { context.window?.show($0) } }
        )
    }

    private static func destination(_ destination: SidebarDestination) -> CommandHandler {
        CommandHandler(
            isEnabled: { context in
                context.window != nil && (context.controlling?.isAvailable(destination) ?? true)
            },
            perform: { $0.window?.show(destination) }
        )
    }

    private static let scopePicker = CommandHandler(
        isEnabled: { $0.scopePicker?.canOpenPicker ?? false },
        perform: { $0.scopePicker?.openPicker() }
    )
}

extension Array {
    subscript(safe index: Int) -> Element? { indices.contains(index) ? self[index] : nil }
}

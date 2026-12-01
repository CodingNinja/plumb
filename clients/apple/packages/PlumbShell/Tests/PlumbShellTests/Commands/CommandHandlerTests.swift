import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization
import Testing

@MainActor
private final class FakeTriage: TriageNavigating {
    var availableActions: [TodayAction]
    var performed: [(TodayAction, JudgmentExtent)] = []
    var canShowWhy = true
    var canMoveNext = true
    var canMovePrevious = false
    var moves: [String] = []

    init(_ actions: [TodayAction]) { availableActions = actions }

    func perform(_ action: TodayAction, extent: JudgmentExtent) { performed.append((action, extent)) }
    func showWhy() { moves.append("why") }
    func moveNext() { moves.append("next") }
    func movePrevious() { moves.append("previous") }
}

/// A target that offers actions but cannot navigate.
@MainActor
private final class PlainTriage: TriageTarget {
    var availableActions: [TodayAction] = [.confirm]
    func perform(_: TodayAction, extent _: JudgmentExtent) {}
}

@MainActor
private final class FakeLink: CopyLinkTarget {
    var plumbLink: PlumbLink?
    init(_ link: PlumbLink?) { plumbLink = link }
}

@MainActor
private final class FakeRepos: RepositoryCommandTarget {
    var repositories = [RepositoryChoice(id: "a", name: "A")]
    var currentRepoID: String?
    var currentLocalRoot: URL?
    var isReconciling = false
    var reconcileError: ShellError?
    var calls: [String] = []
    var isWatchingPaused = false
    func setWatching(paused: Bool) { calls.append("watching \(paused)"); isWatchingPaused = paused }
    func select(_ selection: RepoSelection) { calls.append("select \(selection)") }
    func reconcileNow() { calls.append("reconcile") }
    func revealInFinder() { calls.append("reveal") }
    func openInTerminal() { calls.append("terminal") }
}

@MainActor
private final class FakePicker: ScopePickerTarget {
    var canOpenPicker = true
    var opened = 0
    func openPicker() { opened += 1 }
}

@MainActor
private final class Host {
    var windows: [WindowRoute] = []
    var tabs: [WindowRoute] = []
    var copied: [String] = []
    var shortcuts = 0
    var opened: [URL] = []

    var value: CommandHost {
        CommandHost(
            openWindow: { [self] in windows.append($0) },
            openTab: { [self] in tabs.append($0) },
            showKeyboardShortcuts: { [self] in shortcuts += 1 },
            copy: { [self] in copied.append($0) },
            openURL: { [self] in opened.append($0) }
        )
    }
}

@MainActor
private func windowModel(_ route: WindowRoute) -> WindowModel {
    WindowModel(route: route, defaults: UserDefaults(suiteName: "plumb.commands.tests.\(UUID().uuidString)") ?? .standard)
}

private let judgeIDs = [
    "judge.confirm", "judge.verifiedCorrect", "judge.historical", "judge.intentional", "judge.intentionalDocument",
    "judge.intentionalDocsLikeThis", "judge.dismiss", "judge.suspected", "judge.why", "judge.next", "judge.previous",
]

@MainActor
@Suite("Shell command handlers")
struct CommandHandlerTests {
    private func enabledJudge(_ context: CommandContext) -> Set<String> {
        Set(judgeIDs.filter { ShellCommandHandlers.isEnabled($0, in: context) })
    }

    @Test("with no focused card every Judge item and Copy Fix Prompt is disabled")
    func noCardNoJudge() {
        let context = CommandContext(host: Host().value)
        #expect(enabledJudge(context).isEmpty)
        #expect(!ShellCommandHandlers.isEnabled("edit.copyForAI", in: context))
    }

    @Test("with a focused card exactly the items its target allows are enabled")
    func cardEnablesItsActions() {
        let card = FakeTriage([.confirm, .historical, .intentional, .dismiss, .fixPrompt])
        let context = CommandContext(triage: card, host: Host().value)
        #expect(enabledJudge(context) == [
            "judge.confirm", "judge.historical", "judge.intentional", "judge.intentionalDocument",
            "judge.intentionalDocsLikeThis", "judge.dismiss", "judge.why", "judge.next",
        ])
        #expect(ShellCommandHandlers.isEnabled("edit.copyForAI", in: context))
        #expect(!ShellCommandHandlers.isEnabled("judge.verifiedCorrect", in: context))
        #expect(!ShellCommandHandlers.isEnabled("judge.suspected", in: context))
    }

    @Test("a target that cannot navigate leaves Why, Next and Previous disabled")
    func plainTargetCannotNavigate() {
        let context = CommandContext(triage: PlainTriage(), host: Host().value)
        #expect(enabledJudge(context) == ["judge.confirm"])
    }

    @Test("each Judge item performs its action with its extent")
    func judgePerforms() {
        let card = FakeTriage([.confirm, .verifiedCorrect, .historical, .intentional, .dismiss, .suspected, .fixPrompt])
        let context = CommandContext(triage: card, host: Host().value)
        for id in judgeIDs + ["edit.copyForAI"] { ShellCommandHandlers.perform(id, in: context) }
        let performed = card.performed.map { "\($0.0.rawValue) \($0.1.rawValue)" }
        #expect(performed == [
            "confirm item", "verified_correct item", "historical item", "intentional item", "intentional document",
            "intentional docs_like_this", "dismiss item", "suspected item", "fix_prompt item",
        ])
        #expect(card.moves == ["why", "next"])
    }

    @Test("a disabled item does nothing when performed")
    func disabledIsInert() {
        let card = FakeTriage([.confirm])
        let context = CommandContext(triage: card, host: Host().value)
        ShellCommandHandlers.perform("judge.dismiss", in: context)
        ShellCommandHandlers.perform("judge.previous", in: context)
        #expect(card.performed.isEmpty && card.moves.isEmpty)
    }

    @Test("Go: Back, Forward and Up follow the window, ⌘1 to ⌘9 show the rows")
    func goNavigation() {
        let model = windowModel(WindowRoute(repo: .repo(id: "r1")))
        let context = CommandContext(window: model, host: Host().value)
        #expect(!ShellCommandHandlers.isEnabled("go.back", in: context))
        // The Build lens shows eight rows (Agent Context is a lens of Agents, pp-12), so ⌘9 has no row and does nothing.
        let rows = LensCatalog.build.numberedSidebarRows
        for number in 1 ... 9 {
            let before = model.destination
            ShellCommandHandlers.perform("go.row\(number)", in: context)
            if number <= rows.count {
                #expect(model.destination == rows[number - 1])
            } else {
                #expect(!ShellCommandHandlers.isEnabled("go.row\(number)", in: context) && model.destination == before)
            }
        }
        ShellCommandHandlers.perform("go.safeToArchive", in: context)
        #expect(model.destination == .findings(.safeToArchive))
        #expect(ShellCommandHandlers.isEnabled("go.up", in: context))
        ShellCommandHandlers.perform("go.up", in: context)
        #expect(model.destination == .findings(nil))
        #expect(ShellCommandHandlers.isEnabled("go.back", in: context))
        ShellCommandHandlers.perform("go.back", in: context)
        #expect(model.destination == .findings(.safeToArchive))
        ShellCommandHandlers.perform("go.forward", in: context)
        #expect(model.destination == .findings(nil))
    }

    @Test("in All repositories only Today is enabled, and without a window nothing is")
    func allRepositories() {
        let model = windowModel(WindowRoute(repo: .all))
        let context = CommandContext(window: model, host: Host().value)
        #expect(ShellCommandHandlers.isEnabled("go.row1", in: context))
        for id in ["go.row2", "go.row9", "go.safeToArchive"] { #expect(!ShellCommandHandlers.isEnabled(id, in: context)) }
        let none = CommandContext(host: Host().value)
        for id in ["go.row1", "go.back", "view.sidebar", "view.inspector", "view.hypotheses", "view.lens.build"] {
            #expect(!ShellCommandHandlers.isEnabled(id, in: none), "\(id)")
        }
    }

    @Test("View: sidebar, inspector, hypotheses and the Build lens act on the window")
    func viewCommands() {
        let model = windowModel(WindowRoute(repo: .repo(id: "r1")))
        let context = CommandContext(window: model, host: Host().value)
        #expect(model.showsHypotheses)
        ShellCommandHandlers.perform("view.hypotheses", in: context)
        #expect(!model.showsHypotheses)
        #expect(!model.inspectorVisible)
        ShellCommandHandlers.perform("view.inspector", in: context)
        #expect(model.inspectorVisible)
        #expect(model.isSidebarVisible)
        ShellCommandHandlers.perform("view.sidebar", in: context)
        #expect(!model.isSidebarVisible)
        ShellCommandHandlers.perform("view.lens.build", in: context)
        #expect(model.lensID == "build")
    }

    @Test("File: New Window and New Tab open the current route, or All repositories without a window")
    func fileCommands() {
        let host = Host()
        let route = WindowRoute(repo: .repo(id: "r1"), destination: .decisions)
        let context = CommandContext(window: windowModel(route), host: host.value)
        ShellCommandHandlers.perform("file.newWindow", in: context)
        ShellCommandHandlers.perform("file.newTab", in: context)
        let bare = CommandContext(host: host.value)
        ShellCommandHandlers.perform("file.newWindow", in: bare)
        // A new window or tab opens where this one is (same repository and branch) on the start screen Settings says
        // (ee7f14b3 b2-23), not on the page the person is reading.
        let opened = route.openingOnStartScreen()
        #expect(opened.repo == route.repo && opened.scope == route.scope)
        #expect(host.windows == [opened, WindowRoute(repo: .all)])
        #expect(host.tabs == [opened])
        ShellCommandHandlers.perform("help.keyboardShortcuts", in: bare)
        #expect(host.shortcuts == 1)
    }

    @Test("every card action has a Finding menu item that sends it, and only while the card offers it (qa-01, APP-05)")
    func rowActionsHaveMenuItems() {
        let pairs: [(String, TodayAction)] = [
            ("judge.done", .done), ("judge.snooze", .snooze), ("judge.keep", .keep), ("judge.markWorkingNotes", .markWorkingNotes),
            ("judge.markSupersededBy", .markSupersededBy), ("judge.archiveCandidate", .archiveCandidate),
            ("judge.markSessionReviewed", .markSessionReviewed), ("judge.findingOnly", .findingOnly),
        ]
        let none = CommandContext(triage: FakeTriage([.confirm]), host: Host().value)
        let card = FakeTriage(pairs.map(\.1))
        let context = CommandContext(triage: card, host: Host().value)
        for (id, _) in pairs {
            #expect(!ShellCommandHandlers.isEnabled(id, in: none), "\(id)")
            #expect(ShellCommandHandlers.isEnabled(id, in: context), "\(id)")
            ShellCommandHandlers.perform(id, in: context)
        }
        #expect(card.performed.map(\.0) == pairs.map(\.1))
        #expect(card.performed.allSatisfy { $0.1 == .item })
    }

    @Test("Help: Plumb Help opens the help page, Send Feedback… opens a mail with the versions and nothing else (qa-01, APP-10)")
    func helpItems() {
        let host = Host()
        let context = CommandContext(host: host.value)
        ShellCommandHandlers.perform("help.plumbHelp", in: context)
        ShellCommandHandlers.perform("help.sendFeedback", in: context)
        #expect(host.opened.first == HelpLinks.help)
        let mail = host.opened.last?.absoluteString ?? ""
        #expect(mail.hasPrefix("mailto:\(HelpLinks.feedbackAddress)?subject="))
        #expect(mail.contains("macOS"))
    }

    @Test("Pause Watching is off with no repository, and flips between pause and resume (qa-01, MBX-02)")
    func pauseWatching() {
        let repos = FakeRepos()
        let context = CommandContext(repository: repos, host: Host().value)
        #expect(ShellCommandHandlers.isEnabled("repository.pauseWatching", in: context))
        ShellCommandHandlers.perform("repository.pauseWatching", in: context)
        ShellCommandHandlers.perform("repository.pauseWatching", in: context)
        #expect(repos.calls == ["watching true", "watching false"])
        repos.repositories = []
        #expect(!ShellCommandHandlers.isEnabled("repository.pauseWatching", in: context))
        #expect(!ShellCommandHandlers.isEnabled("repository.pauseWatching", in: CommandContext(host: Host().value)))
    }

    @Test("Copy Link copies the plumb:// link of the focused object, and is disabled without one")
    func copyLink() {
        let host = Host()
        #expect(!ShellCommandHandlers.isEnabled("edit.copyLink", in: CommandContext(host: host.value)))
        #expect(!ShellCommandHandlers.isEnabled("edit.copyLink", in: CommandContext(linkTarget: FakeLink(nil), host: host.value)))
        let link = PlumbLink(target: .finding(repoID: "r1", fingerprint: "fp1"))
        let context = CommandContext(linkTarget: FakeLink(link), host: host.value)
        ShellCommandHandlers.perform("edit.copyLink", in: context)
        #expect(host.copied == ["plumb://repo/r1/finding/fp1"])
    }

    @Test("Switch Scope and Not Yet in Main open the picker; All repositories has none")
    func scopePicker() {
        let picker = FakePicker()
        let context = CommandContext(scopePicker: picker, host: Host().value)
        ShellCommandHandlers.perform("go.switchScope", in: context)
        ShellCommandHandlers.perform("go.notYetInMain", in: context)
        #expect(picker.opened == 2)
        picker.canOpenPicker = false
        #expect(!ShellCommandHandlers.isEnabled("go.switchScope", in: context))
        #expect(!ShellCommandHandlers.isEnabled("go.switchScope", in: CommandContext(host: Host().value)))
    }

    @Test("Repository: Reconcile needs a repository, Reveal and Terminal need a local root")
    func repositoryCommands() {
        let repos = FakeRepos()
        let context = CommandContext(repository: repos, host: Host().value)
        #expect(ShellCommandHandlers.isEnabled("go.switchRepository", in: context))
        #expect(ShellCommandHandlers.handler(for: "go.switchRepository")?.perform == nil)
        for id in ["repository.reconcile", "repository.revealInFinder", "repository.openInTerminal"] {
            #expect(!ShellCommandHandlers.isEnabled(id, in: context), "\(id)")
        }
        repos.currentRepoID = "a"
        #expect(ShellCommandHandlers.isEnabled("repository.reconcile", in: context))
        repos.isReconciling = true
        #expect(!ShellCommandHandlers.isEnabled("repository.reconcile", in: context))
        repos.isReconciling = false
        #expect(!ShellCommandHandlers.isEnabled("repository.revealInFinder", in: context))
        repos.currentLocalRoot = URL(fileURLWithPath: "/tmp/a")
        for id in ["repository.reconcile", "repository.revealInFinder", "repository.openInTerminal"] {
            ShellCommandHandlers.perform(id, in: context)
        }
        #expect(repos.calls == ["reconcile", "reveal", "terminal"])
    }
}

@MainActor
@Suite("RepositoryCommandModel")
struct RepositoryCommandModelTests {
    private func eventually(_ condition: @MainActor () -> Bool) async -> Bool {
        let deadline = ContinuousClock.now + .seconds(30)
        while ContinuousClock.now < deadline {
            if condition() { return true }
            try? await Task.sleep(for: .milliseconds(10))
        }
        return condition()
    }

    @Test("Reconcile Now sends repos.reconcile with an idempotency key; each choice gets a new key")
    func reconcileSendsOneKeyPerIntent() async throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate())
        backend.stubReconcile(ReconcileResult(jobID: "j-1"))
        let window = windowModel(WindowRoute(repo: .repo(id: "r_9776797959db")))
        let sidebar = SidebarModel(window: window, backend: backend)
        let counter = Mutex(0)
        let model = RepositoryCommandModel(
            sidebar: sidebar, backend: backend, writeMeta: WriteMetaFactory(makeID: { counter.withLock { $0 += 1; return "id\($0)" } }),
            folders: LocalFolderOpening(reveal: { _ in }, openInTerminal: { _ in })
        )
        #expect(model.currentRepoID == "r_9776797959db")
        model.reconcileNow()
        #expect(await eventually { !model.isReconciling && backend.writes.count == 1 })
        model.reconcileNow()
        #expect(await eventually { !model.isReconciling && backend.writes.count == 2 })
        let keys = backend.writes.compactMap { write -> String? in
            if case let .reposReconcile(params) = write { params.meta.idempotencyKey } else { nil }
        }
        #expect(keys.count == 2 && keys[0] != keys[1])
        #expect(model.error == nil)
    }

    @Test("a failed reconcile is published as reconcileError and cleared by the next attempt")
    func reconcileFailureIsPublished() async throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate())
        let window = windowModel(WindowRoute(repo: .repo(id: "r_9776797959db")))
        let model = RepositoryCommandModel(sidebar: SidebarModel(window: window, backend: backend), backend: backend)
        model.reconcileNow()
        #expect(await eventually { !model.isReconciling && model.reconcileError != nil })
        backend.stubReconcile(ReconcileResult(jobID: "j-2"))
        model.reconcileNow()
        #expect(await eventually { !model.isReconciling && backend.writes.count == 2 })
        #expect(model.reconcileError == nil)
    }

    @Test("setWatching pauses the window's repository with its own key, and everything in All repositories")
    func setWatchingScopes() async throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate())
        let one = RepositoryCommandModel(
            sidebar: SidebarModel(window: windowModel(WindowRoute(repo: .repo(id: "r_9776797959db"))), backend: backend), backend: backend)
        one.setWatching(paused: true)
        let all = RepositoryCommandModel(sidebar: SidebarModel(window: windowModel(WindowRoute(repo: .all)), backend: backend), backend: backend)
        all.setWatching(paused: false)
        #expect(await eventually { backend.writes.count == 2 })
        let sent = backend.writes.compactMap { write -> (String?, Bool)? in
            if case let .reposSetWatching(params) = write { (params.repoID, params.paused) } else { nil }
        }
        #expect(sent.contains { $0.0 == "r_9776797959db" && $0.1 })
        #expect(sent.contains { $0.0 == nil && !$0.1 })
    }

    @Test("in All repositories Reconcile Now does nothing and select changes the window")
    func allRepositories() throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate())
        let window = windowModel(WindowRoute(repo: .all))
        let model = RepositoryCommandModel(sidebar: SidebarModel(window: window, backend: backend), backend: backend)
        model.reconcileNow()
        #expect(backend.writes.isEmpty && model.currentLocalRoot == nil)
        model.select(.repo(id: "r_9776797959db"))
        #expect(model.currentRepoID == "r_9776797959db")
    }
}

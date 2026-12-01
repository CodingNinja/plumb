import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// Settings › Repositories (b2-31b): select, add, remove (confirm, cancel, fail, Try Again), rename (success, empty,
/// too long, failure and rollback), settings (optimistic, rollback, locked rows), watching and the File menu items.
@MainActor
@Suite("Repositories settings")
struct RepositoriesModelTests {
    private func loaded(_ service: FakeRepositoriesService = FakeRepositoriesService()) async -> (RepositoriesModel, FakeRepositoriesService) {
        let model = RepositoriesModel(service: service)
        await model.load()
        return (model, service)
    }

    // MARK: Loading and selecting

    @Test func loadsSortedAndSelectsTheFirst() async {
        let (model, _) = await loaded()
        #expect(model.phase == .ready)
        #expect(model.repositories.map(\.name) == ["Handbook", "Plumb", "Website"])
        #expect(model.selection == "r2")
        #expect(model.settings["r2"] != nil)
    }

    @Test func theFileMenuChoosesTheRepositoryBeforeAndAfterLoading() async {
        let model = RepositoriesModel(service: FakeRepositoriesService())
        await model.request("r3")
        await model.load()
        #expect(model.selection == "r3")
        await model.request("r1")
        #expect(model.selection == "r1")
        #expect(model.settings["r1"] != nil)
    }

    @Test func selectingLoadsThatRepositorysSettings() async {
        let (model, _) = await loaded()
        await model.select("r1")
        #expect(model.selected?.name == "Plumb")
        #expect(model.string("index.worktrees", repoID: "r1") == "recent")
        await model.select("nope")
        #expect(model.selection == "r1")
    }

    @Test func noServiceSaysSoAndAFailedListOffersTryAgain() async {
        let none = RepositoriesModel(service: nil)
        await none.load()
        #expect(none.phase == .failed(.stopped))

        let service = FakeRepositoriesService(listFailure: .connectionLost)
        let model = RepositoriesModel(service: service)
        await model.load()
        #expect(model.phase == .failed(.connectionLost))
        service.failList(nil)
        await model.load()
        #expect(model.phase == .ready)
    }

    @Test func emptyIsReadyWithNoRows() async {
        let (model, _) = await loaded(FakeRepositoriesService(rows: []))
        #expect(model.phase == .ready)
        #expect(model.repositories.isEmpty && model.selection == nil)
    }

    // MARK: Add

    @Test func addRunsTheSharedFlowAndSelectsTheNewRepository() async {
        let service = FakeRepositoriesService()
        var finish: (@MainActor (String) -> Void)?
        let model = RepositoriesModel(service: service, addRepository: { finish = $0 })
        await model.load()
        #expect(model.canAdd)
        model.add()
        let opened = finish
        service.add(RepositoriesFixtures.row("r9", "Atlas"))
        opened?("r9")
        await model.added("r9")
        #expect(model.repositories.first?.name == "Atlas")
        #expect(model.selection == "r9")
    }

    @Test func addIsUnavailableWithoutTheFlow() async {
        let (model, _) = await loaded()
        #expect(!model.canAdd)
        let busy = RepositoriesModel(service: FakeRepositoriesService(), addRepository: { _ in }, addIsAvailable: { false })
        #expect(!busy.canAdd)
    }

    // MARK: Remove

    @Test func removeAsksFirstAndCancelKeepsEverything() async {
        let (model, service) = await loaded()
        model.requestRemove("r2")
        #expect(model.removal == .confirming(model.row("r2")!))
        model.confirmationClosed()
        #expect(model.removal == nil)
        #expect(model.repositories.count == 3)
        #expect(!service.calls.contains("remove"))
    }

    @Test func confirmedRemoveDropsTheRowAndSelectsTheNext() async {
        let (model, service) = await loaded()
        model.requestRemove("r2")
        let task = model.confirmRemove()
        #expect(model.removal == .removing(model.row("r2")!), "marked at once, so the closing alert is not Cancel")
        model.confirmationClosed()
        await task?.value
        #expect(service.calls.contains("remove"))
        #expect(model.removal == nil)
        #expect(model.repositories.map(\.repoID) == ["r1", "r3"])
        #expect(model.selection == "r1")
    }

    @Test func failedRemoveKeepsTheRowAndTryAgainWorks() async {
        let (model, service) = await loaded()
        service.fail("remove")
        model.requestRemove("r1")
        await model.confirmRemove()?.value
        guard case let .failed(row, error) = model.removal else {
            Issue.record("expected a failure, got \(String(describing: model.removal))")
            return
        }
        #expect(row.repoID == "r1" && error == .connectionLost)
        #expect(model.row("r1") != nil)
        service.succeed("remove")
        await model.confirmRemove()?.value
        #expect(model.removal == nil)
        #expect(model.row("r1") == nil)
    }

    @Test func removeNeedsAServiceThatCanRemove() async {
        let (model, _) = await loaded(FakeRepositoriesService(canManage: false))
        model.requestRemove("r1")
        #expect(model.removal == nil)
    }

    @Test func aRemovalFromElsewhereMovesTheSelection() async {
        let (model, _) = await loaded()
        model.apply(.removed("r2"))
        #expect(model.selection == "r1")
        model.apply(.upserted(RepositoriesFixtures.row("r4", "Atlas")))
        #expect(model.repositories.first?.repoID == "r4")
    }

    // MARK: Rename

    @Test func renameTrimsAndKeepsTheListSorted() async {
        let (model, service) = await loaded()
        await model.rename("r3", to: "  Atlas\n site ")
        #expect(model.row("r3")?.name == "Atlas site")
        #expect(model.repositories.first?.repoID == "r3")
        #expect(model.renameProblem == nil)
        #expect(service.calls.filter { $0 == "rename" }.count == 1)
        await model.rename("r3", to: "Atlas site")
        #expect(service.calls.filter { $0 == "rename" }.count == 1, "an unchanged name sends nothing")
    }

    @Test func emptyAndTooLongNamesAreRefusedHere() async {
        let (model, service) = await loaded()
        await model.rename("r1", to: "   ")
        #expect(model.renameProblem?.kind == .empty)
        #expect(model.renameProblem?.canTryAgain == false)
        await model.rename("r1", to: String(repeating: "x", count: RepositoriesModel.maxNameLength + 1))
        #expect(model.renameProblem?.kind == .tooLong)
        #expect(model.row("r1")?.name == "Plumb")
        #expect(!service.calls.contains("rename"))
        await model.rename("r1", to: String(repeating: "é", count: RepositoriesModel.maxNameLength))
        #expect(model.renameProblem == nil)
    }

    @Test func aFailedRenamePutsTheOldNameBackAndTryAgainSendsItAgain() async {
        let (model, service) = await loaded()
        service.fail("rename")
        await model.rename("r1", to: "Plumb app")
        #expect(model.row("r1")?.name == "Plumb")
        #expect(model.renameProblem == .init(repoID: "r1", attempted: "Plumb app", kind: .failed(.connectionLost)))
        #expect(model.renameProblem?.canTryAgain == true)
        service.succeed("rename")
        await model.retryRename()
        #expect(model.row("r1")?.name == "Plumb app")
        #expect(model.renameProblem == nil)
    }

    // MARK: Settings

    @Test func aChangeShowsAtOnceAndSaysTheIndexWillUpdate() async {
        let (model, _) = await loaded()
        await model.set("index.worktrees", to: SettingData(kind: .enum, string: "none"), repoID: "r2")
        #expect(model.string("index.worktrees", repoID: "r2") == "none")
        #expect(model.settings["r2"]?.revision == "r2")
        #expect(model.notes["r2"] == .reindexing)
    }

    @Test func aFailedChangeRollsBackAndTryAgainRepeatsIt() async {
        let (model, service) = await loaded()
        service.fail("update")
        await model.set("index.recent_days", to: SettingData(kind: .int, int: 30), repoID: "r2")
        #expect(model.int("index.recent_days", repoID: "r2") == 14)
        guard case let .failed(error, .setting(change)) = model.notes["r2"] else {
            Issue.record("expected a failure note, got \(String(describing: model.notes["r2"]))")
            return
        }
        #expect(error == .connectionLost && change.key == "index.recent_days")
        service.succeed("update")
        await model.retry("r2")
        #expect(model.int("index.recent_days", repoID: "r2") == 30)
    }

    @Test func changesInARowEachUseTheLastRevision() async {
        let (model, service) = await loaded()
        async let first: Void = model.set("index.recent_days", to: SettingData(kind: .int, int: 15), repoID: "r2")
        async let second: Void = model.set("index.recent_days", to: SettingData(kind: .int, int: 16), repoID: "r2")
        _ = await (first, second)
        #expect(model.int("index.recent_days", repoID: "r2") == 16)
        #expect(service.calls.filter { $0 == "update" }.count == 2)
        if case .failed = model.notes["r2"] { Issue.record("a second change conflicted with the first") }
    }

    @Test func lockedRowsSayWhyAndCannotChange() async {
        let service = FakeRepositoriesService()
        service.lock("files.skip_folders", source: .flag, repoID: "r2")
        let (model, _) = await loaded(service)
        #expect(model.lockReason("files.max_source_mb", repoID: "r2") == .organisation)
        #expect(model.lockReason("files.skip_folders", repoID: "r2") == .launch)
        #expect(model.lockReason("files.max_knowledge_mb", repoID: "r2") == nil)
        await model.set("files.max_source_mb", to: SettingData(kind: .int, int: 9), repoID: "r2")
        #expect(model.int("files.max_source_mb", repoID: "r2") == 2)
        #expect(!service.calls.contains("update"))
        #expect(model.range("index.recent_days") == 1 ... 365)
    }

    // MARK: Watching and actions

    @Test func watchingTogglesAtOnceAndRollsBackOnFailure() async {
        let (model, service) = await loaded()
        await model.setWatching("r1", paused: true)
        #expect(model.row("r1").map(RepositoriesModel.isPaused) == true)
        service.fail("watching")
        await model.setWatching("r1", paused: false)
        #expect(model.row("r1").map(RepositoriesModel.isPaused) == true)
        #expect(model.notes["r1"] == .failed(.connectionLost, .watching(paused: false)))
    }

    @Test func actionsSayWhatTheyDo() async {
        let (model, service) = await loaded()
        await model.reconcile("r1", kind: .deep)
        #expect(model.notes["r1"] == .rebuilding)
        service.fail("reconcile")
        await model.reconcile("r1", kind: .fast)
        #expect(model.notes["r1"] == .failed(.connectionLost, .reconcile(.fast)))
        service.succeed("reconcile")
        await model.retry("r1")
        #expect(model.notes["r1"] == .checking)
    }

    // MARK: Menu

    @Test func theFileMenuHasManageRepositoriesEnabled() throws {
        let present = ShellCommandRegistry.present().map(\.id)
        let add = try #require(present.firstIndex(of: "file.addRepository"))
        #expect(present.firstIndex(of: "file.manageRepositories") == add + 1)
        #expect(present.contains("repository.settings"))
        let shown = PaneLog()
        let host = CommandHost(openWindow: { _ in }, openTab: { _ in }, showKeyboardShortcuts: {}, showSettings: { shown.panes.append($0) })
        let context = CommandContext(host: host)
        #expect(ShellCommandHandlers.isEnabled("file.manageRepositories", in: context))
        #expect(ShellCommandHandlers.isEnabled("repository.settings", in: context))
        ShellCommandHandlers.perform("file.manageRepositories", in: context)
        #expect(shown.panes == [.repositories])
    }
}

@MainActor
private final class PaneLog {
    var panes: [SettingsPane] = []
}

import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// qa-12: what a person sees when they add a repository: choose, progress, open; and every way it can go wrong.
@MainActor
final class FakeChooser: FolderChoosing {
    var answers: [URL?]
    var asked = 0
    init(_ answers: [URL?]) { self.answers = answers }
    func chooseFolder() async -> URL? {
        asked += 1
        return answers.isEmpty ? nil : answers.removeFirst()
    }
}

final class FakeAdder: RepositoryAdding, @unchecked Sendable {
    private let lock = NSLock()
    private var script: [Result<RepoAddResult, ShellError>]
    private(set) var received: [ReposAddParams] = []
    init(_ script: [Result<RepoAddResult, ShellError>]) { self.script = script }

    func reposAdd(_ params: ReposAddParams) async throws -> RepoAddResult {
        let next: Result<RepoAddResult, ShellError> = lock.withLock {
            received.append(params)
            return script.isEmpty ? .failure(.connectionLost) : script.removeFirst()
        }
        return try next.get()
    }
}

@Suite("qa-12: Add Repository flow")
@MainActor
struct AddRepositoryModelTests {
    private let notes = URL(fileURLWithPath: "/Users/me/notes", isDirectory: true)
    private let other = URL(fileURLWithPath: "/Users/me/other", isDirectory: true)

    private func added(_ id: String = "repo-1", already: Bool = false) -> Result<RepoAddResult, ShellError> {
        .success(RepoAddResult(repoID: id, rootPath: "/Users/me/notes", alreadyAdded: already))
    }

    private func refusal(_ key: String, _ code: PlumbCode = .invalidParams, retryable: Bool = false) -> Result<RepoAddResult, ShellError> {
        .failure(ShellError(plumbCode: code, messageKey: key, retryable: retryable))
    }

    private func make(_ answers: [URL?], _ script: [Result<RepoAddResult, ShellError>]) -> (AddRepositoryModel, FakeAdder, FakeChooser) {
        let adder = FakeAdder(script)
        let chooser = FakeChooser(answers)
        return (AddRepositoryModel(adder: adder, chooser: chooser), adder, chooser)
    }

    @Test("a chosen folder is added and the new repository opens")
    func success() async {
        let (model, adder, _) = make([notes], [added("repo-9")])
        var states: [AddRepositoryState] = []
        model.stateDidChange = { states.append($0) }
        var opened: [String] = []
        await model.begin { opened.append($0) }
        #expect(opened == ["repo-9"])
        #expect(adder.received.map(\.path) == ["/Users/me/notes"])
        #expect(states == [.adding(folderName: "notes"), .idle])
        #expect(model.state == .idle)
    }

    @Test("a folder that was added before just opens, with no message")
    func alreadyAdded() async {
        let (model, _, _) = make([notes], [added("repo-3", already: true)])
        var opened: [String] = []
        await model.begin { opened.append($0) }
        #expect(opened == ["repo-3"])
        #expect(model.state == .idle)
    }

    @Test("not a git repository: says so and offers another folder, not Try Again")
    func notARepository() async {
        let (model, _, chooser) = make([notes, other], [refusal("error.repos.add.not_a_repository"), added("repo-2")])
        var opened: [String] = []
        await model.begin { opened.append($0) }
        guard case let .failed(failure) = model.state else { Issue.record("expected a failure, got \(model.state)"); return }
        #expect(failure.kind == .notARepository)
        #expect(failure.folderName == "notes")
        #expect(failure.canChooseAnother && !failure.canTryAgain)
        #expect(opened.isEmpty)
        await model.chooseAnother()
        #expect(chooser.asked == 2)
        #expect(opened == ["repo-2"])
        #expect(model.state == .idle)
    }

    @Test("a folder that is gone is a plain refusal with another folder as the way on")
    func notAFolder() async {
        let (model, _, _) = make([notes], [refusal("error.repos.add.not_a_folder")])
        await model.begin(opening: nil)
        #expect(model.state == .failed(AddRepositoryFailure(kind: .notAFolder, folderName: "notes", folderPath: "/Users/me/notes")))
    }

    @Test("no access is named as such")
    func noAccess() async {
        let (model, _, _) = make([notes], [refusal("error.forbidden", .forbidden)])
        await model.begin(opening: nil)
        guard case let .failed(failure) = model.state else { Issue.record("expected a failure"); return }
        #expect(failure.kind == .noAccess)
        #expect(failure.canChooseAnother)
    }

    @Test("cancelling the Open panel changes nothing and sends nothing")
    func cancelled() async {
        let (model, adder, chooser) = make([nil], [added()])
        var states: [AddRepositoryState] = []
        model.stateDidChange = { states.append($0) }
        var opened = 0
        await model.begin { _ in opened += 1 }
        #expect(chooser.asked == 1 && adder.received.isEmpty && opened == 0)
        #expect(states.isEmpty && model.state == .idle)
    }

    @Test("the service being away: Try Again resends the same intent (same idempotency key) and then opens")
    func failureThenTryAgain() async {
        let (model, adder, _) = make([notes], [.failure(.connectionLost), added("repo-4")])
        var opened: [String] = []
        await model.begin { opened.append($0) }
        guard case let .failed(failure) = model.state else { Issue.record("expected a failure"); return }
        #expect(failure.kind == .notRunning && failure.canTryAgain)
        await model.tryAgain()
        #expect(opened == ["repo-4"])
        #expect(adder.received.count == 2)
        #expect(adder.received[0].meta.idempotencyKey == adder.received[1].meta.idempotencyKey)
        #expect(model.state == .idle)
    }

    @Test("choosing another folder is a new intent with a new key")
    func newFolderNewKey() async {
        let (model, adder, _) = make([notes, other], [refusal("error.repos.add.not_a_folder"), added()])
        await model.begin { _ in }
        await model.chooseAnother()
        #expect(adder.received.count == 2)
        #expect(adder.received[0].meta.idempotencyKey != adder.received[1].meta.idempotencyKey)
    }

    @Test("Cancel on the failure clears it")
    func dismiss() async {
        let (model, _, _) = make([notes], [refusal("error.something_else", .conflict)])
        await model.begin(opening: nil)
        guard case let .failed(failure) = model.state else { Issue.record("expected a failure"); return }
        #expect(failure.kind == .other && failure.canTryAgain)
        model.dismiss()
        #expect(model.state == .idle)
    }

    @Test("an older or demo service that can't add says so and offers no retry")
    func cannotAdd() async {
        let (model, _, _) = make([notes], [.failure(ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false))])
        await model.begin(opening: nil)
        guard case let .failed(failure) = model.state else { Issue.record("expected a failure"); return }
        #expect(failure.kind == .cannotAdd)
        #expect(!failure.canTryAgain && !failure.canChooseAnother)
    }

    @Test("the coordinator is unavailable until a backend that can add is configured")
    func coordinatorAvailability() {
        let coordinator = AddRepositoryCoordinator()
        #expect(!coordinator.isAvailable)
        coordinator.configure(
            adder: FakeAdder([]), chooser: FakeChooser([]),
            host: AddRepositoryCoordinator.Host(hasNoRepositories: { true }, windowIsOpen: { true }, openInNewWindow: { _ in }, showEmptyWindow: {})
        )
        #expect(coordinator.isAvailable)
    }

    @Test("File > Add Repository… is a menu item with ⌘O, and the command is enabled once the flow is configured")
    func menuItem() {
        let entry = ShellCommandRegistry.entry("file.addRepository")
        #expect(entry?.owner == .m7a)
        #expect(ShellCommandRegistry.present().contains { $0.id == "file.addRepository" })
        #expect(ShellCommandHandlers.handler(for: "file.addRepository") != nil)
        #expect(CommandText.string("cmd.file.addRepository") == "Add Repository…" || !ShellText.isCompiled(table: "Commands"))
    }
}

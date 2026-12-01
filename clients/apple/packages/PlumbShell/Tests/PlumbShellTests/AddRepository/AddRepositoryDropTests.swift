import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// qa-12b: which window shows a new repository, which drags are accepted, and several folders added in turn.
@Suite("qa-12b: Add Repository by drop, and where it opens")
@MainActor
struct AddRepositoryDropTests {
    private typealias Rule = AddRepositoryWindowRule

    @Test("from an empty window the repository opens in that same window")
    func emptyWindowStaysPut() {
        #expect(Rule.placement(from: .window, hasNoRepositories: true, windowIsOpen: true) == .thisWindow)
    }

    @Test("from a window that already shows something the repository gets a new window")
    func busyWindowGetsANewOne() {
        #expect(Rule.placement(from: .window, hasNoRepositories: false, windowIsOpen: true) == .newWindow)
    }

    @Test("from the menu bar, Dock menu or Dock drop an empty window is reused")
    func outsideReusesEmptyWindow() {
        #expect(Rule.placement(from: .outsideWindow, hasNoRepositories: true, windowIsOpen: true) == .existingEmptyWindow)
    }

    @Test("from outside with no empty window (repositories exist, or no window is open) a new window opens, never two")
    func outsideOtherwiseNewWindow() {
        #expect(Rule.placement(from: .outsideWindow, hasNoRepositories: false, windowIsOpen: true) == .newWindow)
        #expect(Rule.placement(from: .outsideWindow, hasNoRepositories: true, windowIsOpen: false) == .newWindow)
        #expect(Rule.placement(from: .outsideWindow, hasNoRepositories: false, windowIsOpen: false) == .newWindow)
    }

    private let folder = URL(fileURLWithPath: "/Users/me/notes", isDirectory: true)
    private let otherFolder = URL(fileURLWithPath: "/Users/me/code", isDirectory: true)
    private let file = URL(fileURLWithPath: "/Users/me/todo.txt")
    private func isFolder(_ url: URL) -> Bool { url.path.hasSuffix("notes") || url.path.hasSuffix("code") }

    @Test("a folder is accepted")
    func folderAccepted() {
        #expect(AddRepositoryDrop.verdict(for: [folder], isFolder: isFolder) == .accept([folder]))
    }

    @Test("a file is refused")
    func fileRefused() {
        #expect(AddRepositoryDrop.verdict(for: [file], isFolder: isFolder) == .refuse)
    }

    @Test("several folders are all accepted, in order")
    func severalFolders() {
        #expect(AddRepositoryDrop.verdict(for: [folder, otherFolder], isFolder: isFolder) == .accept([folder, otherFolder]))
    }

    @Test("a mix of a folder and a file is refused whole, not half-ignored")
    func mixedRefused() {
        #expect(AddRepositoryDrop.verdict(for: [folder, file], isFolder: isFolder) == .refuse)
    }

    @Test("an empty drag and a web address are refused")
    func emptyAndWebRefused() {
        #expect(AddRepositoryDrop.verdict(for: [], isFolder: isFolder) == .refuse)
        #expect(AddRepositoryDrop.verdict(for: [URL(string: "https://example.com/notes")!], isFolder: { _ in true }) == .refuse)
    }

    @Test("the real folder check says yes to a folder on disk and no to a file")
    func realFolderCheck() throws {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("qa12b-\(UUID().uuidString)", isDirectory: true)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }
        let plain = dir.appendingPathComponent("a.txt")
        try Data("x".utf8).write(to: plain)
        #expect(AddRepositoryDrop.verdict(for: [dir]) == .accept([dir]))
        #expect(AddRepositoryDrop.verdict(for: [plain]) == .refuse)
    }

    private func make(_ script: [Result<RepoAddResult, ShellError>]) -> (AddRepositoryModel, FakeAdder) {
        let adder = FakeAdder(script)
        return (AddRepositoryModel(adder: adder, chooser: FakeChooser([])), adder)
    }

    private func ok(_ id: String) -> Result<RepoAddResult, ShellError> { .success(RepoAddResult(repoID: id, rootPath: "/x", alreadyAdded: false)) }

    @Test("several dropped folders are added in turn and only the first opens")
    func severalAddedFirstOpens() async {
        let (model, adder) = make([ok("r1"), ok("r2"), ok("r3")])
        var opened: [String] = []
        await model.add(folders: [folder, otherFolder, URL(fileURLWithPath: "/Users/me/third")]) { opened.append($0) }
        #expect(adder.received.map(\.path) == ["/Users/me/notes", "/Users/me/code", "/Users/me/third"])
        #expect(opened == ["r1"])
        #expect(model.state == .idle)
    }

    @Test("a failure in the middle shows its sheet; skipping it carries on with the rest")
    func failureThenRest() async {
        let (model, adder) = make([.failure(ShellError(plumbCode: .invalidParams, messageKey: "error.repos.add.not_a_folder", retryable: false)), ok("r2")])
        var opened: [String] = []
        await model.add(folders: [folder, otherFolder]) { opened.append($0) }
        guard case .failed = model.state else { Issue.record("expected a failure"); return }
        #expect(adder.received.count == 1 && model.hasPending)
        model.dismiss()
        // The rest is added by a task the dismissal starts: wait for it to finish (a deadline, not a timing check).
        for _ in 0 ..< 300 where model.state != .idle || opened.isEmpty { try? await Task.sleep(for: .milliseconds(10)) }
        #expect(adder.received.map(\.path) == ["/Users/me/notes", "/Users/me/code"])
        #expect(opened == ["r2"])
        #expect(model.state == .idle)
    }

    @Test("folders that arrive while an add runs join it")
    func enqueueJoins() async {
        let (model, adder) = make([ok("r1"), ok("r2")])
        var opened: [String] = []
        var joined = false
        let extra = otherFolder
        model.stateDidChange = { [unowned model] state in
            if case .adding = state, !joined { joined = true; model.enqueue([extra]) }
        }
        await model.add(folders: [folder]) { opened.append($0) }
        #expect(adder.received.count == 2)
        #expect(opened == ["r1"])
    }
}

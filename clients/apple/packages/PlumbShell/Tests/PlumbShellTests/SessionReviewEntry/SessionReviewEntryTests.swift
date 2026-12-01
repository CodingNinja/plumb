import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

private let meta = ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)

private struct StubDiscovery: SessionDiscoveryBackend {
    var result: Result<SessionsDiscoverResult, ShellError>
    func sessionsDiscover(_ params: SessionsDiscoverParams) async throws -> SessionsDiscoverResult { try result.get() }
}

private func file(_ id: String, imported: Bool = false) -> DiscoveredTranscript {
    DiscoveredTranscript(path: "/home/me/.claude/projects/x/\(id).jsonl", modifiedAt: Date(timeIntervalSince1970: 100), size: 2048, imported: imported)
}

@MainActor
private func entry(_ result: Result<SessionsDiscoverResult, ShellError>, repo: String? = "r1") -> SessionReviewEntryModel {
    SessionReviewEntryModel(backend: StubDiscovery(result: result), currentRepoID: { repo })
}

@MainActor
private func settle(_ model: SessionReviewEntryModel) async {
    for _ in 0 ..< 200 {
        if case .picking(let picker) = model.phase, case .loading = picker.listing { await Task.yield(); continue }
        if case .picking = model.phase { return }
        if case .reviewing = model.phase { return }
        await Task.yield()
    }
}

@MainActor
@Suite("SessionReviewEntry")
struct SessionReviewEntryTests {
    @Test func onlyOneJsonlFileIsAcceptedOnDrop() {
        let a = URL(fileURLWithPath: "/tmp/a.jsonl"), b = URL(fileURLWithPath: "/tmp/b.JSONL"), c = URL(fileURLWithPath: "/tmp/c.txt")
        #expect(SessionReviewEntryModel.acceptsDrop([a]))
        #expect(SessionReviewEntryModel.acceptsDrop([b]))
        #expect(!SessionReviewEntryModel.acceptsDrop([c]))
        #expect(!SessionReviewEntryModel.acceptsDrop([a, b]))
        #expect(!SessionReviewEntryModel.acceptsDrop([]))
        #expect(!SessionReviewEntryModel.acceptsDrop([URL(string: "https://example.com/a.jsonl")!]))
    }

    @Test func settingOffSaysSoAndStillOffersAFile() async {
        let model = entry(.success(SessionsDiscoverResult(enabled: false, files: [], meta: meta)))
        model.begin()
        await settle(model)
        guard case let .picking(picker) = model.phase, case .off = picker.listing else { Issue.record("expected the off state"); return }
        #expect(picker.repoID == "r1")
    }

    @Test func settingOnListsTheRecentSessions() async {
        let model = entry(.success(SessionsDiscoverResult(enabled: true, files: [file("a"), file("b", imported: true)], meta: meta)))
        model.begin()
        await settle(model)
        guard case let .picking(picker) = model.phase, case let .ready(files) = picker.listing else { Issue.record("expected a list"); return }
        #expect(files.count == 2 && files[1].imported)
    }

    @Test func noRecentSessionsIsItsOwnState() async {
        let model = entry(.success(SessionsDiscoverResult(enabled: true, files: [], meta: meta)))
        model.begin()
        await settle(model)
        guard case let .picking(picker) = model.phase, case .none = picker.listing else { Issue.record("expected none"); return }
    }

    @Test func aFailureKeepsThePickerAndCanBeRetried() async {
        let error = ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true)
        let model = entry(.failure(error))
        model.begin()
        await settle(model)
        guard case let .picking(picker) = model.phase, case .failed = picker.listing else { Issue.record("expected failed"); return }
    }

    @Test func aSessionWithAFindableFileOpensItsReviewDirectly() async {
        let model = entry(.success(SessionsDiscoverResult(enabled: true, files: [file("other"), file("sess-1")], meta: meta)))
        model.begin(sessionID: "sess-1", repoID: "r1")
        await settle(model)
        guard case let .reviewing(review) = model.phase else { Issue.record("expected a review"); return }
        #expect(review.repoID == "r1")
        #expect(model.review === review)
    }

    @Test func aSessionWithoutAFileAsksForOne() async {
        let model = entry(.success(SessionsDiscoverResult(enabled: true, files: [file("other")], meta: meta)))
        model.begin(sessionID: "sess-1", repoID: "r1")
        await settle(model)
        guard case let .picking(picker) = model.phase else { Issue.record("expected the picker"); return }
        #expect(picker.note == .sessionFileNotFound)
        #expect(!SessionReviewEntryText.note(.sessionFileNotFound).isEmpty)
    }

    @Test func aSessionWhenDiscoveryIsOffAsksForTheFile() async {
        let model = entry(.success(SessionsDiscoverResult(enabled: false, files: [], meta: meta)))
        model.begin(sessionID: "sess-1", repoID: "r1")
        await settle(model)
        guard case let .picking(picker) = model.phase, case .off = picker.listing else { Issue.record("expected off"); return }
        #expect(picker.note == .sessionFileNotFound)
    }

    @Test func droppingASessionFileOpensItsReview() {
        let model = entry(.success(SessionsDiscoverResult(enabled: false, files: [], meta: meta)))
        #expect(model.drop([URL(fileURLWithPath: "/tmp/s.jsonl")]))
        #expect(model.review?.repoID == "r1")
        #expect(model.isPresented)
        model.close()
        #expect(!model.isPresented)
    }

    @Test func droppingTheWrongThingOrWithoutARepositoryDoesNothing() {
        let model = entry(.success(SessionsDiscoverResult(enabled: false, files: [], meta: meta)))
        #expect(!model.drop([URL(fileURLWithPath: "/tmp/notes.md")]))
        #expect(!model.isPresented)
        let none = entry(.success(SessionsDiscoverResult(enabled: false, files: [], meta: meta)), repo: nil)
        #expect(!none.drop([URL(fileURLWithPath: "/tmp/s.jsonl")]))
        #expect(none.dropRefusal([URL(fileURLWithPath: "/tmp/s.jsonl")]) == SessionReviewEntryText.dropNeedsRepo)
        #expect(none.dropRefusal([URL(fileURLWithPath: "/tmp/notes.md")]) == nil)
        #expect(model.dropRefusal([URL(fileURLWithPath: "/tmp/s.jsonl")]) == nil)
        #expect(!none.canStart)
        none.begin()
        #expect(!none.isPresented)
    }

    @Test func theSessionIdIsTheFileName() {
        #expect(SessionReviewEntryModel.sessionID(ofFile: "/a/b/1234-abcd.jsonl") == "1234-abcd")
    }

    @Test func commandsAreOffUntilAReviewIsOpen() {
        let model = entry(.success(SessionsDiscoverResult(enabled: false, files: [], meta: meta)))
        #expect(!model.canExplain && !model.canGoPrevious && !model.canGoNext)
    }

    @Test func theCommandsAreRegisteredWithWordsAndKeys() throws {
        for (id, chord) in [("repository.reviewAgentSession", nil), ("session.why", "⌘D"), ("session.previousTurn", "⌥↑"), ("session.nextTurn", "⌥↓")] {
            let entry = try #require(ShellCommandRegistry.entry(id))
            #expect(entry.owner == .m7a && entry.menu == .repository)
            #expect(entry.chord?.display == chord)
            #expect(ShellCommandHandlers.handler(for: id) != nil)
        }
    }
}

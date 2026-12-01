import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// A plumbd stand-in that records what the screen sends.
private actor FakeCurator: CuratorBackend {
    let list: [CuratorSuggestion]
    private(set) var decided: [CuratorDecideParams] = []
    private(set) var undone: [String] = []

    init(_ list: [CuratorSuggestion]) { self.list = list }

    func curatorSuggestions(_ params: CuratorSuggestionsParams) async throws -> CuratorSuggestionsResult {
        CuratorSuggestionsResult(suggestions: list)
    }

    func curatorDecide(_ params: CuratorDecideParams) async throws -> CuratorDecideResult {
        decided.append(params)
        return CuratorDecideResult(receipt: "r\(decided.count)")
    }

    func curatorUndo(_ params: CuratorUndoParams) async throws { undone.append(params.receipt) }
}

private func suggestion(_ id: String, _ subject: String, verdict: CuratorVerdict = .change, removes: Bool = false) -> CuratorSuggestion {
    CuratorSuggestion(
        id: id, kind: "doc.system", system: CuratorRef(id: "system:weather", name: "Weather"),
        subject: CuratorRef(id: "doc:\(id)", name: subject), shows: "Not sure which system \(subject) belongs to.",
        verdict: verdict, target: verdict == .notSure || removes ? nil : CuratorRef(id: "system:weather", name: "Weather"),
        confidence: 0.8, evidence: verdict == .notSure ? [] : [CuratorEvidence(ref: "file:\(subject)#L3", quote: "Weather reads the radar")],
        flags: removes ? [CuratorSuggestion.removesFlag] : []
    )
}

@MainActor
@Suite("Check Plumb's Guesses")
struct CuratorModelTests {
    @Test func nothingChangesUntilAcceptAndOneUndoReversesIt() async throws {
        let backend = FakeCurator([suggestion("a", "radar.md"), suggestion("b", "wind.md"), suggestion("c", "notes.md", verdict: .notSure)])
        let model = CuratorModel(repoID: "repo", backend: backend)
        await model.load()
        #expect(model.phase == .ready)
        #expect(model.groups.count == 1)
        #expect(model.selected != nil, "the first suggestion is selected, ready for the keyboard")
        model.select("a")
        #expect(await backend.decided.isEmpty, "loading and choosing never write")
        #expect(!CuratorText.suggestion(try #require(model.selectedSuggestion)).hasPrefix("curator."), "the card speaks in words")
        await model.accept()
        let sent = await backend.decided
        #expect(sent.count == 1)
        #expect(sent[0].decisions == [CuratorDecision(suggestionID: "a", action: .accept)])
        #expect(sent[0].bulk == false)
        #expect(!model.pending.contains { $0.id == "a" })
        #expect(model.selected != nil && model.selected != "a", "moves on to the next, as Mail does")

        await model.undo()
        #expect(await backend.undone == ["r1"])
        #expect(model.pending.contains { $0.id == "a" })
        #expect(model.selected == "a")
        #expect(!model.canUndo)

        // A "not sure" has no answer to accept; Edit gives one, and Not This puts it away.
        model.select("c")
        #expect(!model.canAccept)
        await model.acceptEdited(answer: "", nothing: true)
        #expect(await backend.decided.last?.decisions == [CuratorDecision(suggestionID: "c", action: .accept, answer: CuratorDecision.none)])
    }

    @Test func acceptAllIsOneBulkStepThatLeavesUnsureAndRemovalsForThePerson() async throws {
        let backend = FakeCurator([
            suggestion("a", "radar.md"), suggestion("b", "wind.md"),
            suggestion("c", "notes.md", verdict: .notSure), suggestion("d", "old.md", removes: true),
        ])
        let model = CuratorModel(repoID: "repo", backend: backend)
        await model.load()
        let group = try #require(model.groups.first)
        #expect(Set(group.bulkPlan.accepting) == ["a", "b"])
        #expect(group.bulkPlan.notSure == 1)
        #expect(group.bulkPlan.removing == 1)

        await model.acceptAll(in: group.id)
        let sent = try #require(await backend.decided.first)
        #expect(sent.bulk)
        #expect(Set(sent.decisions.map(\.suggestionID)) == ["a", "b"])
        #expect(Set(model.pending.map(\.id)) == ["c", "d"])

        await model.undo()
        #expect(model.pending.count == 4, "one undo brings back the whole group")
    }

    @Test func aServiceWithoutTheCuratorSaysSo() async {
        let model = CuratorModel(repoID: "repo", backend: 0)
        await model.load()
        #expect(model.phase == .unavailable)
    }
}

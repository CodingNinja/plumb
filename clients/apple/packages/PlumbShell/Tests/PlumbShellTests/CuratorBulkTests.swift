import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

private actor FakeBulk: CuratorBackend, CuratorRewriteBackend {
    let list: [CuratorSuggestion]
    private(set) var decided: [CuratorDecideParams] = []
    private(set) var undone: [String] = []
    private(set) var proposed = 0

    init(_ list: [CuratorSuggestion]) { self.list = list }

    func curatorSuggestions(_ params: CuratorSuggestionsParams) async throws -> CuratorSuggestionsResult {
        CuratorSuggestionsResult(suggestions: list)
    }

    func curatorDecide(_ params: CuratorDecideParams) async throws -> CuratorDecideResult {
        decided.append(params)
        return CuratorDecideResult(receipt: "r\(decided.count)")
    }

    func curatorUndo(_ params: CuratorUndoParams) async throws { undone.append(params.receipt) }
    func curatorRewritesPending(_ params: CuratorRewriteParams) async throws -> Int { 2 }
    func curatorProposeRewrites(_ params: CuratorRewriteParams) async throws -> Int { proposed += 1; return 2 }
}

private func sug(_ id: String, notSure: Bool = false, removes: Bool = false) -> CuratorSuggestion {
    CuratorSuggestion(
        id: id, kind: "doc.system", system: CuratorRef(id: "system:weather", name: "Weather"),
        subject: CuratorRef(id: "doc:\(id)", name: "\(id).md"), shows: "", verdict: notSure ? .notSure : .change,
        target: notSure || removes ? nil : CuratorRef(id: "system:weather", name: "Weather"), confidence: 0.8,
        evidence: notSure ? [] : [CuratorEvidence(ref: "file:a#L1", quote: "Weather reads the radar")],
        flags: removes ? [CuratorSuggestion.removesFlag] : []
    )
}

@MainActor
@Suite("Fix Everything")
struct CuratorBulkTests {
    @Test func theSheetCountsFirstThenOneBulkStepAndOneUndo() async throws {
        let backend = FakeBulk([sug("a"), sug("b"), sug("c", notSure: true), sug("d", removes: true)])
        let model = CuratorModel(repoID: "repo", backend: backend)
        await model.load()
        await model.refreshRewrites()
        let plan = model.fixEverythingPlan
        #expect(plan.accepting == ["a", "b"] && plan.notSure == 1 && plan.removing == 1 && plan.rewrites == 2)
        #expect(await backend.decided.isEmpty, "showing the sheet's counts changes nothing")
        await model.fixEverything()
        let sent = await backend.decided
        #expect(sent.count == 1 && sent[0].bulk && sent[0].decisions.count == 2, "one bulk step")
        #expect(await backend.proposed == 1 && model.proposedRewrites == 2, "rewrites are proposed together, not written")
        #expect(model.pending.map(\.id) == ["c", "d"], "not sure stays")
        await model.undo()
        #expect(await backend.undone == ["r1"] && model.pending.count == 4, "one undo brings everything back")
    }
}

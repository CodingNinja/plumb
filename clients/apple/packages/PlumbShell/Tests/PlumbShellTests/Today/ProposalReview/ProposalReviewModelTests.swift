import Foundation
import PlumbClient
@testable import PlumbShell
import Synchronization
import Testing

/// A review backend over an in-memory queue; records every write and can fail the next one.
final class ProposalTestBackend: ProposalReviewBackend, Sendable {
    struct State {
        var proposals: [Proposal]
        var writes: [(method: String, id: String, key: String, reason: String?)] = []
        var failNext: ShellError?
    }

    let state: Mutex<State>
    static let meta = ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)

    init(_ proposals: [Proposal]) { state = Mutex(State(proposals: proposals)) }

    var writes: [(method: String, id: String, key: String, reason: String?)] { state.withLock { $0.writes } }
    func failNext(_ error: ShellError) { state.withLock { $0.failNext = error } }

    func proposalsList(_ params: ProposalsListParams) async throws -> ProposalsListResult {
        let all = state.withLock { $0.proposals }.filter { params.statuses?.contains($0.status) ?? true }
        return ProposalsListResult(
            proposals: all, pending: Int64(all.filter { $0.status == .pending }.count), nextCursor: nil, meta: Self.meta
        )
    }

    func proposalsGet(_ params: ProposalsGetParams) async throws -> ProposalResult {
        guard var found = state.withLock({ $0.proposals }).first(where: { $0.proposalID == params.proposalID }) else {
            throw ShellError(plumbCode: .notFound, messageKey: "error.not_found", retryable: false)
        }
        found.patch = found.kind == .change ? "--- a/x\n+++ b/x\n@@ -1 +1 @@\n-old\n+new\n" : nil
        return ProposalResult(proposal: found, meta: Self.meta)
    }

    func proposalsAccept(_ params: ProposalsAcceptParams) async throws -> ProposalReviewResult {
        try decide("accept", params.proposalID, params.meta, nil, to: .accepted)
    }

    func proposalsReject(_ params: ProposalsRejectParams) async throws -> ProposalReviewResult {
        try decide("reject", params.proposalID, params.meta, params.reason, to: .rejected)
    }

    func proposalsDefer(_ params: ProposalsDeferParams) async throws -> ProposalReviewResult {
        try decide("defer", params.proposalID, params.meta, params.reason, to: .deferred)
    }

    func proposalsApply(_ params: ProposalsApplyParams) async throws -> ProposalReviewResult {
        try decide("apply", params.proposalID, params.meta, nil, to: .applied)
    }

    private func decide(_ method: String, _ id: String, _ meta: WriteMeta, _ reason: String?, to status: ProposalStatus) throws -> ProposalReviewResult {
        try state.withLock { state in
            state.writes.append((method, id, meta.idempotencyKey, reason))
            if let error = state.failNext {
                state.failNext = nil
                throw error
            }
            guard let index = state.proposals.firstIndex(where: { $0.proposalID == id }) else {
                throw ShellError(plumbCode: .notFound, messageKey: "error.not_found", retryable: false)
            }
            state.proposals[index].status = status
            state.proposals[index].decisionReason = reason
            let result = ProposalReviewResult(proposal: state.proposals[index], appliedPath: status == .applied ? "/r/docs/a.md" : nil)
            if status != .deferred { state.proposals.remove(at: index) }
            return result
        }
    }
}

func testProposal(_ id: String, kind: ProposalKind = .change, status: ProposalStatus = .pending, minutesAgo: Double = 0) -> Proposal {
    Proposal(
        proposalID: id, kind: kind, status: status, title: "Proposal \(id)", rationale: "Because", path: "docs/a.md",
        createdAt: Date(timeIntervalSince1970: 1_000_000 - minutesAgo * 60), appliesCleanly: status == .pending,
        authorityWarnings: [], priorMatches: [], refutedMatches: [],
        canApply: kind == .change && status == .pending, canAccept: kind != .change, canUndo: false
    )
}

@MainActor
struct ProposalReviewModelTests {
    private func model(_ backend: ProposalTestBackend, copied: (@MainActor (String) -> Void)? = nil) -> ProposalReviewModel {
        ProposalReviewModel(repoID: "r1", reviewBackend: backend, copy: copied ?? { _ in })
    }

    @Test func opensWithTheNewestWaitingProposalAndCountsOnlyWaitingOnes() async {
        let backend = ProposalTestBackend([
            testProposal("p1"), testProposal("p2", status: .outdated, minutesAgo: 5), testProposal("p3", status: .deferred, minutesAgo: 9),
        ])
        let model = model(backend)
        await model.open()
        #expect(model.phase == .ready)
        #expect(model.waitingCount == 2)
        #expect(model.waiting.map(\.proposalID) == ["p1", "p2"])
        #expect(model.setAside.map(\.proposalID) == ["p3"])
        #expect(model.selectedID == "p1")
        await model.loadDetail("p1")
        #expect(model.selected?.patch?.contains("+new") == true)
    }

    @Test func applyRemovesItAndSelectsTheNextOne() async {
        let backend = ProposalTestBackend([testProposal("p1"), testProposal("p2", minutesAgo: 1)])
        let model = model(backend)
        await model.open()
        await model.apply()
        #expect(backend.writes.map(\.method) == ["apply"])
        #expect(model.proposals.map(\.proposalID) == ["p2"])
        #expect(model.selectedID == "p2")
        #expect(model.outcome?.isFailure == false)
        #expect(model.outcome?.text.contains("docs/a.md") == true)
    }

    @Test func acceptIsOnlyForNonChanges() async {
        let backend = ProposalTestBackend([testProposal("c1"), testProposal("d1", kind: .decision, minutesAgo: 1)])
        let model = model(backend)
        await model.open()
        await model.accept()
        #expect(backend.writes.isEmpty)
        model.selectedID = "d1"
        await model.accept()
        #expect(backend.writes.map(\.method) == ["accept"])
        #expect(model.proposals.map(\.proposalID) == ["c1"])
    }

    @Test func rejectNeedsAReasonAndSendsItTrimmed() async {
        let backend = ProposalTestBackend([testProposal("p1")])
        let model = model(backend)
        await model.open()
        model.beginReject()
        model.rejectDraft?.reason = "   "
        await model.confirmReject()
        #expect(backend.writes.isEmpty)
        #expect(model.rejectDraft != nil)
        model.rejectDraft?.reason = "  We keep 50 ms. "
        await model.confirmReject()
        #expect(backend.writes.first?.reason == "We keep 50 ms.")
        #expect(model.rejectDraft == nil)
        #expect(model.proposals.isEmpty)
        #expect(model.waitingCount == 0)
    }

    @Test func decideLaterKeepsItUnderSetAside() async {
        let backend = ProposalTestBackend([testProposal("p1"), testProposal("p2", minutesAgo: 1)])
        let model = model(backend)
        await model.open()
        await model.decideLater()
        #expect(model.setAside.map(\.proposalID) == ["p1"])
        #expect(model.waitingCount == 1)
        #expect(model.selectedID == "p2")
    }

    @Test func retryReusesTheSameIdempotencyKey() async {
        let backend = ProposalTestBackend([testProposal("p1")])
        let model = model(backend)
        await model.open()
        backend.failNext(.connectionLost)
        await model.apply()
        #expect(model.outcome?.canRetry == true)
        #expect(model.proposals.count == 1)
        await model.retry()
        #expect(backend.writes.count == 2)
        #expect(backend.writes[0].key == backend.writes[1].key)
        #expect(model.proposals.isEmpty)
    }

    @Test func aConflictReloadsInsteadOfOfferingTryAgain() async {
        let backend = ProposalTestBackend([testProposal("p1")])
        let model = model(backend)
        await model.open()
        backend.failNext(ShellError(plumbCode: .conflict, messageKey: "error.proposal_conflict", retryable: false))
        await model.apply()
        #expect(model.outcome?.isFailure == true)
        #expect(model.outcome?.canRetry == false)
        #expect(model.details["p1"] != nil)
    }

    @Test func copyPatchCopiesTheLoadedPatch() async {
        let backend = ProposalTestBackend([testProposal("p1")])
        var copied: [String] = []
        let model = model(backend) { copied.append($0) }
        await model.open()
        model.copyPatch()
        #expect(copied.isEmpty)
        await model.loadDetail("p1")
        model.copyPatch()
        #expect(copied.count == 1)
        #expect(copied[0].contains("-old"))
    }

    @Test func aBackendWithoutReviewOpsIsUnavailable() async {
        let model = ProposalReviewModel(repoID: "r1", reviewBackend: nil)
        await model.open()
        #expect(model.phase == .unavailable)
        #expect(model.waitingCount == 0)
    }

    @Test func diffLinesDropFileHeaders() {
        let lines = ProposalDiffLine.lines(of: "--- a/x\n+++ b/x\n@@ -1,2 +1,2 @@\n keep\r\n-old\n+new\n\\ No newline at end of file\n")
        #expect(lines.map(\.kind) == [.hunk, .context, .removed, .added])
        #expect(lines.map(\.text) == ["@@ -1,2 +1,2 @@", "keep", "old", "new"])
    }
}

import Foundation
import PlumbClient
import Testing
@testable import PlumbShell

private func judged(_ out: AIOutput?, task: AITask, status: AIResultStatus? = .ok, route: AIRoute = .cache) -> AISubjectResult {
    AISubjectResult(
        task: task, audience: "developer", route: route, basis: "hypothesis", status: status, output: out, evidence: [],
        provenance: "on-device · fm-26.4 · prompt v1", promptVersion: 1, createdAt: Date(timeIntervalSince1970: 0),
        updatedAt: Date(timeIntervalSince1970: 0), bytesSent: 0
    )
}

struct AIJudgingTests {
    @Test func onlyDuplicateAndConflictChecksAreAdjudicated() {
        #expect(AIJudgingTask.task(forRule: "duplication.near@2") == .duplicateAdjudicate)
        #expect(AIJudgingTask.task(forRule: "duplication.exact") == .duplicateAdjudicate)
        #expect(AIJudgingTask.task(forRule: "consistency.claim_value_conflict") == .contradictionCheck)
        #expect(AIJudgingTask.task(forRule: "integrity.broken_link") == nil)
    }

    @Test func duplicateVerdictKeepsReasoningAndPrimary() throws {
        let d = AIDuplicateAdjudication(verdict: "same_topic_different_conclusions", likelyPrimary: 1, divergences: ["A says 3.", "B says 5."], citedEvidence: [0], reasoning: "Different numbers.")
        let j = try #require(AIJudgment.make(judged(AIOutput(duplicate: d), task: .duplicateAdjudicate)))
        #expect(j.kind == .duplicate)
        #expect(j.primaryNumber == 2)
        #expect(j.divergences.count == 2)
        #expect(j.reasoning == "Different numbers.")
        #expect(j.why.bytesSent == 0)
        #expect(AIJudgment.duplicateVerdict("same_content_keep_one") != AIJudgment.duplicateVerdict("complementary"))
    }

    @Test func noPrimaryWhenModelChoseNone() throws {
        let d = AIDuplicateAdjudication(verdict: "complementary", likelyPrimary: -1, divergences: nil, citedEvidence: [0], reasoning: nil)
        let j = try #require(AIJudgment.make(judged(AIOutput(duplicate: d), task: .duplicateAdjudicate)))
        #expect(j.primaryNumber == nil)
    }

    @Test func contradictionQuotesTheDecidingWords() throws {
        let c = AIContradictionCheck(verdict: "different_scope_or_time", distinguishingFactor: "Different product.", decisiveQuote: "Limit is 5 on Pro.", citedEvidence: [0], reasoning: " ")
        let j = try #require(AIJudgment.make(judged(AIOutput(contradiction: c), task: .contradictionCheck)))
        #expect(j.decisiveQuote == "Limit is 5 on Pro.")
        #expect(j.distinguishingFactor == "Different product.")
        #expect(j.reasoning == nil)
    }

    @Test func draftedPromptGoesFirstThenPlumbsDetails() throws {
        let f = AIFixPromptDraft(title: "Fix the limit", sentences: [AICitedSentence(text: "Change docs.", sources: [0])], acceptanceCheck: AICitedSentence(text: "Both say 5.", sources: [0]))
        let draft = try #require(AIDraftedPrompt.make(judged(AIOutput(fixPrompt: f), task: .fixPromptDraft)))
        let text = draft.clipboardText(withDetails: "RULE: x")
        #expect(text.hasPrefix("Fix the limit"))
        #expect(text.hasSuffix("RULE: x"))
        #expect(draft.clipboardText(withDetails: "") == draft.text)
    }

    @Test func statesFromAnswers() {
        let failed = judged(nil, task: .duplicateAdjudicate, status: .failed)
        #expect(AIJudgingModel.state(from: failed, task: .duplicateAdjudicate) == .failed)
        let queued = judged(nil, task: .duplicateAdjudicate, status: nil, route: .queued)
        #expect(AIJudgingModel.state(from: queued, task: .duplicateAdjudicate) == .checking)
        #expect(AIJudgingModel.state(from: judged(nil, task: .fixPromptDraft, status: nil), task: .fixPromptDraft) == .nothing)
    }

    @MainActor @Test func modelAsksThenShowsTheJudgment() async {
        let src = JudgingStub()
        let m = AIJudgingModel(source: src, repoID: "r", findingID: "f1", task: .duplicateAdjudicate, recheckDelays: [.milliseconds(1)])
        await m.run()
        guard case .judged = m.state else { Issue.record("state \(m.state)"); return }
        #expect(await src.requests == 1)
    }

    @MainActor @Test func storeOnlyJudgesTheRightFindings() {
        let store = AIJudgingStore(source: JudgingStub(), repoID: "r")
        #expect(store.judging(findingID: "a", ruleID: "integrity.broken_link") == nil)
        #expect(store.judging(findingID: "a", ruleID: "duplication.near") != nil)
        #expect(store.draft(findingID: "a") == nil)
        #expect(AIJudgingStore(source: nil, repoID: "r").judging(findingID: "a", ruleID: "duplication.near") == nil)
    }

    @Test func areaNamesAreCleaned() {
        #expect(ExplainAreaModel.folder(from: " /docs/billing/ ") == "docs/billing")
        #expect(ExplainAreaModel.folder(from: "  ").isEmpty)
    }

    @Test func activityWordsAreNeverTheWireWords() {
        #expect(IntelligenceWords.route("apple.foundation-models") != "apple.foundation-models")
        #expect(IntelligenceWords.route("skipped:ai_off") == IntelligenceWords.route("skipped"))
        #expect(IntelligenceWords.sent(0) != IntelligenceWords.sent(12))
        #expect(IntelligenceWords.task(.fixPromptDraft) != IntelligenceWords.task(.docSummarize))
    }
}

private actor JudgingStub: AIReadingSource {
    var requests = 0
    var gets = 0
    func aiResultsGet(_ params: AiResultsGetParams) async throws -> AIResultsGetResult {
        gets += 1
        let meta = ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
        let d = AIDuplicateAdjudication(verdict: "complementary", likelyPrimary: -1, divergences: nil, citedEvidence: [0], reasoning: nil)
        let list = gets >= 2 ? [judged(AIOutput(duplicate: d), task: .duplicateAdjudicate)] : []
        return AIResultsGetResult(ai: AIAvailability(available: true), results: list, meta: meta)
    }
    func aiRequest(_ params: AiRequestParams) async throws -> AIRequestResult {
        requests += 1
        let meta = ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
        return AIRequestResult(ai: AIAvailability(available: true), route: .queued, jobID: "j", meta: meta)
    }
}

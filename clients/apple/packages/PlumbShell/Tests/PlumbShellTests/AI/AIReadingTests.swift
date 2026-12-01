import Foundation
import PlumbClient
import Testing
@testable import PlumbShell

private func result(_ output: AIOutput?, evidence: [String] = [], status: AIResultStatus? = .ok, route: AIRoute = .cache, task: AITask = .docSummarize) -> AISubjectResult {
    AISubjectResult(
        task: task, audience: "developer", route: route, basis: "hypothesis", status: status, output: output,
        evidence: evidence, provenance: "on-device · fm-26.4 · prompt v1", promptVersion: 1, createdAt: Date(timeIntervalSince1970: 0),
        updatedAt: Date(timeIntervalSince1970: 0), bytesSent: 0
    )
}

struct AIReadingTests {
    @Test func summaryBecomesReadyWithWhy() throws {
        let r = result(AIOutput(summary: AIDocSummary(oneLiner: "How to deploy.", abstract: nil, keySentences: [])))
        guard case let .ready(c) = AIReadingState.from(r) else { Issue.record("not ready"); return }
        #expect(c.oneLiner == "How to deploy.")
        #expect(c.why.bytesSent == 0)
        #expect(c.why.provenance.contains("fm-26.4"))
    }

    @Test func citationsResolveAndBriefingOnesAreNotOpenable() throws {
        let out = AIOutput(answer: AICitedAnswer(sentences: [AICitedSentence(text: "Two docs changed.", sources: [0, 1, 9])], insufficient: false))
        let r = result(out, evidence: ["doc:d1#S2", "briefing:read_first#0"], task: .answerCite)
        guard case let .ready(c) = AIReadingState.from(r) else { Issue.record("not ready"); return }
        let refs = c.sentences[0].sources
        #expect(refs.count == 2)
        #expect(refs[0].kind == .document(uid: "d1", sentence: 2))
        #expect(refs[0].isOpenable)
        #expect(!refs[1].isOpenable)
    }

    @Test func statesSaySomething() {
        #expect(AIReadingState.from(result(nil, status: nil, route: .queued)) == .summarising)
        #expect(AIReadingState.from(result(nil, status: .failed)) == .failed)
        #expect(AIReadingState.offText(.disabled) != AIReadingState.offText(.unsupportedDevice))
        #expect(AIReadingState.offText(nil).isEmpty == false)
    }

    @Test func changeKindsUsePlainWords() {
        #expect(AIReadingContent.changeLabel("changed_meaning") != AIReadingContent.changeLabel("cosmetic"))
    }

    @MainActor @Test func modelRequestsThenReadsTheAnswer() async {
        let src = StubSource()
        let m = AIReadingModel(source: src, repoID: "r", task: .docSummarize, subject: AISubject(kind: "doc", id: "d1"), recheckDelays: [.milliseconds(1)])
        await m.run()
        guard case .ready = m.state else { Issue.record("state \(m.state)"); return }
        #expect(await src.requests == 1)
    }
}

private actor StubSource: AIReadingSource {
    var requests = 0
    var gets = 0
    func aiResultsGet(_ params: AiResultsGetParams) async throws -> AIResultsGetResult {
        gets += 1
        let meta = ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
        let list = gets >= 2 ? [result(AIOutput(summary: AIDocSummary(oneLiner: "Hi.", abstract: nil, keySentences: [])))] : []
        return AIResultsGetResult(ai: AIAvailability(available: true), results: list, meta: meta)
    }
    func aiRequest(_ params: AiRequestParams) async throws -> AIRequestResult {
        requests += 1
        let meta = ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
        return AIRequestResult(ai: AIAvailability(available: true), route: .queued, jobID: "j", meta: meta)
    }
}

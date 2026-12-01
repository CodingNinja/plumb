import Foundation
import FoundationModels
import PlumbClient
import Testing
@testable import PlumbIntelligence

/// Runs each v1 task once on Apple's real on-device model. Opt-in (PLUMB_FM_LIVE=1) and only where the model is
/// available: model output varies by OS release, so this is a smoke check, not a gate.
@Suite("Live on-device model", .enabled(if: ProcessInfo.processInfo.environment["PLUMB_FM_LIVE"] == "1" && SystemLanguageModel.default.isAvailable))
struct LiveModelTests {
    let runner = TaskRunner()

    func check(_ offer: AIJobOffer) async throws -> AIOutput {
        let out = try await runner.run(offer) {}
        print("LIVE \(offer.task.rawValue): status=\(out.status.rawValue) ms=\(out.durationMS ?? -1) in=\(out.tokensIn ?? -1) \(out.skipReason ?? "")")
        #expect(out.status == .ok)
        return try #require(out.output)
    }

    @Test func summarize() async throws {
        let ev = evidence([
            "Plumb indexes the Markdown documents of a repository.",
            "It may later index code comments too, but that is only proposed.",
            "The index lives in a SQLite database next to the repository.",
        ])
        let s = try #require(try await check(job(.docSummarize, ev)).summary)
        print("LIVE summary: \(s.oneLiner) \(s.keySentences)")
        #expect(s.keySentences.allSatisfy { $0 >= 0 && $0 < 3 })
    }

    @Test func explainChange() async throws {
        let ev = evidence(["Jobs are retried five times."], role: "old") + evidence(["Jobs are retried three times, then dropped."], role: "new")
        let c = try #require(try await check(job(.changeExplain, ev)).change)
        print("LIVE change: \(c.changes.map { "\($0.kind): \($0.concept)" })")
    }

    @Test func answer() async throws {
        let c = try #require(try await check(job(.answerCite, evidence(english), payload: AIJobPayload(mode: "ask", question: "What does the indexer keep?"))).answer)
        print("LIVE answer: \(c.sentences.map(\.text)) insufficient=\(c.insufficient)")
    }

    @Test func duplicate() async throws {
        let ev = evidence(["Use events for sync."], role: "0") + evidence(["Use polling for sync."], role: "1")
        let d = try #require(try await check(job(.duplicateAdjudicate, ev, payload: AIJobPayload(candidates: 2))).duplicate)
        print("LIVE duplicate: \(d.verdict) primary=\(d.likelyPrimary)")
    }

    @Test func contradiction() async throws {
        let ev = evidence(["The cache is cleared on every launch."], role: "a") + evidence(["The cache is kept between launches."], role: "b")
        let c = try #require(try await check(job(.contradictionCheck, ev)).contradiction)
        print("LIVE contradiction: \(c.verdict) quote=\(c.decisiveQuote)")
    }

    @Test func fixPrompt() async throws {
        let ev = [AIEvidence(ref: "finding:f1", text: "README.md links to docs/setup.md, which no longer exists.")]
            + evidence(["See docs/setup.md for setup steps."])
        let f = try #require(try await check(job(.fixPromptDraft, ev)).fixPrompt)
        print("LIVE fix: \(f.title ?? "") / \(f.sentences.map(\.text)) / \(f.acceptanceCheck.text)")
    }
}

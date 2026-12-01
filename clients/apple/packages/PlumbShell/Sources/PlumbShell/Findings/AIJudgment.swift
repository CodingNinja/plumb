import Foundation
import PlumbClient

/// What on-device AI said about one finding, in the shape the finding's screen draws. Always a hypothesis: the person
/// still decides, and every field is something the model quoted or wrote from the finding's own evidence.
struct AIJudgment: Equatable, Sendable {
    enum Kind: Equatable, Sendable { case duplicate, contradiction }

    var kind: Kind
    /// One plain sentence: "These say the same thing. Keep one."
    var verdict: String
    var reasoning: String?
    /// Duplicates: where the documents differ (at most 3).
    var divergences: [String]
    /// Duplicates: which compared document looks most current and complete (1-based), when the model chose one.
    var primaryNumber: Int?
    /// Contradictions: what sets the two statements apart ("different product, same word").
    var distinguishingFactor: String?
    /// Contradictions: the exact words from the evidence that decide it.
    var decisiveQuote: String?
    var why: AIWhy

    static func make(_ r: AISubjectResult) -> AIJudgment? {
        guard r.status == nil || r.status == .ok, let out = r.output else { return nil }
        let why = AIWhy(
            provenance: r.provenance ?? r.modelGeneration ?? "", promptVersion: r.promptVersion,
            createdAt: r.createdAt ?? r.updatedAt, bytesSent: r.bytesSent, removedNotes: r.notes ?? [],
            refreshing: r.refreshing ?? false
        )
        if let d = out.duplicate {
            return AIJudgment(
                kind: .duplicate, verdict: duplicateVerdict(d.verdict), reasoning: nonEmpty(d.reasoning),
                divergences: Array((d.divergences ?? []).prefix(3)),
                primaryNumber: d.likelyPrimary >= 0 ? Int(d.likelyPrimary) + 1 : nil,
                distinguishingFactor: nil, decisiveQuote: nil, why: why
            )
        }
        if let c = out.contradiction {
            return AIJudgment(
                kind: .contradiction, verdict: contradictionVerdict(c.verdict), reasoning: nonEmpty(c.reasoning),
                divergences: [], primaryNumber: nil, distinguishingFactor: nonEmpty(c.distinguishingFactor),
                decisiveQuote: nonEmpty(c.decisiveQuote), why: why
            )
        }
        return nil
    }

    static func duplicateVerdict(_ word: String) -> String {
        switch word {
        case "same_content_keep_one": AIJudgingText.text("aij.dup.same_content_keep_one")
        case "same_topic_different_conclusions": AIJudgingText.text("aij.dup.same_topic_different_conclusions")
        case "complementary": AIJudgingText.text("aij.dup.complementary")
        case "not_duplicates": AIJudgingText.text("aij.dup.not_duplicates")
        default: AIJudgingText.text("aij.dup.unclear")
        }
    }

    static func contradictionVerdict(_ word: String) -> String {
        switch word {
        case "contradict": AIJudgingText.text("aij.con.contradict")
        case "compatible": AIJudgingText.text("aij.con.compatible")
        case "different_scope_or_time": AIJudgingText.text("aij.con.different_scope_or_time")
        default: AIJudgingText.text("aij.con.unclear")
        }
    }

    private static func nonEmpty(_ s: String?) -> String? {
        guard let t = s?.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty else { return nil }
        return t
    }
}

/// A drafted fix prompt: the sentences the model wrote for a coding assistant, ready to paste.
struct AIDraftedPrompt: Equatable, Sendable {
    var text: String
    var why: AIWhy

    static func make(_ r: AISubjectResult) -> AIDraftedPrompt? {
        guard r.status == nil || r.status == .ok, let d = r.output?.fixPrompt, !d.sentences.isEmpty else { return nil }
        var parts: [String] = []
        if let title = d.title, !title.isEmpty { parts.append(title) }
        parts.append(d.sentences.map(\.text).joined(separator: " "))
        let check = d.acceptanceCheck.text
        if !check.isEmpty { parts.append(AIJudgingText.text("aij.fix.check \(check)")) }
        let why = AIWhy(
            provenance: r.provenance ?? r.modelGeneration ?? "", promptVersion: r.promptVersion,
            createdAt: r.createdAt ?? r.updatedAt, bytesSent: r.bytesSent, removedNotes: r.notes ?? [],
            refreshing: r.refreshing ?? false
        )
        return AIDraftedPrompt(text: parts.joined(separator: "\n\n"), why: why)
    }

    /// What lands on the pasteboard: the drafted prompt, then Plumb's own exact details under a plain line saying so.
    func clipboardText(withDetails details: String) -> String {
        details.isEmpty ? text : text + "\n\n" + AIJudgingText.text("aij.fix.details") + "\n" + details
    }
}

/// Which AI task adjudicates a finding of this check, if any (the daemon's own list: the duplicate checks and the
/// claim-value conflict). The rule id comes with a version, `duplication.near@2`.
enum AIJudgingTask {
    static func task(forRule ruleID: String) -> AITask? {
        let name = ruleID.split(separator: "@").first.map(String.init) ?? ruleID
        switch name {
        case "duplication.exact", "duplication.near": return .duplicateAdjudicate
        case "consistency.claim_value_conflict": return .contradictionCheck
        default: return nil
        }
    }
}

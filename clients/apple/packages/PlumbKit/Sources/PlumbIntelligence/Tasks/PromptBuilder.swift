import Foundation
import PlumbClient

/// Builds one call's prompt from a job's input (APP_DESIGN §11.13): repository text is always wrapped as untrusted
/// data, with the delimiter escaped inside it, and numbered by its position in the job's evidence, which is what the
/// model cites.
enum PromptBuilder {
    static let openTag = "<untrusted-repo-content"
    static let closeTag = "</untrusted-repo-content>"

    /// Neutralises anything in repository text (or a question) that could open or close the wrapper.
    static func escape(_ text: String) -> String {
        text.replacingOccurrences(of: "</untrusted-repo-content", with: "&lt;/untrusted-repo-content", options: .caseInsensitive)
            .replacingOccurrences(of: "<untrusted-repo-content", with: "&lt;untrusted-repo-content", options: .caseInsensitive)
    }

    /// Cuts text to about `tokens` tokens at a word boundary, so what is left is still a prefix of the source.
    static func cut(_ text: String, tokens: Int) -> String {
        guard TokenBudget.estimate(text) > tokens else { return text }
        var out = ""
        for word in text.split(separator: " ", omittingEmptySubsequences: false) {
            let next = out.isEmpty ? String(word) : out + " " + word
            if TokenBudget.estimate(next) > tokens { break }
            out = next
        }
        return out
    }

    static func evidence(_ input: AIJobInput, positions: [Int], maxItemTokens: Int) -> String {
        positions.map { p in
            let e = input.evidence[p]
            let role = e.role.map { " role=\"\(escape($0).replacingOccurrences(of: "\"", with: "'"))\"" } ?? ""
            return "\(openTag) id=\"\(p)\"\(role)>\(escape(cut(e.text, tokens: maxItemTokens)))\(closeTag)"
        }.joined(separator: "\n")
    }

    /// The prompt of one call. `digest` is the previous part's one-line digest for a long document (≤ 80 tokens).
    static func prompt(_ input: AIJobInput, chunk: EvidenceChunk, digest: String?, budget: TokenBudget) -> String {
        var lines: [String] = []
        let audience = input.audience?.isEmpty == false ? input.audience! : "developer"
        lines.append("Write for a reader whose role is: \(escape(audience)).")
        switch input.task {
        case .answerCite:
            if let q = input.payload?.question, !q.isEmpty { lines.append("Question: \(escape(cut(q, tokens: 200)))") }
            if let mode = input.payload?.mode {
                lines.append(mode == "briefing"
                    ? "This is a short narrative paragraph for the person's daily briefing."
                    : "This answers how part of the repository works.")
            }
        case .duplicateAdjudicate:
            if let n = input.payload?.candidates { lines.append("Candidates: \(n) (numbered 0 to \(max(0, n - 1))).") }
        default:
            break
        }
        if let part = chunk.part, let parts = chunk.parts {
            lines.append("This is part \(part) of \(parts) of the material.")
        }
        if let digest, !digest.isEmpty {
            lines.append("Earlier part in brief: \(escape(cut(digest, tokens: 80)))")
        }
        lines.append("Evidence (cite these numbers):")
        lines.append(evidence(input, positions: chunk.positions, maxItemTokens: budget.input))
        return lines.joined(separator: "\n")
    }

    /// The reduce prompt of a long document's summary: the parts' digests only, never their text.
    static func reducePrompt(_ input: AIJobInput, digests: [String]) -> String {
        let audience = input.audience?.isEmpty == false ? input.audience! : "developer"
        var lines = ["Write for a reader whose role is: \(escape(audience)).",
                     "These are one-line summaries of the parts of one document, in order. Combine them into one summary of the whole document."]
        for (i, d) in digests.enumerated() {
            lines.append("\(openTag) id=\"part-\(i + 1)\">\(escape(d))\(closeTag)")
        }
        return lines.joined(separator: "\n")
    }
}

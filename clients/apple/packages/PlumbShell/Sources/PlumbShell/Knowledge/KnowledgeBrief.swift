import Foundation
import PlumbClient

/// "Copy as agent brief": a decision or an idea as Markdown an AI agent can read before it touches the code (APP_DESIGN
/// 4.5.6 and 4.5.7). It holds what Plumb found, in the author's own words, with where it was found; it adds no opinion of
/// its own. Pure, so it is tested without a screen. The headings come from the string catalog like every other word.
enum KnowledgeBrief {
    private static func w(_ key: String, _ english: String) -> String { KnowledgeText.w(key, english) }

    // MARK: Decisions

    /// A decision's brief. `detail` adds the options, assumptions, tripwires and what replaced what once the page has
    /// read them; without it the brief holds what the list row has.
    static func decision(_ row: DecisionRow, detail: DecisionsGetResult? = nil) -> String {
        var out = ["# " + String(format: w("brief.decision.title", "Decision: %@"), row.title), ""]
        var facts = [String(format: w("brief.status", "Status: %@"), KnowledgeText.decisionStatus(row.status))]
        if let at = row.decidedAt { facts.append(String(format: w("brief.decided", "Decided: %@"), at.formatted(.iso8601.year().month().day()))) }
        if let system = row.subsystemTitle ?? row.subsystem { facts.append(String(format: w("brief.system", "System: %@"), system)) }
        out += facts.map { "- " + $0 }
        let place = KnowledgeText.place(path: row.sourcePath, line: row.sourceLine)
        out.append("- " + String(format: w("brief.source", "Source: %@"), place.isEmpty ? KnowledgeText.decisionSource(row.sourceKind) : "\(KnowledgeText.decisionSource(row.sourceKind)), \(place)"))
        if row.basis == .hypothesis { out.append("- " + w("brief.guessed", "Suggested by on-device AI from the text. Check it before relying on it.")) }
        section(&out, w("brief.question", "Question"), row.question)
        section(&out, w("brief.decision", "Decision"), row.decision)
        section(&out, w("brief.context", "Context"), row.context)
        section(&out, w("brief.consequences", "Consequences"), row.consequences)
        section(&out, w("brief.rationale", "Reasoning"), row.rationale.map { "\u{201C}\($0)\u{201D}" })
        if let detail {
            if !detail.options.isEmpty {
                out += ["", "## " + w("brief.options", "Options considered")]
                for option in detail.options {
                    var line = "- **\(option.title)** (\(KnowledgeText.optionOutcome(option.outcome)))"
                    if let reason = option.reason, !reason.isEmpty { line += ": " + reason }
                    out.append(line)
                    if let pros = option.pros, !pros.isEmpty { out.append("  - " + String(format: w("brief.pros", "For: %@"), pros)) }
                    if let cons = option.cons, !cons.isEmpty { out.append("  - " + String(format: w("brief.cons", "Against: %@"), cons)) }
                }
            }
            if !detail.assumptions.isEmpty {
                out += ["", "## " + w("brief.assumptions", "Assumptions")]
                out += detail.assumptions.map { "- \($0.text) (\(KnowledgeText.assumptionState($0.state)))" }
            }
            if !detail.tripwires.isEmpty {
                out += ["", "## " + w("brief.tripwires", "Watched for")]
                for wire in detail.tripwires {
                    out.append("- " + KnowledgeText.tripwireSummary(wire))
                    out += wire.hits.map { "  - " + KnowledgeText.place(path: $0.path, line: $0.line) }
                }
            }
            if !detail.replacedBy.isEmpty {
                out += ["", "## " + w("brief.replacedBy", "Replaced by")]
                out += detail.replacedBy.map { "- \($0.title) (\(KnowledgeText.decisionStatus($0.status)))" }
            }
            if !detail.supersedes.isEmpty {
                out += ["", "## " + w("brief.replaces", "Replaces")]
                out += detail.supersedes.map { "- \($0.title) (\(KnowledgeText.decisionStatus($0.status)))" }
            }
        }
        return out.joined(separator: "\n") + "\n"
    }

    // MARK: Ideas

    static func idea(_ row: IdeaRow) -> String {
        var out = ["# " + String(format: w("brief.idea.title", "Idea: %@"), row.title), ""]
        var facts = [String(format: w("brief.status", "Status: %@"), KnowledgeText.ideaStatus(row.status))]
        if let system = row.subsystemTitle ?? row.subsystem { facts.append(String(format: w("brief.system", "System: %@"), system)) }
        out += facts.map { "- " + $0 }
        let place = KnowledgeText.place(path: row.sourcePath, line: row.sourceLine)
        out.append("- " + String(format: w("brief.source", "Source: %@"), place.isEmpty ? KnowledgeText.ideaSource(row.extractor) : "\(KnowledgeText.ideaSource(row.extractor)), \(place)"))
        if row.basis == .hypothesis { out.append("- " + w("brief.guessed", "Suggested by on-device AI from the text. Check it before relying on it.")) }
        section(&out, w("brief.idea.summary", "What it is"), row.summary)
        section(&out, w("brief.idea.reasoning", "Original reasoning"), row.reasoning.map { "\u{201C}\($0)\u{201D}" })
        section(&out, w("brief.idea.whyNot", "Why it was not taken"), row.whyNot.map { "\u{201C}\($0)\u{201D}" })
        section(&out, w("brief.idea.revisit", "Revisit when"), row.revisitWhen.map { "\u{201C}\($0)\u{201D}" })
        if let key = row.relatedDecision, !key.isEmpty {
            section(&out, w("brief.idea.decision", "Related decision"), row.relatedDecisionTitle ?? key)
        }
        if let paths = row.relatedPaths, !paths.isEmpty {
            out += ["", "## " + w("brief.idea.code", "Related code")]
            out += paths.map { "- `\($0)`" }
        }
        return out.joined(separator: "\n") + "\n"
    }

    private static func section(_ out: inout [String], _ title: String, _ body: String?) {
        guard let body, !body.isEmpty else { return }
        out += ["", "## " + title, body]
    }
}

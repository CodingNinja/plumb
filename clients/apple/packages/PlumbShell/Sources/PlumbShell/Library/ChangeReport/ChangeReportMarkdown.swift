import Foundation
import PlumbClient

/// A Change Report as a Markdown file: the exact facts, then the ideas, then what else may need a look.
enum ChangeReportMarkdown {
    static func render(_ report: ChangeReport, lines: [LineChange] = []) -> String {
        var out = ["# " + ChangeReportText.format("cr.heading", report.path), ""]
        out.append(ChangeReportText.format("cr.versions", ChangeReportText.short(report.fromCommit), ChangeReportText.short(report.toCommit)))
        out += ["", report.headline, "", "## " + ChangeReportText.plain("cr.tab.facts"), ""]
        let f = report.facts
        out.append("- \(ChangeReportText.plain("cr.facts.sectionsAdded")): \(f.sectionsAdded)")
        out.append("- \(ChangeReportText.plain("cr.facts.sectionsRemoved")): \(f.sectionsRemoved)")
        out.append("- \(ChangeReportText.plain("cr.facts.sectionsModified")): \(f.sectionsModified)")
        out.append("- \(ChangeReportText.plain("cr.facts.linesAdded")): \(f.linesAdded)")
        out.append("- \(ChangeReportText.plain("cr.facts.linesRemoved")): \(f.linesRemoved)")
        out.append("- \(ChangeReportText.plain("cr.facts.tasks")): \(f.tasksCompleted)")
        out.append("- \(ChangeReportText.plain("cr.facts.reworded")): \(ChangeReportText.percent(f.rewriteRatio))")
        if !f.claimChanges.isEmpty {
            out += ["", "### " + ChangeReportText.plain("cr.facts.statements"), ""]
            out += f.claimChanges.map { "- " + ChangeReportText.format("cr.facts.statement", $0.key, $0.old, $0.new) }
        }
        if !f.linksAdded.isEmpty {
            out += ["", "### " + ChangeReportText.plain("cr.facts.linksAdded"), ""] + f.linksAdded.map { "- " + $0 }
        }
        if !f.linksRemoved.isEmpty {
            out += ["", "### " + ChangeReportText.plain("cr.facts.linksRemoved"), ""] + f.linksRemoved.map { "- " + $0 }
        }
        if let concepts = report.concepts, !concepts.isEmpty {
            out += ["", "## " + ChangeReportText.plain("cr.tab.concepts"), ""]
            out += concepts.map { "- \(ChangeReportView.kindName($0.kind)): \($0.text)" }
        }
        if let knock = report.knockOn, !knock.isEmpty {
            out += ["", "## " + ChangeReportText.plain("cr.knock.title"), ""]
            out += knock.map { "- \($0.text) (\(ChangeReportView.certaintyName($0.certainty)))" }
        }
        if !lines.isEmpty {
            out += ["", "## " + ChangeReportText.plain("cr.tab.lines"), "", "```diff"]
            out += lines.filter { $0.kind != .context }.map { ($0.kind == .added ? "+" : "-") + $0.text }
            out.append("```")
        }
        return out.joined(separator: "\n") + "\n"
    }
}

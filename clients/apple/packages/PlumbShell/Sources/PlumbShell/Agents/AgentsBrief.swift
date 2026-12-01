import Foundation
import PlumbClient

/// "Copy for an AI Agent" on the Agents page: what each agent reads here and the rules in those files, as Markdown that
/// can be pasted into any AI assistant (even one that does not read the files itself). It holds what Plumb found, in the
/// files' own words, with where it was found; it adds no opinion of its own. Pure, so it is tested without a screen.
enum AgentsBrief {
    /// A long list is cut here so the paste stays useful; the last line says how many were left out.
    static let ruleLimit = 60

    static func make(loads: [AgentLoad], rules: [DirectiveRow]) -> String {
        var out = [AgentWords.string("agents.brief.title"), ""]
        if loads.isEmpty, rules.isEmpty {
            out.append(AgentWords.string("agents.brief.none"))
            return out.joined(separator: "\n") + "\n"
        }
        if !loads.isEmpty {
            out += [AgentWords.string("agents.brief.reads"), ""]
            for load in loads {
                out.append("- **\(AgentWords.agent(load.agent))**: " + load.files.map { "`\($0)`" }.joined(separator: " → "))
            }
            out.append("")
        }
        // Notes ("info") are not rules; leave them out, as the Rules lens's Must / Must not / Prefer filters do.
        let firm = rules.filter { $0.modality != "info" }
        if !firm.isEmpty {
            out += [AgentWords.string("agents.brief.rules"), ""]
            for row in firm.prefix(ruleLimit) {
                out.append("- \(AgentWords.modality(row.modality)): \(row.text) (\(details(row)))")
            }
            if firm.count > ruleLimit {
                out.append(String(localized: ShellText.agentContext("agents.brief.more \(firm.count - ruleLimit)")))
            }
        }
        return out.joined(separator: "\n") + "\n"
    }

    private static func details(_ row: DirectiveRow) -> String {
        var parts = [String(localized: ShellText.agentContext("agents.brief.applies \(AgentWords.appliesTo(row.scopeGlob))"))]
        let place = KnowledgeText.place(path: row.sourcePath, line: row.line)
        if !place.isEmpty { parts.append(String(localized: ShellText.agentContext("agents.brief.from \(place)"))) }
        return parts.joined(separator: ", ")
    }
}

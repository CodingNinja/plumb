import Foundation
import PlumbClient

extension ShellText {
    /// The table of `Resources/AgentContext.xcstrings` (the Agent Context screen, b2-26).
    static let agentContextTable = "AgentContext"

    static func agentContext(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: agentContextTable)
    }
}

/// Plain words for the open strings of agent files.
enum AgentWords {
    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.agentContext(key))
    }

    /// "2 possible": how many problems Plumb only suspects. The same words in the header, the section, the rows and VoiceOver.
    static func possibleCount(_ n: Int) -> String {
        String(localized: ShellText.agentContext("agents.subtitle.possible \(n)"))
    }

    /// What "possible" means and what to do, for tooltips and VoiceOver wherever the word appears.
    static var possibleHelp: String { string("agentContext.possible.help") }

    /// `claude-code` as "Claude Code". An agent this build does not know is shown as sent, in plain case (S53).
    static func agent(_ name: String) -> String {
        switch name {
        case "*": string("agentContext.agent.all")
        case "claude", "claude-code": string("agentContext.agent.claude")
        case "codex": string("agentContext.agent.codex")
        case "cursor": string("agentContext.agent.cursor")
        case "copilot": string("agentContext.agent.copilot")
        case "gemini": string("agentContext.agent.gemini")
        case "windsurf": string("agentContext.agent.windsurf")
        case "cline": string("agentContext.agent.cline")
        default: KnowledgeText.words(name)
        }
    }

    static func agents(_ names: [String]) -> String {
        names.contains("*") ? agent("*") : names.map(agent).joined(separator: ", ")
    }

    static func modality(_ raw: String) -> String {
        switch raw {
        case "must": string("agentContext.modality.must")
        case "must_not": string("agentContext.modality.mustNot")
        case "should": string("agentContext.modality.should")
        case "prefer": string("agentContext.modality.prefer")
        case "avoid": string("agentContext.modality.avoid")
        case "info": string("agentContext.modality.info")
        default: KnowledgeText.words(raw)
        }
    }

    /// Who wrote a rule: a person, an AI agent, or not known.
    static func origin(_ raw: String?) -> String {
        switch raw {
        case "human": string("agentContext.origin.human")
        case "agent": string("agentContext.origin.agent")
        default: string("agentContext.origin.unknown")
        }
    }

    /// Where a rule applies: the folder or pattern it is limited to, or everywhere.
    static func appliesTo(_ glob: String?) -> String {
        guard let glob, !glob.isEmpty else { return string("agentContext.appliesTo.everywhere") }
        return glob
    }

    static func folder(_ directory: String) -> String {
        directory.isEmpty || directory == "." ? string("agentContext.folder.root") : directory
    }
}

/// The Must, Must not and Prefer filter of the Directives section.
enum ModalityFilter: String, CaseIterable, Identifiable, Hashable, Sendable {
    case all, must, mustNot, prefer

    var id: String { rawValue }

    var title: String {
        switch self {
        case .all: AgentWords.string("agentContext.filter.all")
        case .must: AgentWords.string("agentContext.filter.must")
        case .mustNot: AgentWords.string("agentContext.filter.mustNot")
        case .prefer: AgentWords.string("agentContext.filter.prefer")
        }
    }

    /// Must holds "should" too, and Must not holds "avoid": the rules that ask the same of an agent. A note ("info") is
    /// only in All.
    func includes(_ modality: String) -> Bool {
        switch self {
        case .all: true
        case .must: modality == "must" || modality == "should"
        case .mustNot: modality == "must_not" || modality == "avoid"
        case .prefer: modality == "prefer"
        }
    }
}

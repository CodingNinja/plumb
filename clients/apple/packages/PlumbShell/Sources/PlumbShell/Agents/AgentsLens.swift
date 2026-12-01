import Foundation

/// The three lenses of the one Agents page (decisions/pp-12-agents.md): what AI agents read here, the rules in those files,
/// and the sessions they worked in. They took over the two sidebar rows Agent Context and Agents.
enum AgentsLens: String, CaseIterable, Sendable, Hashable {
    case reads, rules, sessions

    /// The lens an old route or link lands on: the Agent Context route opens the page's first lens, the Agents route
    /// opens the sessions.
    init(route: SidebarDestination) {
        self = route == .agents ? .sessions : .reads
    }

    var title: String {
        switch self {
        case .reads: AgentWords.string("agents.lens.reads")
        case .rules: AgentWords.string("agents.lens.rules")
        case .sessions: AgentWords.string("agents.lens.sessions")
        }
    }

    /// What the lens holds, in a plain line (its tooltip and VoiceOver hint).
    var help: String {
        switch self {
        case .reads: AgentWords.string("agents.lens.reads.help")
        case .rules: AgentWords.string("agents.lens.rules.help")
        case .sessions: AgentSessionsText.lensHelp
        }
    }

    /// The sentence under the title: what this lens shows, for someone who has never met an AI agent file.
    var intro: LocalizedStringResource {
        switch self {
        case .reads: ShellText.agentContext("agents.intro.reads")
        case .rules: ShellText.agentContext("agents.intro.rules")
        case .sessions: AgentSessionsText.lensIntro
        }
    }

    var symbolName: String {
        switch self {
        case .reads: "text.and.command.macwindow"
        case .rules: "checklist"
        case .sessions: "clock.arrow.circlepath"
        }
    }
}

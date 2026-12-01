import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// The one Agents page (pp-12): its three lenses, the words it uses for AI agents and rules, and the text the "Copy for an
/// AI Agent" button puts on the clipboard.
@Suite("Agents page")
struct AgentsPageTests {
    private func load(_ id: Int, agent: String, files: [String], inherited: String? = nil) -> AgentLoad {
        AgentLoad(
            id: id, agent: agent,
            row: StackRow(
                agent: agent, directory: ".", tokensEst: 300,
                entries: files.map { StackEntry(docUID: "d_\($0)", path: $0, tokensEst: 100, imports: [], brokenImports: []) }
            ),
            inheritedFrom: inherited, problems: 0
        )
    }

    private func rule(_ n: Int, _ text: String, modality: String = "must", glob: String? = nil, path: String? = "CLAUDE.md") -> DirectiveRow {
        DirectiveRow(
            key: "dir-\(n)", docUID: "d_1", sourcePath: path, line: Int64(n), text: text, modality: modality, scopeGlob: glob,
            agents: ["*"], isAbsolute: false
        )
    }

    // MARK: Lenses

    @Test("the Agent Context route opens What they read; the Agents route opens Sessions")
    func lensesAndRoutes() {
        #expect(AgentsLens.allCases == [.reads, .rules, .sessions])
        #expect(AgentsLens(route: .agentContext) == .reads)
        #expect(AgentsLens(route: .agents) == .sessions)
        #expect(AgentsLens.allCases.map(\.title) == ["What they read", "Rules", "Sessions"])
        #expect(!AgentsLens.sessions.help.contains("Not built"))
        #expect(!String(localized: AgentsLens.sessions.intro).contains("will be listed"))
    }

    @Test("each lens has its own sentence, symbol and tooltip, in words (no raw string keys)")
    func lensWords() {
        let helps = AgentsLens.allCases.map(\.help)
        #expect(Set(helps).count == 3)
        #expect(Set(AgentsLens.allCases.map(\.symbolName)).count == 3)
        for lens in AgentsLens.allCases {
            #expect(!lens.title.hasPrefix("agents."), "\(lens)")
            #expect(!lens.help.hasPrefix("agents."), "\(lens)")
            #expect(!String(localized: lens.intro).hasPrefix("agents."), "\(lens)")
        }
        #expect(String(localized: AgentsLens.reads.intro) == "When an AI agent works here, this is what it reads.")
    }

    // MARK: Words

    @Test("agents and rules are named the way a person would: Claude Code, Must not, Whole repository")
    func agentWords() {
        #expect(AgentWords.agent("claude-code") == "Claude Code")
        #expect(AgentWords.agent("claude") == "Claude Code")
        #expect(AgentWords.agent("codex") == "Codex")
        #expect(AgentWords.agent("*") == "All agents")
        #expect(AgentWords.agents(["codex", "*"]) == "All agents")
        #expect(AgentWords.agents(["codex", "cursor"]) == "Codex, Cursor")
        #expect(AgentWords.modality("must_not") == "Must not")
        #expect(AgentWords.modality("info") == "Note")
        #expect(AgentWords.appliesTo(nil) == "Whole repository")
        #expect(AgentWords.appliesTo("") == "Whole repository")
        #expect(AgentWords.appliesTo("src/**") == "src/**")
        #expect(AgentWords.folder(".") != ".")
    }

    // MARK: Copy for an AI Agent

    @Test("with nothing found the copied text says so in one line")
    func emptyBrief() {
        let text = AgentsBrief.make(loads: [], rules: [])
        #expect(text == "# What AI agents read in this repository\n\nNo instruction files were found.\n")
    }

    @Test("the copied text lists the files each agent reads in order, then the rules with where they apply and come from")
    func briefContent() {
        let text = AgentsBrief.make(
            loads: [load(0, agent: "claude-code", files: ["CLAUDE.md", "docs/AGENTS.md"]), load(1, agent: "codex", files: ["AGENTS.md"])],
            rules: [
                rule(12, "Run the tests before you finish.", modality: "must"),
                rule(30, "Edit generated files.", modality: "must_not", glob: "gen/**", path: "AGENTS.md"),
                rule(40, "Use tabs.", modality: "prefer", path: nil),
            ]
        )
        let lines = text.components(separatedBy: "\n")
        #expect(lines.first == "# What AI agents read in this repository")
        #expect(lines.contains("- **Claude Code**: `CLAUDE.md` → `docs/AGENTS.md`"))
        #expect(lines.contains("- **Codex**: `AGENTS.md`"))
        #expect(lines.contains("- Must: Run the tests before you finish. (applies to: Whole repository, from CLAUDE.md:12)"))
        #expect(lines.contains("- Must not: Edit generated files. (applies to: gen/**, from AGENTS.md:30)"))
        #expect(lines.contains("- Prefer: Use tabs. (applies to: Whole repository)"), "a rule with no file says no place")
        #expect(text.hasSuffix("\n"))
    }

    @Test("notes are not rules and stay out of the copied text; with only notes there is no Rules heading")
    func notesAreLeftOut() {
        let text = AgentsBrief.make(loads: [load(0, agent: "codex", files: ["AGENTS.md"])], rules: [rule(1, "This repo uses Swift.", modality: "info")])
        #expect(!text.contains("This repo uses Swift."))
        #expect(!text.contains("## Rules in those files"))
        #expect(text.contains("## Files each agent reads, in order"))
    }

    @Test("rules without any file list still copy: the files heading is left out")
    func rulesOnly() {
        let text = AgentsBrief.make(loads: [], rules: [rule(1, "Never push to main.", modality: "must_not")])
        #expect(!text.contains("## Files each agent reads"))
        #expect(text.contains("- Must not: Never push to main."))
    }

    @Test("a long list is cut at 60 rules and the last line says how many were left out")
    func longListIsCut() {
        let many = (1 ... 65).map { rule($0, "Rule number \($0).") }
        let text = AgentsBrief.make(loads: [], rules: many)
        let bullets = text.components(separatedBy: "\n").filter { $0.hasPrefix("- Must: ") }
        #expect(bullets.count == AgentsBrief.ruleLimit)
        #expect(bullets.last?.contains("Rule number 60.") == true)
        #expect(text.contains("…and 5 more rules. Open Plumb to see them."))
        let one = AgentsBrief.make(loads: [], rules: (1 ... 61).map { rule($0, "R\($0)") })
        #expect(one.contains("…and 1 more rule. Open Plumb to see it."))
        let exact = AgentsBrief.make(loads: [], rules: (1 ... 60).map { rule($0, "R\($0)") })
        #expect(!exact.contains("more rule"))
    }
}

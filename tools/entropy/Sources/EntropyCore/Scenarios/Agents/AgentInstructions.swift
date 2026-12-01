import Foundation

/// Text of the agent instruction files and the sources they talk about.
enum AgentFiles {
    static let claudeHead = "# CLAUDE.md\n\nGuidance for Claude Code when working in telltale.\n"
    static let claudeCommands = AgentsKit.text([
        "## Commands", "",
        "- Build the Swift modules with `make build`.",
        "- Run the dashboard tests with `npm test`.",
    ])
    static let claudeLayout = AgentsKit.text([
        "## Layout", "",
        "- Authentication lives in `src/legacy/auth.ts`; read it before changing login.",
        "- Tests live in /spec.",
    ])
    static let claudeState = AgentsKit.text(["## State management", "", "- Use Observation; Combine is banned."])
    static let claudeData = AgentsKit.text(["## Data", "", "- Use SQLite only; the project has no other database."])
    static let claudeMigrations = AgentsKit.text([
        "## Database changes", "", "- Never add database migrations without asking first.",
    ])

    /// The code-style block both agent files carry. AGENTS.md drifts from it by three lines at slot 95.
    static let styleBlock = [
        "- Indent with four spaces.",
        "- Keep lines under 120 columns.",
        "- Prefer early returns over nested conditionals.",
        "- Name types in UpperCamelCase and functions in lowerCamelCase.",
        "- Write a doc comment for every public declaration.",
        "- Avoid abbreviations in identifiers.",
        "- Keep functions short enough to read without scrolling.",
        "- Order imports alphabetically.",
    ]
    static let driftedStyleLines: [Int: String] = [
        1: "- Keep lines under 100 columns.",
        3: "- Name types in UpperCamelCase and members in lowerCamelCase.",
        5: "- Avoid abbreviations except common ones such as id and url.",
    ]
    static let claudeStyle = AgentsKit.text(["## Code style", ""] + styleBlock)

    static let agentsMd = AgentsKit.text([
        "# AGENTS.md", "", "Instructions for coding agents working in telltale.", "",
        "## Commands", "",
        "- Run `make lint` before committing.",
        "- Run `make test` to run the Swift tests.", "",
        "## Code style", "",
    ] + styleBlock)

    static var agentsMdDrifted: String {
        var block = styleBlock
        for (index, line) in driftedStyleLines { block[index] = line }
        return AgentsKit.text([
            "# AGENTS.md", "", "Instructions for coding agents working in telltale.", "",
            "## Commands", "",
            "- Run `make lint` before committing.",
            "- Run `make test` to run the Swift tests.", "",
            "## Code style", "",
        ] + block)
    }

    static let cursorRule = AgentsKit.text([
        "---",
        "description: Architecture conventions for the telltale Swift modules",
        "globs: Sources/**/*.swift",
        "alwaysApply: false",
        "---", "",
        "# Architecture", "",
        "- Use Combine for state in view models.",
        "- Keep module boundaries as declared in Package.swift.",
    ])

    static let authSource = AgentsKit.text([
        "export function checkToken(token: string): boolean {",
        "  return token.length > 0;",
        "}",
    ])

    static func spec(_ subject: String) -> String {
        AgentsKit.text([
            "describe('\(subject)', () => {",
            "  it('loads', () => {",
            "    expect(true).toBe(true);",
            "  });",
            "});",
        ])
    }

    static let readmeLinks = AgentsKit.text([
        "## Agent files", "",
        "- [CLAUDE.md](CLAUDE.md) guides Claude Code.",
        "- [AGENTS.md](AGENTS.md) guides other coding agents.",
    ])
}

extension AgentsScenarios {
    /// CLAUDE.md, AGENTS.md and a Cursor rule with dead references, mismatched commands, a conflict, an agent-written
    /// absolute rule and a duplicated style block that drifts by three lines.
    static func agentInstructions(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let kit = AgentsKit.self
        let session = AgentSession(id: "agent-instructions", human: kit.theo)

        // Slot 4: the legacy auth module and the specs CLAUDE.md talks about.
        repo.commit(at: .slot(4), kit.meta(kit.theo, "Add the legacy auth module and its specs"))
        repo.write("src/legacy/auth.ts", AgentFiles.authSource, at: .slot(4))
        repo.write("spec/trim_spec.ts", AgentFiles.spec("trim"), at: .slot(4))
        repo.write("spec/can_spec.ts", AgentFiles.spec("can"), at: .slot(4))

        // Slot 6: CLAUDE.md, assembled from sections.
        repo.commit(at: .slot(6), kit.meta(kit.mara, "Add CLAUDE.md for Claude Code"))
        let first = Position.slot(6)
        repo.fragment(file: "CLAUDE.md", key: "00-head", order: 0, text: AgentFiles.claudeHead, from: first)
        repo.fragment(file: "CLAUDE.md", key: "10-commands", order: 10, text: AgentFiles.claudeCommands, from: first)
        repo.fragment(file: "CLAUDE.md", key: "20-layout", order: 20, text: AgentFiles.claudeLayout, from: first)
        repo.fragment(file: "CLAUDE.md", key: "25-style", order: 25, text: AgentFiles.claudeStyle, from: first)
        repo.fragment(file: "CLAUDE.md", key: "30-state", order: 30, text: AgentFiles.claudeState, from: first)

        // Slot 12: AGENTS.md. Slot 13: the Cursor rule and the README links.
        repo.commit(at: .slot(12), kit.meta(kit.theo, "Add AGENTS.md"))
        repo.write("AGENTS.md", AgentFiles.agentsMd, at: .slot(12))
        repo.commit(at: .slot(13), kit.meta(kit.theo, "Add a Cursor architecture rule"))
        repo.write(".cursor/rules/architecture.mdc", AgentFiles.cursorRule, at: .slot(13))
        repo.fragment(file: "README.md", key: "41-agent-files", order: 41, text: AgentFiles.readmeLinks,
                      from: .slot(13))

        // Slot 18: the SQLite rule, written before ADR-0012 accepts Postgres.
        repo.commit(at: .slot(18), kit.meta(kit.priya, "Record the storage rule in CLAUDE.md"))
        repo.fragment(file: "CLAUDE.md", key: "40-data", order: 40, text: AgentFiles.claudeData, from: .slot(18))

        // Slot 95: AGENTS.md's style block drifts from CLAUDE.md's by three lines.
        repo.commit(at: .slot(95), kit.meta(kit.theo, "Tighten the AGENTS.md style rules"))
        repo.modify("AGENTS.md", at: .slot(95)) { _ in Data(AgentFiles.agentsMdDrifted.utf8) }

        // Slot 140: the specs folder moves to test/.
        repo.commit(at: .slot(140), kit.meta(kit.mara, "Move specs to test/"))
        repo.rename("spec/trim_spec.ts", to: "test/trim_spec.ts", at: .slot(140))
        repo.rename("spec/can_spec.ts", to: "test/can_spec.ts", at: .slot(140))

        // Slot 175: a Claude Code session adds an absolute rule; no human touches the line afterwards.
        repo.commit(at: .slot(175), kit.agentMeta(session, "Add a database change rule to CLAUDE.md"))
        repo.fragment(file: "CLAUDE.md", key: "50-migrations", order: 50, text: AgentFiles.claudeMigrations,
                      from: .slot(175))

        // Slot 200: the legacy auth module is deleted; CLAUDE.md still points at it.
        repo.commit(at: .slot(200), kit.meta(kit.priya, "Remove the legacy auth module"))
        repo.delete("src/legacy/auth.ts", at: .slot(200))

        let rules: [(rule: String, path: String, needle: String, base: Severity, basis: Basis, note: String)] = [
            ("instructions.dead_reference@2", "CLAUDE.md", "src/legacy/auth.ts", .high, .observed,
             "src/legacy/auth.ts was deleted"),
            ("instructions.command_mismatch@1", "CLAUDE.md", "npm test", .high, .observed,
             "the dashboard uses pnpm (tools/dashboard/pnpm-lock.yaml)"),
            ("instructions.command_mismatch@1", "AGENTS.md", "make lint", .high, .observed,
             "the Makefile has no lint target"),
            ("staleness.freshness@4", "CLAUDE.md", "Tests live in /spec", .medium, .inferred,
             "spec/ moved to test/"),
            ("instructions.conflict@1", ".cursor/rules/architecture.mdc", "Use Combine for state", .medium, .inferred,
             "CLAUDE.md says Combine is banned"),
            ("instructions.absolute_unscoped@1", "CLAUDE.md", "Never add database migrations", .low, .observed,
             "never, with no scope or expiry"),
            ("instructions.agent_written_unreviewed@2", "CLAUDE.md", "Never add database migrations", .low, .observed,
             "Co-Authored-By commit, no human commit touches the line since"),
            ("instructions.duplicate_drift@1", "AGENTS.md", "## Code style", .info, .observed,
             "the style block matches CLAUDE.md except for 3 lines"),
        ]
        for item in rules {
            let details: [String: JSONValue] = item.rule == "instructions.duplicate_drift@1"
                ? kit.object(["note": .string(item.note), "other_path": .string("CLAUDE.md"),
                              "drifted_lines": .int(Int64(AgentFiles.driftedStyleLines.count)),
                              "block_lines": .int(Int64(AgentFiles.styleBlock.count))])
                : kit.object(["note": .string(item.note), "base_severity": .string(item.base.rawValue)])
            try context.expect(rule: item.rule, path: item.path, line: .needle(item.needle),
                               severity: kit.bumped(item.base), basis: item.basis, details: details)
        }
        context.record {
            $0.negative.append(NegativeExpectation(
                scenario: "agentInstructions", rule: "instructions.conflict@1",
                note: "AGENTS.md style block is not a conflict", repo: "telltale", path: "AGENTS.md"))
        }
    }
}

import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = FindingsFixtures

@MainActor
private func started(_ backend: FindingsScriptBackend) async -> AgentContextModel {
    let environment = ShellEnvironment(backend: backend, clock: fixedClock(F.day))
    let model = AgentContextModel(scope: F.scope, environment: environment)
    model.start()
    _ = await eventually { model.phase == .ready || model.phase == .empty }
    _ = await eventually { model.problems.feed.phase == .ready }
    return model
}

@MainActor
@Suite("Agent Context model")
struct AgentContextModelTests {
    @Test("each agent shows what it loads at the root: files in order, token total, imports, broken imports")
    func loads() async {
        let model = await started(FindingsScriptBackend(rows: F.sample, stacks: F.stacks, directives: F.directives))
        #expect(model.loads.map(\.agent) == ["claude-code", "codex", "cursor"])
        let claude = model.loads[0]
        #expect(claude.files == ["CLAUDE.md"] && claude.row.tokensEst == 1850)
        #expect(claude.imports == 2 && claude.brokenImports == 1)
        #expect(claude.problems == 1, "CLAUDE.md has one open finding in the sample")
        #expect(model.loads[1].problems == 1)
    }

    @Test("a folder with its own files shows them; the others read the nearest parent's")
    func folders() async {
        let model = await started(FindingsScriptBackend(rows: F.sample, stacks: F.stacks))
        #expect(model.folders == ["", "src/billing"])
        model.folder = "src/billing"
        let claude = model.loads.first { $0.agent == "claude-code" }
        #expect(claude?.files == ["CLAUDE.md", "src/billing/CLAUDE.md"] && claude?.inheritedFrom == nil)
        let codex = model.loads.first { $0.agent == "codex" }
        #expect(codex?.files == ["AGENTS.md"] && codex?.inheritedFrom == "")
    }

    @Test("problems are only the instructions and agent categories")
    func problemsFiltered() async {
        let model = await started(FindingsScriptBackend(rows: F.sample, stacks: F.stacks, directives: F.directives))
        #expect(model.problems.visibleCount == 2)
        #expect(Set(model.problems.sections.flatMap(\.rows).map(\.category)) == [.instructions])
    }

    @Test("the header counts only what Plumb checked as needing a look; possible ones are counted apart and still listed")
    func possibleNotInNeedALook() async {
        let rows = [
            F.row("c1", title: "CLAUDE.md says never push, with no scope or end date", path: "CLAUDE.md", line: 5, category: .instructions, severity: .high, rule: "instructions.absolute_unscoped"),
            F.row("p1", title: "CLAUDE.md and AGENTS.md may give opposite instructions about the test runner", path: "CLAUDE.md", line: 9, category: .instructions, severity: .medium, state: .suspected, basis: .inferred, rule: "instructions.conflict"),
            F.row("p2", title: "CLAUDE.md and AGENTS.md may give opposite instructions about the package manager", path: "CLAUDE.md", line: 12, category: .instructions, severity: .high, state: .suspected, basis: .inferred, rule: "instructions.conflict"),
        ]
        let model = await started(FindingsScriptBackend(rows: rows, stacks: F.stacks, directives: F.directives))
        #expect(model.problems.visibleCount == 3, "possible findings stay listed, whatever their urgency")
        #expect(model.confirmedProblemCount == 1)
        #expect(model.possibleProblemCount == 2)
        #expect(model.subtitle.contains("1 needs a look"), "\(model.subtitle)")
        #expect(model.subtitle.contains("2 possible") && !model.subtitle.contains("3 need"), "\(model.subtitle)")
    }

    @Test("one definition: the header, the file rows and the two list sections all count checked and possible the same way")
    func countsAgree() async {
        let rows = [
            F.row("c1", title: "CLAUDE.md says never push, with no scope or end date", path: "CLAUDE.md", line: 5, category: .instructions, severity: .high, rule: "instructions.absolute_unscoped"),
            F.row("c2", title: "CLAUDE.md mentions a file that no longer exists", path: "CLAUDE.md", line: 7, category: .instructions, rule: "instructions.missing_file"),
            F.row("p1", title: "CLAUDE.md and AGENTS.md may give opposite instructions about the test runner", path: "CLAUDE.md", line: 9, category: .instructions, state: .suspected, basis: .inferred, rule: "instructions.conflict"),
            F.row("p2", title: "AGENTS.md and CLAUDE.md may give opposite instructions about the package manager", path: "AGENTS.md", line: 12, category: .instructions, severity: .high, state: .suspected, basis: .inferred, rule: "instructions.conflict"),
            F.row("x1", title: "A note about the billing service looks out of date", path: "CLAUDE.md", line: 3, category: .staleness, rule: "staleness.old"),
        ]
        let model = await started(FindingsScriptBackend(rows: rows, stacks: F.stacks, directives: F.directives))
        _ = await eventually { model.problems.visibleCount == 4 }
        #expect(model.problemCounts == ProblemCounts(checked: 2, possible: 2))
        #expect(model.checkedProblemRows.map(\.findingID).sorted() == ["c1", "c2"], "the Needs a look section holds only checked findings")
        #expect(model.possibleProblemRows.map(\.findingID).sorted() == ["p1", "p2"], "the Possible section holds only suspected findings")
        #expect(model.checkedProblemRows.count + model.possibleProblemRows.count == model.problems.visibleCount, "nothing is lost between the two sections")
        let claude = model.loads.first { $0.agent == "claude-code" }
        #expect(claude?.problems == 2 && claude?.possible == 1, "the agent row counts the same way, and only agent-file findings")
        let codex = model.loads.first { $0.agent == "codex" }
        #expect(codex?.problems == 0 && codex?.possible == 1)
        #expect(model.subtitle.contains("2 need a look") && model.subtitle.contains("2 possible"), "\(model.subtitle)")
    }

    @Test("settled findings are neither needing a look nor possible")
    func settledCountsNothing() {
        let rows = [
            F.row("a", title: "a", path: "CLAUDE.md", category: .instructions, state: .confirmed),
            F.row("b", title: "b", path: "CLAUDE.md", category: .instructions, state: .suspected),
            F.row("c", title: "c", path: "CLAUDE.md", category: .instructions, state: .dismissed),
            F.row("d", title: "d", path: "CLAUDE.md", category: .instructions, state: .resolved),
            F.row("e", title: "e", path: "CLAUDE.md", category: .instructions, state: .intentionalException),
        ]
        #expect(ProblemCounts(rows) == ProblemCounts(checked: 1, possible: 1))
    }

    @Test("Must, Must not and Prefer narrow the rules; Should counts as Must and Avoid as Must not")
    func modality() async {
        let model = await started(FindingsScriptBackend(rows: F.sample, stacks: F.stacks, directives: F.directives))
        #expect(model.shownDirectives.count == 7)
        model.modality = .must
        #expect(model.shownDirectives.map(\.row.key) == ["1", "6", "7"])
        model.modality = .mustNot
        #expect(model.shownDirectives.map(\.row.key) == ["2", "4", "5"])
        model.modality = .prefer
        #expect(model.shownDirectives.map(\.row.key) == ["3"])
        #expect(model.count(.all) == 7)
    }

    @Test("selecting a problem selects it in the findings model; selecting a rule clears it")
    func selection() async {
        let model = await started(FindingsScriptBackend(rows: F.sample, stacks: F.stacks, directives: F.directives))
        model.selected = .problem("f7")
        #expect(model.problems.selection == ["f7"])
        model.selected = .directive(0)
        #expect(model.problems.selection.isEmpty)
    }

    @Test("no agent file at all is its own state")
    func empty() async {
        let model = await started(FindingsScriptBackend())
        #expect(model.phase == .empty)
    }
}

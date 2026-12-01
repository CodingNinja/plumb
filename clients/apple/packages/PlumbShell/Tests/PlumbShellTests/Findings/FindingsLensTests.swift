import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = FindingsFixtures

@MainActor
private func started(_ backend: FindingsScriptBackend, lens: FindingsLens = .all) async -> FindingsModel {
    let environment = ShellEnvironment(backend: backend, clock: fixedClock(F.day))
    let model = FindingsModel(mode: .all, lens: lens, scope: F.scope, environment: environment, pasteboard: TriagePasteboard { _ in }, retryClock: ImmediateClock())
    model.start()
    _ = await eventually { model.feed.phase == .ready }
    await model.settled()
    return model
}

/// pp-03: Findings has one page with four lenses (All, Safe to archive, Conflicts, Agent files); old routes open the
/// right one.
@Suite("Findings lenses")
struct FindingsLensTests {
    @Test("the lenses in the order of the capsules")
    func order() {
        #expect(FindingsLens.allCases == [.all, .safeToArchive, .conflicts, .agentFiles])
    }

    @Test("an old route opens the lens it meant; Held by Quiet Start has no lens and opens All")
    func routes() {
        #expect(FindingsLens(route: nil) == .all)
        #expect(FindingsLens(route: .safeToArchive) == .safeToArchive)
        #expect(FindingsLens(route: .conflicts) == .conflicts)
        #expect(FindingsLens(route: .agentFiles) == .agentFiles)
        #expect(FindingsLens(route: .heldByQuietStart(repoID: "r_1")) == .all)
    }

    @Test("each lens holds the findings it names")
    func contains() {
        let rows = Dictionary(uniqueKeysWithValues: F.sample.map { ($0.findingID, $0) })
        let archive = Set(rows.filter { FindingsLens.safeToArchive.contains($0.value) }.keys)
        #expect(archive == ["f5", "f9"], "exact duplicates and islands, not 'not linked from anywhere'")
        #expect(Set(rows.filter { FindingsLens.conflicts.contains($0.value) }.keys) == ["f10"])
        #expect(Set(rows.filter { FindingsLens.agentFiles.contains($0.value) }.keys) == ["f7", "f8"])
        #expect(rows.allSatisfy { FindingsLens.all.contains($0.value) })
        let conflictByRule = F.row("c1", title: "Two notes conflict", path: "a.md", category: .integrity, rule: "authority.conflict")
        #expect(FindingsLens.conflicts.contains(conflictByRule), "a rule with 'conflict' in its name belongs to Conflicts")
    }

    @Test("counts: All counts everything, Safe to archive only the open ones, and a lens with nothing has no entry")
    func counts() {
        let counts = FindingsLens.counts(of: F.sample)
        #expect(counts[.all] == 10)
        #expect(counts[.safeToArchive] == 2)
        #expect(counts[.conflicts] == 1)
        #expect(counts[.agentFiles] == 2)
        var closed = F.sample
        for index in closed.indices where closed[index].findingID == "f5" { closed[index].state = .dismissed }
        #expect(FindingsLens.counts(of: closed)[.safeToArchive] == 1, "a dismissed duplicate no longer counts as safe to archive")
        #expect(FindingsLens.counts(of: [])[.conflicts] == nil)
        #expect(FindingsLens.counts(of: [])[.all] == 0)
    }

    @Test("every lens has a name, a tooltip and a symbol in both word registers")
    func words() {
        for lens in FindingsLens.allCases {
            for register in [WordRegister.plain, .technical] {
                #expect(!lens.title(register: register).isEmpty)
                #expect(!lens.help(register: register).isEmpty)
            }
            #expect(!lens.symbolName.isEmpty)
        }
        #expect(Set(FindingsLens.allCases.map(\.symbolName)).count == 4, "each capsule has its own symbol")
        #expect(Set(FindingsLens.allCases.map { $0.title(register: .plain) }).count == 4)
    }

    @MainActor
    @Test("switching the lens rebuilds the list, clears the selection, and the counts cover every lens")
    func switching() async {
        let model = await started(FindingsScriptBackend(rows: F.sample))
        #expect(model.lens == .all)
        #expect(model.mode == .all)
        #expect(model.visibleCount == 10)
        #expect(model.lensCounts[.conflicts] == 1)
        #expect(model.lensCounts[.agentFiles] == 2)
        model.selection = ["f1"]
        model.lens = .agentFiles
        #expect(model.selection.isEmpty)
        await model.settled()
        #expect(model.visibleCount == 2)
        #expect(Set(model.rows.map(\.findingID)) == ["f7", "f8"])
        #expect(model.lensCounts[.all] == 10, "counts stay those of everything loaded, not of the shown lens")
        model.lens = .conflicts
        await model.settled()
        #expect(model.rows.map(\.findingID) == ["f10"])
        model.lens = .all
        await model.settled()
        #expect(model.visibleCount == 10)
    }

    @MainActor
    @Test("the archive lens is the archive mode: kinds in the design's order, and the root clutter is read")
    func archiveLens() async {
        let backend = FindingsScriptBackend(rows: F.archiveRows(), documents: F.documents(rootFiles: 12, artifacts: 5))
        let model = await started(backend, lens: .safeToArchive)
        #expect(model.lens == .safeToArchive)
        #expect(model.mode == .safeToArchive)
        #expect(model.sections.map(\.id) == ["sessionArtifacts", "completedPlans", "superseded", "exactDuplicates", "islands"])
        _ = await eventually { if case .ready = model.clutter { true } else { false } }
        if case let .ready(clutter) = model.clutter { #expect(clutter.markdownFiles == 12) } else { Issue.record("clutter was not read") }
        model.lens = .all
        #expect(model.mode == .all, "leaving the lens leaves the archive mode")
    }

    @MainActor
    @Test("a model made for the archive mode starts on the archive lens")
    func legacyMode() {
        let environment = ShellEnvironment(backend: FindingsScriptBackend(), clock: fixedClock(F.day))
        let model = FindingsModel(mode: .safeToArchive, scope: F.scope, environment: environment)
        #expect(model.lens == .safeToArchive)
        #expect(model.mode == .safeToArchive)
    }
}

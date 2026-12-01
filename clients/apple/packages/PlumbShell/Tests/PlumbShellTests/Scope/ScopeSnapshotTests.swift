import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import PlumbSnapshotSupport
import SwiftUI
import Testing

private let repo = "r_9776797959db"

/// Four-mode snapshots of the Scope pill label, its menu content and the commit or tag sheet (APP_DESIGN 4.2). The system
/// menu itself cannot be drawn off screen, so the menu's own `menuContents` is drawn in a column: the same rows, sections
/// and titles the menu lists.
@Suite("Scope: snapshots")
@MainActor
struct ScopeSnapshotTests {
    private static let pillSize = CGSize(width: 420, height: 44)
    private static let menuSize = CGSize(width: 420, height: 340)
    private static let sheetSize = CGSize(width: 420, height: 360)

    private func scope(_ kind: ScopeKind, _ name: String?, commit: String? = nil) -> Scope {
        Scope(repoID: repo, kind: kind, name: name, commit: commit)
    }

    private func row(_ kind: ScopeKind, _ name: String, agent: String? = nil, docs: Int64? = nil, conflicts: Int64 = 0, commit: String? = nil) -> ScopeRow {
        ScopeRow(
            scope: scope(kind, name, commit: commit), label: name, agent: agent,
            notInMain: docs.map { NotInMain(docs: $0, conflicts: conflicts, findings: 0) }
        )
    }

    private var rows: [ScopeRow] {
        [
            row(.default, "main"),
            row(.worktree, "wt-billing", agent: "Claude Code", docs: 3, conflicts: 1),
            row(.worktree, "wt-docs"),
            row(.branch, "feature/export", docs: 2),
            row(.branch, "release/1.2", docs: 1, conflicts: 2),
            row(.commit, "v1.1.0", commit: "9c1e4b7a0d2f"),
        ]
    }

    private func model(scope selection: ScopeSelection = .defaultBranch, dirty: Int64 = 3, listed: [ScopeRow]? = nil) async -> ScopeModel {
        let window = WindowModel(
            route: WindowRoute(repo: .repo(id: repo), scope: selection),
            defaults: UserDefaults(suiteName: "plumb.scope.snap.\(UUID().uuidString)") ?? .standard
        )
        let result = ScopesListResult(
            current: scope(.default, "main"), defaultBranch: "main", workingTreeDirty: dirty, scopes: listed ?? rows, nextCursor: nil,
            meta: ResultMeta(snapshotID: "s", generation: 1, indexedAt: ShellSnapshot.now, stale: false)
        )
        let model = ScopeModel(window: window) { _ in result }
        model.repoName = "Telltale"
        await model.reload()
        return model
    }

    private func snap(
        _ view: some View, named name: String, size: CGSize, modes: [DSSnapshotMode] = DSSnapshotMode.allCases,
        testName: String = #function, line: UInt = #line
    ) async {
        for mode in modes {
            ShellSnapshot.assert(view.background(Color.ds.bgContent), named: name, size: size, modes: [mode], testName: testName, line: line)
            // One mode per render, then a real pause: the model suites wait on the main actor with 5 s deadlines, and a
            // bare yield hands them one turn per render (lesson 9).
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    @Test("pill label: default scope with the uncommitted count, a branch with the glyph, a worktree, the working tree and a past tag")
    func pillLabels() async {
        var pills: [ScopePill] = []
        for selection in [
            ScopeSelection.defaultBranch, .branch(name: "feature/export"), .worktree(name: "wt-billing"), .workingTree,
            .commit(id: "9c1e4b7a0d2f", tag: "v1.1.0"),
        ] {
            pills.append(ScopePill(model: await model(scope: selection)))
        }
        let column = VStack(alignment: .leading, spacing: 4) {
            ForEach(Array(pills.enumerated()), id: \.offset) { $0.element }
        }
        .padding(8)
        .frame(width: Self.pillSize.width, alignment: .leading)
        await snap(column, named: "pills", size: CGSize(width: Self.pillSize.width, height: 5 * 36 + 16))
    }

    @Test("menu content: worktrees with the agent badge, branches, tags, Not yet in main rows, the current scope checked")
    func menuContent() async {
        let model = await model(scope: .worktree(name: "wt-billing"))
        let column = VStack(alignment: .leading, spacing: 4) {
            ScopePill(model: model).menuContents
        }
        .buttonStyle(.plain)
        .font(.ds.body)
        .padding(12)
        .frame(width: Self.menuSize.width, alignment: .leading)
        await snap(column, named: "menu", size: Self.menuSize)
    }

    @Test("the commit or tag sheet: search field over scopes.list with the matching rows, and a sheet with nothing loaded yet searching")
    func pickerSheet() async {
        // The picker has a model of its own (qa-08), so it is handed one that is already loaded: otherwise the first
        // render catches its first search under way and the four modes do not draw the same sheet.
        let model = await model()
        let list = model.makePickerModel()
        await list.reload()
        await snap(ScopePicker(model: model, list: list).frame(width: Self.sheetSize.width, height: Self.sheetSize.height), named: "picker", size: Self.sheetSize)
        // A list with no rows searches as soon as the sheet appears (the picker never shows an empty list without
        // trying), so what a person sees first is "Searching…" with Switch dimmed, not an unexplained blank.
        let none = await self.model(listed: [])
        let empty = none.makePickerModel()
        await empty.reload()
        await snap(ScopePicker(model: none, list: empty).frame(width: Self.sheetSize.width, height: Self.sheetSize.height), named: "picker-searching", size: Self.sheetSize, modes: [.light])
    }

    @Test("Differentiate Without Color: the non-default pill keeps its glyph and the menu its words")
    func differentiateWithoutColor() async {
        let model = await model(scope: .branch(name: "feature/export"))
        let view = ScopePill(model: model).padding(8).frame(width: Self.pillSize.width, alignment: .leading)
            .environment(\.dsOverrides, DSAppearanceOverrides(differentiateWithoutColor: true))
        await snap(view, named: "pill-branch-dwc", size: Self.pillSize, modes: [.light])
    }
}

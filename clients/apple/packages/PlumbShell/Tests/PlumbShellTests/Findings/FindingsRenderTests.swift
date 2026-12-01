import AppKit
import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import SwiftUI
import Testing

private typealias F = FindingsFixtures

/// Draws the Findings, Safe to archive and Agent Context screens in light and dark to PNG for review
/// (design/Renders/findings/, design/Renders/agent-context/): the full screen, a filtered one, and the empty and indexing
/// states. Only when `PLUMB_RENDER_FINDINGS` is set (`1` is the repository's design/Renders); the renders are for people to
/// look at, not references to compare.
@MainActor
@Suite("Findings renders")
struct FindingsRenderTests {
    private static var root: URL? {
        guard let value = ProcessInfo.processInfo.environment["PLUMB_RENDER_FINDINGS"], !value.isEmpty else { return nil }
        if value != "1" { return URL(fileURLWithPath: value, isDirectory: true) }
        var url = URL(fileURLWithPath: #filePath)
        for _ in 0 ..< 8 { url.deleteLastPathComponent() }
        return url.appending(path: "design/Renders", directoryHint: .isDirectory)
    }

    private static let size = CGSize(width: 1180, height: 700)

    private func environment(_ backend: FindingsScriptBackend) -> ShellEnvironment {
        ShellEnvironment(backend: backend, clock: fixedClock(F.day), documentOpening: DocumentOpening { _ in })
    }

    private func findingsModel(_ backend: FindingsScriptBackend, mode: FindingsModel.Mode = .all) async -> FindingsModel {
        let model = FindingsModel(mode: mode, scope: F.scope, environment: environment(backend), retryClock: ImmediateClock())
        model.start()
        _ = await eventually { model.feed.phase != .loading }
        return model
    }

    private func write(_ view: some View, area: String, name: String) async throws {
        guard let folder = Self.root?.appending(path: area, directoryHint: .isDirectory) else { return }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        for (suffix, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let png = try await Self.png(of: view, appearance: appearance)
            try png.write(to: folder.appending(path: "\(name)-\(suffix).png"))
        }
    }

    static func png(of view: some View, appearance name: NSAppearance.Name) async throws -> Data {
        let appearance = try #require(NSAppearance(named: name))
        let host = NSHostingView(rootView: view.frame(width: size.width, height: size.height).background(Color.ds.bgContent))
        host.appearance = appearance
        host.frame = CGRect(origin: .zero, size: size)
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.titled], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        window.contentView = host
        host.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        for _ in 0 ..< 4 {
            try await Task.sleep(for: .milliseconds(150))
            host.layoutSubtreeIfNeeded()
            window.displayIfNeeded()
        }
        let bitmap = try #require(host.bitmapImageRepForCachingDisplay(in: host.bounds))
        host.cacheDisplay(in: host.bounds, to: bitmap)
        window.close()
        return try #require(bitmap.representation(using: .png, properties: [:]))
    }

    private func richBackend() -> FindingsScriptBackend {
        let backend = FindingsScriptBackend(rows: F.sample)
        for row in F.sample { backend.with { $0.details[row.findingID] = F.detail(for: row) } }
        return backend
    }

    @Test("Findings")
    func findings() async throws {
        guard Self.root != nil else { return }
        let backend = richBackend()
        let model = await findingsModel(backend)
        model.selection = ["f2"]
        _ = await eventually { model.selectedDetail != nil }
        try await write(FindingsScreen(model: model, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "findings-full")

        let filtered = await findingsModel(backend)
        filtered.category = .instructions
        filtered.selection = ["f8"]
        _ = await eventually { filtered.selectedDetail != nil }
        try await write(FindingsScreen(model: filtered, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "findings-filtered")

        let none = await findingsModel(backend)
        none.searchText = "no such thing"
        try await write(FindingsScreen(model: none, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "findings-nomatch")

        let many = await findingsModel(backend)
        many.selection = ["f1", "f2", "f4"]
        try await write(FindingsScreen(model: many, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "findings-multi")

        let empty = await findingsModel(FindingsScriptBackend())
        try await write(FindingsScreen(model: empty, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "findings-empty")

        let indexingBackend = FindingsScriptBackend()
        indexingBackend.with { $0.listFailure = ShellError(plumbCode: .indexing, messageKey: "error.indexing", retryable: true, details: ["done": "412", "total": "2300"]) }
        let indexing = FindingsModel(mode: .all, scope: F.scope, environment: environment(indexingBackend), retryClock: ManualClock())
        indexing.start()
        _ = await eventually { indexing.feed.phase != .loading }
        try await write(FindingsScreen(model: indexing, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "findings-indexing")
        indexing.stop()

        let failing = FindingsScriptBackend()
        failing.with { $0.listFailure = ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.connectionLost, retryable: true) }
        let offline = FindingsModel(mode: .all, scope: F.scope, environment: environment(failing), retryClock: ImmediateClock())
        offline.start()
        _ = await eventually { if case .failed = offline.feed.phase { true } else { false } }
        try await write(FindingsScreen(model: offline, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "findings-offline")
        offline.stop()
    }

    @Test("Safe to archive")
    func archive() async throws {
        guard Self.root != nil else { return }
        let backend = FindingsScriptBackend(rows: F.archiveRows(), documents: F.documents(rootFiles: 16, artifacts: 5))
        for row in F.archiveRows() { backend.with { $0.details[row.findingID] = F.detail(for: row) } }
        let model = await findingsModel(backend, mode: .safeToArchive)
        _ = await eventually { if case .ready = model.clutter { true } else { false } }
        model.selectAll(in: model.sections[0])
        _ = await eventually { true }
        try await write(FindingsScreen(model: model, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "archive-full")

        let none = await findingsModel(backend, mode: .safeToArchive)
        none.searchText = "zzz"
        try await write(FindingsScreen(model: none, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "archive-filtered")

        let empty = await findingsModel(FindingsScriptBackend(), mode: .safeToArchive)
        try await write(FindingsScreen(model: empty, now: F.day, undoToast: nil, undo: {}), area: "findings", name: "archive-empty")
    }
}

@MainActor
@Suite("Agent Context renders")
struct AgentContextRenderTests {
    private func environment(_ backend: FindingsScriptBackend) -> ShellEnvironment {
        ShellEnvironment(backend: backend, clock: fixedClock(F.day), documentOpening: DocumentOpening { _ in })
    }

    private func model(_ backend: FindingsScriptBackend) async -> AgentContextModel {
        let model = AgentContextModel(scope: F.scope, environment: environment(backend))
        model.start()
        _ = await eventually { model.phase != .loading }
        _ = await eventually { model.problems.feed.phase == .ready }
        return model
    }

    private func write(_ model: AgentContextModel, name: String) async throws {
        guard let root = ProcessInfo.processInfo.environment["PLUMB_RENDER_FINDINGS"], !root.isEmpty else { return }
        var base = URL(fileURLWithPath: root, isDirectory: true)
        if root == "1" {
            base = URL(fileURLWithPath: #filePath)
            for _ in 0 ..< 8 { base.deleteLastPathComponent() }
            base = base.appending(path: "design/Renders", directoryHint: .isDirectory)
        }
        let folder = base.appending(path: "agent-context", directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let view = AgentContextScreen(model: model, now: F.day, undoToast: nil, undo: {})
        for (suffix, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let png = try await FindingsRenderTests.png(of: view, appearance: appearance)
            try png.write(to: folder.appending(path: "\(name)-\(suffix).png"))
        }
    }

    @Test("Agent Context")
    func agentContext() async throws {
        guard ProcessInfo.processInfo.environment["PLUMB_RENDER_FINDINGS"] != nil else { return }
        let backend = FindingsScriptBackend(rows: F.sample, stacks: F.stacks, directives: F.directives)
        for row in F.sample { backend.with { $0.details[row.findingID] = F.detail(for: row) } }

        let full = await model(backend)
        full.selected = .problem("f8")
        _ = await eventually { full.problems.selectedDetail != nil }
        try await write(full, name: "agent-context-full")

        let stack = await model(backend)
        stack.selected = .stack(stack.loads[0].id)
        try await write(stack, name: "agent-context-agent")

        let filtered = await model(backend)
        filtered.modality = .mustNot
        filtered.folder = "src/billing"
        filtered.selected = .directive(filtered.shownDirectives[2].id)
        try await write(filtered, name: "agent-context-filtered")

        // Checked and possible findings together: the header, the agent rows and the two list sections must agree.
        let mixed = FindingsScriptBackend(
            rows: [
                F.row("c1", title: "CLAUDE.md says never push, with no scope or end date", path: "CLAUDE.md", line: 5, category: .instructions, severity: .high, rule: "instructions.absolute_unscoped"),
                F.row("p1", title: "CLAUDE.md and AGENTS.md may give opposite instructions about the test runner", path: "CLAUDE.md", line: 9, category: .instructions, state: .suspected, basis: .inferred, rule: "instructions.conflict"),
                F.row("p2", title: "AGENTS.md and CLAUDE.md may give opposite instructions about the package manager", path: "AGENTS.md", line: 12, category: .instructions, severity: .high, state: .suspected, basis: .inferred, rule: "instructions.conflict"),
            ],
            stacks: F.stacks, directives: F.directives
        )
        let possible = await model(mixed)
        _ = await eventually { possible.problems.visibleCount == 3 }
        try await write(possible, name: "agent-context-possible")

        let empty = await model(FindingsScriptBackend())
        try await write(empty, name: "agent-context-empty")
    }
}

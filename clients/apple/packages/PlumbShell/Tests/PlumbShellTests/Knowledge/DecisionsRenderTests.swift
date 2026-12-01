import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import SwiftUI
import Testing

/// b2-29 renders for review (quality bar 8): the Decisions and Ideas screens and pages in light and dark, written as PNGs to
/// design/Renders/decisions/ and design/Renders/ideas/ (git ignored). The data is the demo daemon's own answers, dumped by
/// `PLUMB_DUMP_DECISIONS=design/Renders/decisions go test -run TestDumpDemoDecisions ./internal/demo/reader/` (in backend).
/// Runs only with PLUMB_RENDER_DECISIONS=1.
@MainActor
@Suite("Decisions and Ideas: renders")
struct DecisionsRenderTests {
    private static var root: URL {
        URL(fileURLWithPath: #filePath).deletingLastPathComponent().appending(path: "../../../../../../../design/Renders").standardizedFileURL
    }

    private func load<T: Decodable>(_ name: String, as _: T.Type) throws -> T {
        try PlumbCoding.makeDecoder().decode(T.self, from: Data(contentsOf: Self.root.appending(path: "decisions/\(name)")))
    }

    private func ready<Row: Hashable & Sendable>(_ rows: [Row]) async -> KnowledgeListModel<Row> {
        let model = KnowledgeListModel<Row>(repoID: "r", backend: LibraryTestBackend()) { _ in ListPage(rows: rows, next: nil) }
        model.start()
        for _ in 0 ..< 200 where model.phase != .ready { try? await Task.sleep(for: .milliseconds(10)) }
        return model
    }

    @Test("render the Decisions and Ideas screens and pages")
    func render() async throws {
        guard ProcessInfo.processInfo.environment["PLUMB_RENDER_DECISIONS"] == "1" else { return }
        let decisions = try load("decisions.json", as: DecisionsListResult.self).decisions
        let ideas = try load("ideas.json", as: IdeasListResult.self).ideas
        var loaded: [String: DecisionsGetResult] = [:]
        for d in decisions { loaded[d.key] = try load("decision-\(d.key).json", as: DecisionsGetResult.self) }
        let pages = loaded
        let model = await ready(decisions)
        let ideaModel = await ready(ideas)
        let detail = KnowledgeDetailModel<DecisionsGetResult> { key in
            guard let page = pages[key] else { throw CancellationError() }
            return page
        }
        let opening = DocumentOpening { _ in }
        let editor = EditorOpening { _ in }
        let poll = try #require(model.entries.first { $0.row.key == "poll-at-10-hz" })
        let redis = try #require(model.entries.first { $0.row.key == "use-redis-for-rate-limiting" })
        let sqlite = try #require(model.entries.first { $0.row.key == "store-trip-logs-in-sqlite" })
        let event = try #require(ideaModel.entries.first { $0.row.key == "can-event-subscriptions" })
        let ble = try #require(ideaModel.entries.first { $0.row.key == "ble-mesh-relay" })
        let nav = KnowledgeNavigation { _, _ in }
        let actions = KnowledgeActions(repoID: "r", documentOpening: opening, editorOpening: editor, navigation: nav)

        for (name, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let size = CGSize(width: 1280, height: 720)
            await detail.show(poll.row.key)
            await snap("decisions", "decisions-list.\(name)", appearance, size) {
                DecisionsScreen(model: model, detail: detail, repoID: "r", documentOpening: opening, editorOpening: editor, selection: poll.id, mode: .list)
                    .environment(\.knowledgeNavigation, nav)
            }
            await snap("decisions", "decisions-by-status.\(name)", appearance, size) {
                DecisionsScreen(model: model, detail: detail, repoID: "r", documentOpening: opening, editorOpening: editor, selection: poll.id, grouping: .status, mode: .list)
                    .environment(\.knowledgeNavigation, nav)
            }
            var rejected = DecisionsViewState.Filters()
            rejected.status = "rejected"
            await detail.show(redis.row.key)
            await snap("decisions", "decisions-filtered-rejected.\(name)", appearance, size) {
                DecisionsScreen(model: model, detail: detail, repoID: "r", documentOpening: opening, editorOpening: editor, selection: redis.id, filters: rejected, mode: .list)
                    .environment(\.knowledgeNavigation, nav)
            }
            var nothing = DecisionsViewState.Filters()
            nothing.search = "zzzz"
            await snap("decisions", "decisions-nothing-matches.\(name)", appearance, size) {
                DecisionsScreen(model: model, detail: detail, repoID: "r", documentOpening: opening, editorOpening: editor, filters: nothing, mode: .list)
            }
            await detail.show(poll.row.key)
            await snap("decisions", "decision-page-poll.\(name)", appearance, CGSize(width: 720, height: 1100)) {
                DecisionPage(row: poll.row, model: detail, reloads: 0, actions: actions) { _ in }
            }
            await detail.show(redis.row.key)
            await snap("decisions", "decision-page-redis.\(name)", appearance, CGSize(width: 720, height: 820)) {
                DecisionPage(row: redis.row, model: detail, reloads: 0, actions: actions) { _ in }
            }
            await detail.show(sqlite.row.key)
            await snap("decisions", "decision-page-replaces.\(name)", appearance, CGSize(width: 720, height: 760)) {
                DecisionPage(row: sqlite.row, model: detail, reloads: 0, actions: actions) { _ in }
            }
            await snap("decisions", "decisions-indexing.\(name)", appearance, CGSize(width: 800, height: 480)) {
                KnowledgeIndexingView(indexing: KnowledgeIndexing(done: 412, total: 2300))
            }
            await snap("decisions", "decisions-empty.\(name)", appearance, CGSize(width: 800, height: 480)) {
                ContentUnavailableView {
                    Label { Text(ShellText.knowledge("knowledge.decisions.empty")) } icon: { Image(systemName: "signpost.right.and.left") }
                } description: { Text(ShellText.knowledge("knowledge.decisions.emptyMessage")) }
            }

            await snap("ideas", "ideas-list.\(name)", appearance, size) {
                IdeasScreen(model: ideaModel, repoID: "r", documentOpening: opening, editorOpening: editor, selection: event.id)
                    .environment(\.knowledgeNavigation, nav)
            }
            await snap("ideas", "ideas-by-system.\(name)", appearance, size) {
                IdeasScreen(model: ideaModel, repoID: "r", documentOpening: opening, editorOpening: editor, selection: ble.id, grouping: .system)
                    .environment(\.knowledgeNavigation, nav)
            }
            await snap("ideas", "idea-page-event-subscriptions.\(name)", appearance, CGSize(width: 720, height: 800)) {
                IdeaPage(row: event.row, actions: actions)
            }
            await snap("ideas", "idea-page-abandoned.\(name)", appearance, CGSize(width: 720, height: 420)) {
                IdeaPage(row: ble.row, actions: actions)
            }
        }
        model.stop()
        ideaModel.stop()
    }

    private func snap(_ area: String, _ name: String, _ appearanceName: NSAppearance.Name, _ size: CGSize, @ViewBuilder _ content: () -> some View) async {
        let appearance = NSAppearance(named: appearanceName)
        let host = NSHostingView(rootView: content().frame(width: size.width, height: size.height).environment(\.locale, Locale(identifier: "en_US")))
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.titled], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        host.appearance = appearance
        host.frame = CGRect(origin: .zero, size: size)
        window.contentView = host
        window.orderFrontRegardless()
        for _ in 0 ..< 20 {
            try? await Task.sleep(for: .milliseconds(25))
            host.layoutSubtreeIfNeeded()
            host.displayIfNeeded()
        }
        defer { window.close() }
        guard let rep = host.bitmapImageRepForCachingDisplay(in: host.bounds) else { return }
        host.cacheDisplay(in: host.bounds, to: rep)
        guard let png = rep.representation(using: .png, properties: [:]) else { return }
        let dir = Self.root.appending(path: area)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        try? png.write(to: dir.appending(path: "\(name).png"))
    }
}

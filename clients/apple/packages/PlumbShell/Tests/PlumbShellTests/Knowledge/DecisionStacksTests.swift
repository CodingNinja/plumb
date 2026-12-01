import AppKit
import Foundation
import PlumbClient
@testable import PlumbShell
import SwiftUI
import Testing

/// Replaced decisions stack behind the decision that replaced them (stk-01): what goes where, that nothing vanishes when
/// the replacement is not shown, and that the counts do not drop when cards stack.
private func row(_ key: String, replacedBy: String? = nil, status: String? = nil) -> DecisionRow {
    DecisionRow(key: key, title: key, status: status ?? (replacedBy == nil ? "accepted" : "superseded"), sourceKind: "adr", basis: .observed, supersededBy: replacedBy)
}

private func groups(_ spec: [(String, [DecisionRow])]) -> [KnowledgeGroup<DecisionRow>] {
    var id = 0
    return spec.map { title, rows in
        KnowledgeGroup(id: title, title: title, entries: rows.map { id += 1; return ListEntry(id: id, row: $0) })
    }
}

private func keys(_ result: [DecisionStackGroup]) -> [[String]] {
    result.map { $0.stacks.map { ([$0.top] + $0.under).map(\.row.key).joined(separator: "<") } }
}

@Suite("Decision stacks")
struct DecisionStacksTests {
    @Test("a replaced decision sits behind the one that replaced it; a chain stacks behind its newest, nearest first")
    func chain() {
        let input = groups([("Engine", [row("A", replacedBy: "B"), row("C"), row("B", replacedBy: "C"), row("D")])])
        let result = DecisionStacks.make(input, stacked: true)
        #expect(keys(result) == [["C<B<A", "D"]])
        #expect(result[0].count == 2 && result[0].stackedCount == 2)
        #expect(DecisionStacks.canStack(input))
    }

    @Test("unstacked, every decision is its own card, as before")
    func unstacked() {
        let input = groups([("Engine", [row("A", replacedBy: "B"), row("B")])])
        #expect(keys(DecisionStacks.make(input, stacked: false)) == [["A", "B"]])
    }

    @Test("a replaced decision whose replacement is not shown stays a card of its own")
    func replacementNotShown() {
        let input = groups([("Engine", [row("A", replacedBy: "Z"), row("B")])])
        #expect(keys(DecisionStacks.make(input, stacked: true)) == [["A", "B"]])
        #expect(!DecisionStacks.canStack(input))
    }

    @Test("grouped by status, replaced decisions join their replacement's group and an emptied group is dropped")
    func acrossGroups() {
        let input = groups([("Accepted", [row("B")]), ("Replaced", [row("A", replacedBy: "B")])])
        let result = DecisionStacks.make(input, stacked: true)
        #expect(keys(result) == [["B<A"]])
        #expect(result.map(\.title) == ["Accepted"] && result[0].count == 1 && result[0].stackedCount == 1)
    }

    @Test("a loop in the records does not hang and keeps every decision")
    func loop() {
        let input = groups([("Engine", [row("A", replacedBy: "B"), row("B", replacedBy: "A")])])
        #expect(keys(DecisionStacks.make(input, stacked: true)) == [["A", "B"]])
        // A chain that runs into a loop further on stays put too.
        let tail = groups([("Engine", [row("X", replacedBy: "A"), row("A", replacedBy: "B"), row("B", replacedBy: "A")])])
        #expect(keys(DecisionStacks.make(tail, stacked: true)) == [["X", "A", "B"]])
    }

    @Test("the stack words name the number and never leak a key")
    func words() {
        for n in [1, 3] {
            for text in [DecisionStackWords.show(n), DecisionStackWords.hide(n), DecisionStackWords.spoken(n), DecisionStackWords.stacked(n), DecisionStackWords.row(n)] {
                #expect(text.contains("\(n)") && !text.contains("%") && !text.hasPrefix("decision."))
            }
        }
        for text in [DecisionStackWords.help, DecisionStackWords.rowHelp, DecisionStackWords.menuTitle, DecisionStackWords.menuHelp] {
            #expect(!text.isEmpty && !text.hasPrefix("decision."))
        }
    }

    @Test("the counts come from the String Catalog's plural rules: one and many read right")
    func plurals() {
        #expect(DecisionStackWords.show(1) == "Show 1 replaced decision")
        #expect(DecisionStackWords.show(3) == "Show 3 replaced decisions")
        #expect(DecisionStackWords.stacked(1) == "1 replaced decision stacked")
        #expect(DecisionStackWords.spoken(2) == "2 replaced decisions are stacked behind it")
    }

    @Test("a row of the narrow column says how many are stacked behind it, and its tooltip says why")
    func columnRow() {
        let card = DecisionCardContent.make(row("B"), register: .plain)
        let plain = DecisionRowContent(key: "B", card: card)
        let stacked = DecisionRowContent(key: "B", card: card, behind: 2)
        #expect(stacked.healthText == plain.healthText + " · " + DecisionStackWords.row(2))
        #expect(stacked.healthHelp.hasPrefix(plain.healthHelp) && stacked.healthHelp.contains(DecisionStackWords.rowHelp))
    }
}

/// Pictures of the stacked and unstacked Cards, for a person to look at. Runs only with PLUMB_RENDER_STACKS set to the
/// folder the pictures go in.
@MainActor
@Suite("Decision stacks: renders")
struct DecisionStacksRenderTests {
    @Test("render Cards stacked and unstacked, light and dark")
    func render() async throws {
        guard let out = ProcessInfo.processInfo.environment["PLUMB_RENDER_STACKS"] else { return }
        let day: TimeInterval = 86_400
        func d(_ key: String, _ title: String, _ status: String, by: String? = nil, byTitle: String? = nil, ago: Double) -> DecisionRow {
            DecisionRow(
                key: key, title: title, status: status, sourceKind: "adr", basis: .observed, decidedAt: Date(timeIntervalSinceNow: -ago * day),
                decision: title + ".", supersededBy: by, subsystem: "engine", subsystemTitle: "Engine Trim", supersededByTitle: byTitle, tripwiresSet: status == "accepted" ? 2 : nil)
        }
        let rows = [
            d("events", "Use events, not polling", "accepted", ago: 20),
            d("poll-10", "Poll at 10 Hz", "superseded", by: "events", byTitle: "Use events, not polling", ago: 200),
            d("poll-1", "Poll once a second", "superseded", by: "poll-10", byTitle: "Poll at 10 Hz", ago: 400),
            d("sqlite", "Store trip logs in SQLite", "accepted", ago: 60),
            d("csv", "Store trip logs as CSV files", "superseded", by: "sqlite", byTitle: "Store trip logs in SQLite", ago: 300),
            d("redis", "Use Redis for rate limiting", "rejected", ago: 90),
        ]
        let model = KnowledgeListModel<DecisionRow>(repoID: "r", backend: LibraryTestBackend()) { _ in ListPage(rows: rows, next: nil) }
        model.start()
        for _ in 0 ..< 200 where model.phase != .ready { try? await Task.sleep(for: .milliseconds(10)) }
        let detail = KnowledgeDetailModel<DecisionsGetResult> { _ in throw CancellationError() }
        for stacked in [true, false] {
            UserDefaults.standard.set(stacked, forKey: "decisions.stackReplaced")
            for (name, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
                for grouping in [DecisionsViewState.Grouping.system, .status] {
                    await snap(URL(fileURLWithPath: out).appending(path: "stacks-\(stacked ? "on" : "off")-\(grouping.rawValue).\(name).png"), appearance) {
                        DecisionsScreen(model: model, detail: detail, repoID: "r", documentOpening: nil, grouping: grouping, mode: .cards)
                    }
                }
                let events = try #require(model.entries.first { $0.row.key == "events" })
                await snap(URL(fileURLWithPath: out).appending(path: "stacks-\(stacked ? "on" : "off")-list.\(name).png"), appearance) {
                    DecisionsScreen(model: model, detail: detail, repoID: "r", documentOpening: nil, selection: events.id, mode: .list)
                }
            }
        }
        UserDefaults.standard.removeObject(forKey: "decisions.stackReplaced")
    }

    private func snap(_ file: URL, _ appearanceName: NSAppearance.Name, @ViewBuilder _ content: () -> some View) async {
        let size = CGSize(width: 1100, height: 700)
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
        try? FileManager.default.createDirectory(at: file.deletingLastPathComponent(), withIntermediateDirectories: true)
        try? rep.representation(using: .png, properties: [:])?.write(to: file)
    }
}

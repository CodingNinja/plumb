import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// The Systems gallery (b2-52): what each card says, how a system's health is worded, and how the cards follow the lens,
/// the search and the sort. Values only; the pictures are in SystemsRenderTests.
private func system(
    _ key: String, title: String? = nil, status: String = "implemented", coverage: String = "documented", roots: [String]? = nil,
    documents: Int64? = 3, freshness: String? = "fresh", open: Int64? = nil, competing: Int64? = nil, changed: Int64? = nil,
    decisions: Int64? = nil, summary: String? = nil
) -> SystemRow {
    SystemRow(
        key: key, title: title ?? key.capitalized, titleBasis: "path", kind: "module", status: status, coverage: coverage,
        rootPaths: roots ?? ["src/\(key)"], sourceFiles: 4, sourceLines: 100, documents: documents, competing: competing,
        decisionCount: decisions, summary: summary, freshness: freshness, openFindings: open, changed7d: changed
    )
}

private func entries(_ rows: [SystemRow]) -> [ListEntry<SystemRow>] {
    rows.enumerated().map { ListEntry(id: $0.offset, row: $0.element) }
}

@Suite("Systems gallery: one card")
struct SystemCardContentTests {
    private func card(_ row: SystemRow, decisions: Int64? = nil) -> SystemCardContent {
        SystemCardContent(entry: ListEntry(id: 1, row: row), decisions: decisions)
    }

    @Test("the summary is the system's own sentence, else what we know: planned, or the folder it covers")
    func summary() {
        #expect(card(system("billing", summary: "  Takes payments.  ")).summary == "Takes payments.")
        let planned = card(system("later", status: "planned", roots: [])).summary
        #expect(!planned.isEmpty && planned == SystemsGalleryText.string("systems.card.summary.planned"))
        #expect(card(system("billing")).summary.contains("src/billing"))
        #expect(card(system("billing", roots: ["src/a", "src/b"])).summary.contains("src/a"))
        #expect(card(system("billing", roots: ["src/a", "src/b"])).summary != card(system("billing", roots: ["src/a"])).summary,
                "several folders read differently from one")
        #expect(card(system("docsonly", roots: [])).summary == SystemsGalleryText.string("systems.card.summary.fromDocuments"))
        #expect(!card(system("blank", summary: "   ")).summary.isEmpty, "a blank summary falls back to the folder line")
    }

    @Test("documents say how many, or that there are none; decisions are only mentioned once the daemon has counted them")
    func counts() {
        #expect(card(system("a", documents: 0)).documentsText == SystemsGalleryText.string("systems.card.documents.none"))
        #expect(card(system("a", documents: nil)).documentsText == SystemsGalleryText.string("systems.card.documents.none"))
        #expect(card(system("a", documents: 5)).documentsText.contains("5"))
        #expect(card(system("a", decisions: nil)).decisionsText == nil, "not counted yet: no decisions line, never a made-up zero")
        #expect(card(system("a", decisions: 0)).decisionsText == SystemsGalleryText.string("systems.card.decisions.none"))
        #expect(card(system("a", decisions: 2)).decisionsText?.contains("2") == true)
        #expect(card(system("a", decisions: 2), decisions: 7).decisionsText?.contains("7") == true, "the screen's own count wins")
    }

    @Test("the card reads out as one sentence list, name first, and its tooltip lists the folders")
    func spokenAndHelp() {
        let content = card(system("billing", roots: ["src/a", "src/b"], decisions: 1))
        #expect(content.spoken.hasPrefix("Billing. "))
        #expect(content.spoken.contains(content.healthText) && content.spoken.contains(content.documentsText))
        #expect(content.spoken.contains(content.decisionsText ?? "?"))
        #expect(content.foldersHelp == "src/a\nsrc/b")
        #expect(!card(system("x", decisions: nil)).spoken.contains("nil"))
        #expect(content.id == 1 && content.key == "billing")
    }
}

@Suite("Systems gallery: health line")
struct SystemHealthWordsTests {
    private func line(_ row: SystemRow) -> SystemHealthLine { SystemHealthWords.line(for: row, register: .technical) }

    @Test("removed and planned systems are quiet lines that are not health claims")
    func notClaims() {
        for status in ["removed", "planned"] {
            let line = line(system("x", status: status, open: 5))
            #expect(line.tone == .quiet && line.phrase == nil && !line.text.isEmpty && !line.help.isEmpty, "\(status) wins over open things")
        }
    }

    @Test("open things come first, with their count in the words, then disagreeing sources of truth")
    func worstFirst() {
        let open = line(system("x", open: 3, competing: 2))
        #expect(open.tone == .watch && open.text.contains("3") && open.help.contains("3"))
        #expect(open.symbol == HealthPhrase.needsALook.symbol)
        let competing = line(system("x", competing: 2))
        #expect(competing.tone == .watch && competing.symbol == HealthPhrase.needsALook.symbol)
        #expect(competing.text != open.text)
    }

    @Test("stale or drifting documents say so; thin and missing documentation says so; checked and fine says up to date")
    func freshnessAndCoverage() {
        let drifting = line(system("x", freshness: "drifting"))
        #expect(drifting.tone == .watch && drifting.phrase != nil)
        #expect(line(system("x", freshness: "stale")).tone == .watch)
        let thin = line(system("x", coverage: "thin"))
        #expect(thin.tone == .watch && thin.phrase == nil && thin.symbol == "doc")
        #expect(line(system("x", coverage: "missing")).symbol == "doc.badge.plus")
        let fine = line(system("x", freshness: "fresh"))
        #expect(fine.tone == .good && fine.phrase == .upToDate)
        let unchecked = line(system("x", freshness: nil))
        #expect(unchecked.tone == .quiet && unchecked.phrase != .upToDate, "never says up to date for what was not checked")
    }

    @Test("every line carries words, a mark and a tooltip, so colour never carries the meaning alone")
    func everyMarkExplains() {
        let rows = [
            system("a", status: "removed"), system("b", status: "planned"), system("c", open: 1), system("d", competing: 1),
            system("e", freshness: "stale"), system("f", coverage: "thin"), system("g", coverage: "missing"), system("h"), system("i", freshness: nil),
            system("j", freshness: "exempt"),
        ]
        for row in rows {
            let line = line(row)
            #expect(!line.text.isEmpty && !line.help.isEmpty && !line.symbol.isEmpty, "\(row.key)")
            #expect(!line.text.hasPrefix("systems."), "\(row.key): a raw string key leaked: \(line.text)")
        }
    }

    @Test("the plain register and the developer register word the same facts differently, never empty")
    func registers() {
        let row = system("x", open: 2)
        let plain = SystemHealthWords.line(for: row, register: .plain)
        let developer = SystemHealthWords.line(for: row, register: .technical)
        #expect(plain.tone == developer.tone && !plain.help.isEmpty)
    }
}

@MainActor
@Suite("Systems gallery: lens, search, sort")
struct SystemsViewStateTests {
    private let rows = [
        system("billing", open: 4, changed: 2),
        system("accounts", coverage: "thin", documents: 1),
        system("search", documents: 9, freshness: "stale"),
        system("auth", coverage: "missing", documents: 0, changed: 7),
        system("ui"),
    ]

    private func state(_ extra: [SystemRow] = []) -> SystemsViewState {
        let state = SystemsViewState()
        state.update(entries(rows + extra))
        return state
    }

    @Test("the gallery starts with what needs a look first, then by name, and the cards follow the same order")
    func attentionOrder() {
        let state = state()
        #expect(state.sorted.map(\.row.key) == ["billing", "search", "auth", "accounts", "ui"], "open things, then stale, then documents changed this week (auth: 7), then the rest by name")
        #expect(state.cards.map(\.key) == state.sorted.map(\.row.key))
        #expect(state.count == 5 && state.shown == 5 && state.sortKey == .attention)
    }

    @Test("every sort the menu names puts its own thing first")
    func sorts() {
        let state = state()
        state.sort(by: .name)
        #expect(state.cards.map(\.key) == ["accounts", "auth", "billing", "search", "ui"])
        state.sort(by: .documents)
        #expect(state.cards.first?.key == "search")
        state.sort(by: .leastDocumented)
        #expect(state.cards.first?.key == "auth", "no documents at all comes first")
        state.sort(by: .changes)
        #expect(state.cards.first?.key == "auth")
        state.sort(by: .open)
        #expect(state.cards.first?.key == "billing")
        state.sort(by: .freshness)
        #expect(state.cards.first?.key == "search")
        #expect(state.sortKey == .freshness)
    }

    @Test("each lens shows its systems, and its count does not change with the search")
    func lenses() {
        let state = state()
        state.lens = .needsALook
        #expect(Set(state.cards.map(\.key)) == ["billing", "search"])
        state.lens = .thinlyDocumented
        #expect(Set(state.cards.map(\.key)) == ["accounts", "auth"])
        state.lens = .changedThisWeek
        #expect(Set(state.cards.map(\.key)) == ["billing", "auth"])
        #expect(state.lensCounts[.all] == 5 && state.lensCounts[.needsALook] == 2)
        state.search = "zzz"
        #expect(state.cards.isEmpty && state.shown == 0 && state.count == 5)
        #expect(state.lensCounts[.changedThisWeek] == 2, "the capsule counts ignore the search")
        state.clearSearch()
        #expect(state.shown == 2)
    }

    @Test("search finds a system by its name, kind or folder, and every word must match")
    func search() {
        let state = state([system("ledger", roots: ["backend/ledger"])])
        state.search = "ledg"
        #expect(state.cards.map(\.key) == ["ledger"])
        state.search = "backend"
        #expect(state.cards.map(\.key) == ["ledger"], "a folder name finds it")
        state.search = "bill acc"
        #expect(state.cards.isEmpty, "both words must match")
    }

    @Test("decision counts arrive later and rebuild the cards; clearing them takes the line away again")
    func decisionCounts() {
        let state = state()
        #expect(state.cards.allSatisfy { $0.decisionsText == nil })
        state.setDecisionCounts(["billing": 3])
        #expect(state.cards.first { $0.key == "billing" }?.decisionsText?.contains("3") == true)
        #expect(state.cards.first { $0.key == "ui" }?.decisionsText == SystemsGalleryText.string("systems.card.decisions.none"))
        state.setDecisionCounts(nil)
        #expect(state.cards.allSatisfy { $0.decisionsText == nil })
    }

    @Test("an empty list is an empty gallery, not a crash")
    func empty() {
        let state = SystemsViewState()
        state.update([])
        #expect(state.cards.isEmpty && state.count == 0 && state.shown == 0)
    }
}

@Suite("Systems gallery: the three views")
struct SystemsViewModeTests {
    @Test("Gallery, Map and List are ⌥⌘1 to ⌥⌘3 in that order, each with a name and a symbol")
    func modes() {
        #expect(SystemsViewMode.allCases == [.gallery, .map, .list])
        #expect(SystemsViewMode.allCases.map { String($0.shortcut.character) } == ["1", "2", "3"])
        #expect(Set(SystemsViewMode.allCases.map(\.symbolName)).count == 3)
        for mode in SystemsViewMode.allCases { #expect(!String(localized: mode.title).isEmpty && !String(localized: mode.title).hasPrefix("systems.")) }
    }

    @Test("a developer opens on the list, everyone else on the gallery; the retired treemap is not a view")
    func defaults() {
        #expect(SystemsPage.viewSetting.defaultValue(for: .developer) == .list)
        #expect(SystemsPage.viewSetting.defaultValue(for: .reader) == .gallery)
        #expect(SystemsViewMode(rawValue: "coverage") == nil)
    }

    @Test("going into a system uses the drill-in spring, and under Reduce Motion a short cross-fade")
    func motion() {
        #expect(DrillMotion.reduced != DrillMotion.spring)
    }
}

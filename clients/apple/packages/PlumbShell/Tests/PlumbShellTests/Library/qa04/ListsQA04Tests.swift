import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = LibraryFixtures

private var utc: Calendar {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = TimeZone(identifier: "UTC") ?? .gmt
    return calendar
}

private func date(_ day: Int, _ hour: Int = 9) -> Date {
    utc.date(from: DateComponents(year: 2026, month: 11, day: day, hour: hour)) ?? .distantPast
}

/// DOC-03: an index run announces every document; each one lands in its place without a scan and re-sort.
@MainActor
@Suite("Documents: listed events keep path order (qa-04)")
struct DocumentsUpsertTests {
    private func model(_ paths: [String]) -> DocumentsModel {
        let model = DocumentsModel(scope: F.scope, backend: LibraryTestBackend())
        model.rows = DocumentsModel.ordered(paths.map { F.row($0) })
        return model
    }

    @Test("a new document goes in at its place in numeric-aware path order")
    func insertsInOrder() {
        let model = model(["a.md", "docs/9.md", "docs/100.md"])
        model.upsert(F.row("docs/10.md"))
        model.upsert(F.row("0.md"))
        model.upsert(F.row("z.md"))
        #expect(model.rows.map(\.path) == ["0.md", "a.md", "docs/9.md", "docs/10.md", "docs/100.md", "z.md"])
    }

    @Test("a document already listed is replaced, not duplicated")
    func replaces() {
        let model = model(["a.md", "b.md"])
        model.upsert(F.row("b.md", title: "Renamed title"))
        #expect(model.rows.count == 2)
        #expect(model.rows.last?.title == "Renamed title")
    }

    @Test("a document whose path changed moves to its new place")
    func moves() {
        let model = model(["a.md", "b.md", "c.md"])
        model.upsert(F.row("z.md", uid: "d_a.md"))
        #expect(model.rows.map(\.path) == ["b.md", "c.md", "z.md"])
        #expect(model.rows.count == 3)
    }

    @Test("a thousand listed events end in order with no duplicates")
    func storm() {
        let model = model([])
        let paths = (0 ..< 1000).map { "docs/file-\(($0 * 7919) % 1000).md" }
        for path in paths { model.upsert(F.row(path)) }
        #expect(model.rows.count == 1000)
        #expect(model.rows.map(\.path) == DocumentsModel.ordered(model.rows).map(\.path))
    }
}

@Suite("Documents: Date changed reads as Finder's does (qa-04)")
struct DocumentChangedTextTests {
    @Test("today and yesterday are named, older days are dated")
    func names() {
        let now = date(26, 15)
        #expect(DocumentChangedText.string(date(26, 9), now: now, calendar: utc).hasPrefix("Today at"))
        #expect(DocumentChangedText.string(date(25, 9), now: now, calendar: utc).hasPrefix("Yesterday at"))
        let older = DocumentChangedText.string(date(10, 9), now: now, calendar: utc)
        #expect(!older.contains("Today") && !older.contains("Yesterday") && older.contains("2026"))
    }
}

@MainActor
@Suite("Timeline: day groups are built once and grow with each page (qa-04)")
struct TimelineCacheTests {
    private func model(_ entries: [TimelineEntry]) -> TimelineModel {
        let model = TimelineModel(scope: F.scope, backend: LibraryTestBackend())
        model.entries = entries
        return model
    }

    @Test("an older page joins the groups already built, equal to building from scratch")
    func incremental() {
        let first = [F.entry("c4", at: date(26, 12)), F.entry("c3", at: date(26, 8)), F.entry("c2", at: date(25, 16), docs: [F.change("a.md")])]
        let more = [F.entry("c1", at: date(25, 9)), F.entry("c0", at: date(24, 9), docs: [F.change("b.md")])]
        let model = model(first)
        _ = model.sections(calendar: utc)
        model.entries = first + more
        let rebuilt = TimelineSections.build(first + more, calendar: utc)
        // A plain assignment rebuilds; the tail path is what loadMore uses.
        #expect(model.sections(calendar: utc) == rebuilt)
        let grown = TimelineSections.append(to: TimelineSections.build(first, calendar: utc), entries: more[...], calendar: utc)
        #expect(grown == rebuilt)
        #expect(grown.map(\.lines.count) == [2, 3, 2], "the 25th continues across the page boundary")
    }

    @Test("the cache is dropped when an entry changes in place")
    func replacedEntryRebuilds() {
        let model = model([F.entry("c1", at: date(26, 9))])
        #expect(model.sections(calendar: utc).first?.lines.count == 1)
        model.entries = [F.entry("c1", at: date(26, 9), docs: [F.change("a.md")])]
        #expect(model.sections(calendar: utc).first?.lines.count == 2)
    }
}

@Suite("Timeline: plain words and VoiceOver sentences (qa-04)")
struct TimelineWordsTests {
    @Test("a kind never shows as its raw key")
    func kinds() {
        #expect(TimelineWords.kind("commit") == "Commit")
        #expect(TimelineWords.kind("branch_merged") == "Branch merged")
        #expect(TimelineWords.kind("agent_session") == "Agent session")
    }

    @Test("a commit reads as one sentence; a document line says what happened to it")
    func spoken() {
        let commit = F.entry("c1", at: date(26, 9), subject: "Fix the intro")
        #expect(TimelineWords.spoken(.entry(commit)).hasPrefix("Commit: Fix the intro, Dana"))
        #expect(TimelineWords.spoken(.doc(entryID: "c1", change: F.change("docs/a.md", .added))) == "Added: docs/a.md")
    }

    @Test("the note for an assistant names the commit and the documents it changed")
    func brief() throws {
        let commit = F.entry("c1", subject: "Fix the intro", docs: [F.change("docs/a.md", .added)])
        let text = TimelineWords.brief(commit, commit: try #require(commit.commit))
        #expect(text.contains("Fix the intro") && text.contains("abcdef012345") && text.contains("docs/a.md"))
    }
}

@Suite("Rows: file and link helpers (qa-04)")
struct RowCommandsTests {
    @Test("a file is found only with a local checkout")
    func localFile() {
        #expect(LocalFiles.url(root: "/work/repo", path: "docs/a.md")?.path == "/work/repo/docs/a.md")
        #expect(LocalFiles.url(root: nil, path: "docs/a.md") == nil)
        #expect(LocalFiles.url(root: "/work/repo", path: nil) == nil)
        #expect(LocalFiles.url(root: "", path: "a.md") == nil)
    }

    @Test("the note for an assistant carries the title, the full path and the link")
    func documentBrief() {
        let link = PlumbLink(target: .document(repoID: "r_1", docUID: "d_1", anchor: nil))
        let text = DocumentBrief.text(title: "Trim", path: "docs/trim.md", summary: "How trim works", root: "/work/repo", link: link)
        #expect(text == "Trim\n/work/repo/docs/trim.md\nHow trim works\nplumb://repo/r_1/doc/d_1")
    }
}

@Suite("Findings: counts keep a fact and a guess apart (qa-04)")
struct FindingsSplitCountTests {
    private func rows() -> [FindingRow] {
        typealias X = FindingsFixtures
        return [
            X.row("a", title: "A", path: "AGENTS.md", category: .instructions),
            X.row("b", title: "B", path: "AGENTS.md", category: .instructions, state: .suspected),
            X.row("c", title: "C", path: "docs/x.md", category: .consistency, state: .suspected),
            X.row("d", title: "D", path: "docs/y.md", category: .staleness),
            X.row("e", title: "E", path: "docs/z.md", category: .instructions, state: .dismissed),
        ]
    }

    @Test("each lens counts confirmed and suspected findings separately; settled ones count in neither")
    func split() {
        let split = FindingsLens.splitCounts(of: rows())
        #expect(split.needsALook[.agentFiles] == 1 && split.possible[.agentFiles] == 1)
        #expect(split.needsALook[.all] == 2 && split.possible[.all] == 2)
        #expect(split.possible[.conflicts] == 1 && split.needsALook[.conflicts] == nil)
    }

    @Test("the sentence says both numbers, or just the first when nothing is only possible")
    func sentence() {
        #expect(FindingsLens.split(needsALook: 3, possible: 2) == "3 need a look · 2 possible")
        #expect(FindingsLens.split(needsALook: 3, possible: 0) == "3 need a look")
        #expect(FindingsLens.split(needsALook: 0, possible: 0) == nil)
    }

    @Test("a possible finding keeps the word Possible in its page, as its row does")
    func detailMatchesRow() {
        #expect(FindingsWords.health(.suspected) == nil)
        #expect(FindingsWords.state(.suspected) == "Possible")
        #expect(FindingsWords.health(.confirmed) == .needsALook)
    }

    @Test("the Open choice in the filter menu is split too")
    func filterMenu() {
        let counts = FindingCounts(confirmed: 3, suspected: 2, historical: 0, intentionalException: 0, dismissed: 4, verifiedCorrect: 0, resolved: 0, suppressed: 0)
        #expect(FindingsStateChoice.open.countLabel(in: counts) == "\(FindingsStateChoice.open.title) (3 need a look · 2 possible)")
        #expect(FindingsStateChoice.dismissed.countLabel(in: counts) == "\(FindingsStateChoice.dismissed.title) (4)")
    }
}

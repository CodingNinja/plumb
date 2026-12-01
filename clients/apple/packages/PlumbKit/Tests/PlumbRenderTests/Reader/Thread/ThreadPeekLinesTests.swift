import PlumbClient
@testable import PlumbRender
import Testing

@Suite("Thread peek lines")
struct ThreadPeekLinesTests {
    @Test func aChangedLineIsMarkedAndTheRemovedOneSitsAboveIt() {
        let peek = ThreadPeekLines(
            lines: ThreadFixtures.governorLines,
            hunks: [ThreadFixtures.replaceHunk(
                at: 42,
                old: "    var limit = kRateHz",
                new: "    var limit = kRateHz * 2",
                before: "    let rateHz: Int",
                after: "    mutating func step() {"
            )],
            limit: 20
        )
        #expect(peek.hasChanges)
        #expect(peek.lines.map(\.kind) == [.context, .context, .removed, .added, .context, .context, .context])
        let removed = peek.lines[2]
        #expect(removed.number == nil)
        #expect(removed.text == "    var limit = kRateHz")
        #expect(peek.lines[3].number == 42)
        #expect(peek.lines[3].text == "    var limit = kRateHz * 2")
        #expect(peek.lines.map(\.number) == [40, 41, nil, 42, 43, 44, 45])
        #expect(Set(peek.lines.map(\.id)).count == peek.lines.count, "ids are unique")
    }

    @Test func unchangedCodeIsPlainContext() {
        let peek = ThreadPeekLines(lines: ThreadFixtures.governorLines, hunks: [], limit: 20)
        #expect(!peek.hasChanges)
        #expect(peek.lines.count == 6)
        #expect(peek.hiddenBefore == 0 && peek.hiddenAfter == 0)
        #expect(peek.language == "swift")
    }

    @Test func withoutCurrentLinesTheHunksThemselvesAreShown() {
        let hunk = ThreadFixtures.replaceHunk(at: 10, old: "old", new: "new", before: "a", after: "b")
        let peek = ThreadPeekLines(lines: nil, hunks: [hunk], limit: 20)
        #expect(peek.lines.map(\.text) == ["a", "old", "new", "b"])
        #expect(peek.lines.map(\.kind) == [.context, .removed, .added, .context])
        #expect(peek.lines.map(\.number) == [9, nil, 10, 11])
    }

    @Test func aLongPeekOpensOneLineAboveTheFirstChangeAndSaysWhatItCut() {
        let text = (1 ... 30).map { "line \($0)" }
        let code = ThreadFixtures.lines("a.swift", from: 1, text)
        let hunk = DiffHunk(oldStart: 20, oldLines: 1, newStart: 20, newLines: 1, lines: [DiffLine(op: .added, text: "line 20")])
        let peek = ThreadPeekLines(lines: code, hunks: [hunk], limit: 8)
        #expect(peek.lines.count == 8)
        #expect(peek.lines.first?.number == 19)
        #expect(peek.lines.contains { $0.kind == .added && $0.number == 20 })
        #expect(peek.hiddenBefore == 18)
        #expect(peek.hiddenAfter == 4)
    }

    @Test func aLongPeekWithoutChangesShowsItsFirstLines() {
        let code = ThreadFixtures.lines("a.swift", from: 5, (1 ... 30).map { "line \($0)" })
        let peek = ThreadPeekLines(lines: code, hunks: [], limit: 8)
        #expect(peek.lines.first?.number == 5)
        #expect(peek.lines.count == 8)
        #expect(peek.hiddenBefore == 0)
        #expect(peek.hiddenAfter == 22)
    }

    @Test func aRemovalAfterTheLastShownLineStillShows() {
        let code = ThreadFixtures.lines("a.swift", from: 1, ["one", "two"])
        let hunk = DiffHunk(oldStart: 2, oldLines: 2, newStart: 3, newLines: 0, lines: [DiffLine(op: .removed, text: "three")])
        let peek = ThreadPeekLines(lines: code, hunks: [hunk], limit: 8)
        #expect(peek.lines.map(\.kind) == [.context, .context, .removed])
    }
}

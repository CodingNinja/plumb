@testable import PlumbShell
import Testing

@Suite("Palette matcher")
struct PaletteMatcherTests {
    private func score(_ title: String, _ query: String, path: String? = nil) -> Double? {
        PaletteMatcher.score(title: title, path: path, terms: PaletteMatcher.terms(query))
    }

    @Test("a word, its start, a part of a word and a path rank in that order")
    func ranking() throws {
        let word = try #require(score("Engine Trim", "trim"))
        let start = try #require(score("Trimming rules", "trim"))
        let inside = try #require(score("Retrim notes", "trim"))
        let path = try #require(score("Notes", "trim", path: "docs/engine/TRIM_CONTROL.md"))
        #expect(word > start && start > inside && inside > path)
    }

    @Test("every word must match, and a word that matches nothing rules the row out")
    func allWords() {
        #expect(score("Persist calibration in NVRAM?", "persist nvram") != nil)
        #expect(score("Persist calibration in NVRAM?", "persist trim") == nil)
    }

    @Test("a whole title and a short title beat a long one")
    func wholeTitle() throws {
        let whole = try #require(score("Trim control", "trim control"))
        let part = try #require(score("Trim control loop timing and the long story of how it came to be", "trim control"))
        #expect(whole > part)
    }

    @Test("case and accents do not matter, and a few letters in order still find a title")
    func folding() {
        #expect(score("Café menu", "CAFE") != nil)
        #expect(score("Reconcile Now", "rcn") != nil)
        #expect(score("Reconcile Now", "xz") == nil)
    }

    @Test("terms split on spaces and punctuation but keep file names whole")
    func terms() {
        #expect(PaletteMatcher.terms("Trim,  control") == ["trim", "control"])
        #expect(PaletteMatcher.terms("docs/engine TRIM_CONTROL.md") == ["docs/engine", "trim_control.md"])
        #expect(PaletteMatcher.terms("   ").isEmpty)
    }

    @Test("the highlight marks every occurrence of every word once")
    func highlight() {
        let text = "Trim and trim limits"
        let ranges = PaletteMatcher.highlightRanges(in: text, terms: ["trim", "tr"])
        #expect(ranges.map { String(text[$0]) } == ["Trim", "trim"])
    }

    @Test("prefixes: > # !d and / narrow the search, ? stays plain text")
    func prefixes() {
        #expect(PalettePrefix.parse(">back").prefix == .commands)
        #expect(PalettePrefix.parse("#trim").rest == "trim")
        #expect(PalettePrefix.parse("!d poll").prefix == .decisions)
        #expect(PalettePrefix.parse("!dx").prefix == .none)
        #expect(PalettePrefix.parse("/docs").rest == "docs")
        #expect(PalettePrefix.parse("?why").prefix == .none)
    }
}

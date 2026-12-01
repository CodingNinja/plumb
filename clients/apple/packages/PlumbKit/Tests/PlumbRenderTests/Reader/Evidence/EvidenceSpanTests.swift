import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// Source lines -> bytes -> installed text, through the render tree's source ranges (AM1 7), and the target a finding
/// gives (decisions/lead-71-evidence-highlight.md).
@Suite("Evidence span")
struct EvidenceSpanTests {
    // MARK: Source lines to bytes

    @Test func theBytesAreTheTrimmedTextOfTheLines() {
        let lines = [
            SourceLine(number: 1, startOffset: 0, text: "alpha"),
            SourceLine(number: 2, startOffset: 6, text: "  beta  "),
            SourceLine(number: 3, startOffset: 15, text: ""),
            SourceLine(number: 4, startOffset: 16, text: "\tgamma "),
        ]
        #expect(EvidenceSpan.sourceRange(for: EvidenceTarget(lineStart: 2), lines: lines) == 8 ..< 12)
        #expect(EvidenceSpan.sourceRange(for: EvidenceTarget(lineStart: 1, lineEnd: 2), lines: lines) == 0 ..< 12)
        #expect(EvidenceSpan.sourceRange(for: EvidenceTarget(lineStart: 2, lineEnd: 4), lines: lines) == 8 ..< 22, "blank lines inside stay")
        #expect(EvidenceSpan.sourceRange(for: EvidenceTarget(lineStart: 3, lineEnd: 4), lines: lines) == 17 ..< 22, "a leading blank line goes")
    }

    @Test func bytesCountUTF8NotCharacters() {
        let lines = [SourceLine(number: 1, startOffset: 0, text: "é "), SourceLine(number: 2, startOffset: 4, text: " naïve ")]
        #expect(EvidenceSpan.sourceRange(for: EvidenceTarget(lineStart: 1, lineEnd: 2), lines: lines) == 0 ..< 11)
    }

    @Test func linesTheFileDoesNotHaveMeanTheTextChanged() {
        let lines = [SourceLine(number: 1, startOffset: 0, text: "alpha"), SourceLine(number: 2, startOffset: 6, text: "beta")]
        #expect(EvidenceSpan.sourceRange(for: EvidenceTarget(lineStart: 3), lines: lines) == nil)
        #expect(EvidenceSpan.sourceRange(for: EvidenceTarget(lineStart: 2, lineEnd: 3), lines: lines) == nil, "a range that runs past the end")
        #expect(EvidenceSpan.sourceRange(for: EvidenceTarget(lineStart: 1), lines: []) == nil)
        let blank = [SourceLine(number: 1, startOffset: 0, text: "  ")]
        #expect(EvidenceSpan.sourceRange(for: EvidenceTarget(lineStart: 1), lines: blank) == nil, "only blanks")
    }

    // MARK: Bytes to installed text

    @Test func inlineFormattingMapsToTheTextAsShown() async throws {
        let rig = try await EvidenceRig.make()
        let line = try rig.number(containing: "Body with")
        #expect(rig.shown(EvidenceTarget(lineStart: line)) == "Body with emphasis and strong and inline code and guide.")
    }

    @Test func nonASCIITextKeepsItsOffsets() async throws {
        let rig = try await EvidenceRig.make()
        let line = try rig.number(containing: "Café")
        #expect(rig.shown(EvidenceTarget(lineStart: line)) == "Café déjà vu, naïve.")
    }

    @Test func aListItemIsItsTextWithoutTheMarker() async throws {
        let rig = try await EvidenceRig.make()
        let line = try rig.number(containing: "Second item")
        #expect(rig.shown(EvidenceTarget(lineStart: line)) == "Second item")
        let both = try rig.number(containing: "First item")
        let two = try #require(rig.shown(EvidenceTarget(lineStart: both, lineEnd: line)))
        #expect(two.hasPrefix("First item") && two.hasSuffix("Second item"), "the bullet between the items is inside the span")
    }

    @Test func aCodeLineIsMarkedAloneNotTheWholeBlock() async throws {
        let rig = try await EvidenceRig.make()
        let beta = try rig.number(containing: "let beta")
        #expect(rig.shown(EvidenceTarget(lineStart: beta)) == "let beta = 2")
        #expect(rig.shown(EvidenceTarget(lineStart: beta, lineEnd: beta + 1)) == "let beta = 2\nlet gamma = 3")
        let alpha = try rig.number(containing: "let alpha")
        #expect(rig.shown(EvidenceTarget(lineStart: alpha)) == "let alpha = 1")
    }

    @Test func aFenceLineHasNoTextOfItsOwnSoItMarksTheBlock() async throws {
        let rig = try await EvidenceRig.make()
        let fence = try rig.number(containing: "```swift")
        #expect(rig.shown(EvidenceTarget(lineStart: fence)) == "let alpha = 1\nlet beta = 2\nlet gamma = 3")
    }

    @Test func aHeadingAndAParagraphMapLikeText() async throws {
        let rig = try await EvidenceRig.make()
        #expect(try rig.shown(EvidenceTarget(lineStart: rig.number(containing: "# Evidence rig"))) == "Evidence rig")
        #expect(try rig.shown(EvidenceTarget(lineStart: rig.number(containing: "Closing"))) == "Closing words.")
    }

    @Test func aDocumentWithoutTheLinesYetHasNoRange() async throws {
        let rig = try await EvidenceRig.make()
        #expect(EvidenceSpan.renderedRange(for: 100_000 ..< 100_010, lines: rig.lines, in: rig.document) == nil)
    }

    // MARK: Nearest heading

    @Test func theNearestHeadingIsTheLastOneAtOrBeforeTheLine() async throws {
        let rig = try await EvidenceRig.make()
        let list = try rig.number(containing: "First item")
        #expect(EvidenceSpan.nearestHeading(toLine: list, in: rig.document)?.id == rig.page.blocks[3].id)
        let top = try rig.number(containing: "Body with")
        #expect(EvidenceSpan.nearestHeading(toLine: top, in: rig.document)?.id == rig.page.blocks[0].id)
        #expect(EvidenceSpan.nearestHeading(toLine: 9999, in: rig.document)?.id == rig.page.blocks[3].id, "past the end: the last heading")
        #expect(EvidenceSpan.nearestHeading(toLine: 1, in: rig.document)?.id == rig.page.blocks[0].id)
    }
}

/// What a finding gives and how it becomes a target.
@Suite("Evidence target")
struct EvidenceTargetTests {
    private let subject = DocRef(docUID: "d_1", path: "docs/a.md")

    private func chip(path: String?, docUID: String? = nil, start: Int64?, end: Int64? = nil, kind: EvidenceKind = .document) -> EvidenceRef {
        EvidenceRef(kind: kind, label: "chip", basis: .observed, path: path, lineStart: start, lineEnd: end, docUID: docUID)
    }

    private func line(_ chips: [EvidenceRef]) -> EvidenceLine {
        EvidenceLine(basis: .observed, text: "evidence", evidence: chips)
    }

    @Test func theFirstChipOfTheSubjectGivesItsLines() {
        let evidence = [line([chip(path: "src/x.go", start: 5), chip(path: "docs/a.md", start: 12, end: 14)])]
        let target = EvidenceTarget(findingID: "f_1", subject: subject, evidence: evidence)
        #expect(target == EvidenceTarget(findingID: "f_1", lineStart: 12, lineEnd: 14))
    }

    @Test func aChipMatchesBySubjectUIDToo() {
        let target = EvidenceTarget(findingID: nil, subject: subject, evidence: [line([chip(path: nil, docUID: "d_1", start: 3)])])
        #expect(target?.lineStart == 3 && target?.lineEnd == 3)
    }

    @Test func theFindingsOwnLineIsTheFallback() {
        let target = EvidenceTarget(findingID: "f_1", subject: subject, line: 7, evidence: [line([chip(path: "src/x.go", start: 5)])])
        #expect(target == EvidenceTarget(findingID: "f_1", lineStart: 7))
    }

    @Test func noLineInTheSubjectMeansNoTarget() {
        #expect(EvidenceTarget(findingID: "f_1", subject: subject, evidence: [line([chip(path: "src/x.go", start: 5)])]) == nil)
        #expect(EvidenceTarget(findingID: "f_1", subject: subject, evidence: [line([chip(path: "docs/a.md", start: nil)])]) == nil)
        #expect(EvidenceTarget(findingID: "f_1", subject: nil, evidence: [line([chip(path: "docs/a.md", start: 4)])]) == nil)
    }

    @Test func theEndNeverPrecedesTheStart() {
        let target = EvidenceTarget(lineStart: 9, lineEnd: 4)
        #expect(target.lineEnd == 9)
        #expect(EvidenceTarget(lineStart: 0).lineStart == 1)
    }

    @Test func aTargetSurvivesCoding() throws {
        let target = EvidenceTarget(findingID: "f_1", lineStart: 3, lineEnd: 5)
        let data = try JSONEncoder().encode(target)
        #expect(try JSONDecoder().decode(EvidenceTarget.self, from: data) == target)
    }
}

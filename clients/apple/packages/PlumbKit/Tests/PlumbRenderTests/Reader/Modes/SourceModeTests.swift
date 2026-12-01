import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// Source mode: the raw lines as a RenderDocument, coloured only from what the render tree says.
@MainActor
@Suite("Source mode builder")
struct SourceModeTests {
    private func text(_ document: RenderDocument, line: SourceLine) throws -> AttributedString {
        try #require(document.block(id: "L\(line.number)")).text
    }

    @Test func everyLineIsOneBlockWithItsNumberAndExactSource() async throws {
        let rig = try await ModesRig.make()
        let document = try rig.builder().firstDocument(lines: rig.lines, hasMore: false)
        #expect(document.blocks.count == rig.lines.count)
        #expect(document.isComplete)
        let heading = try rig.line(containing: "# Trim gateway")
        let block = try #require(document.block(id: "L\(heading.number)"))
        let string = String(block.text.characters)
        #expect(string.hasSuffix(heading.text + "\n"))
        #expect(string.trimmingCharacters(in: .whitespaces).hasPrefix(String(heading.number)))
        #expect(block.sourceRange.startOffset == heading.startOffset)
        #expect(block.sourceRange.endOffset == heading.startOffset + Int64(heading.text.utf8.count))
        #expect(document.meta.totalBlocks == rig.lines.count)
        for (block, line) in zip(document.blocks, rig.lines) {
            #expect(String(block.text.characters).hasSuffix(line.text + "\n"))
        }
    }

    @Test func aSourceOffsetMapsToItsCharacterAndBack() async throws {
        let rig = try await ModesRig.make()
        let document = try rig.builder().firstDocument(lines: rig.lines, hasMore: false)
        let code = try rig.line(containing: "return \"ok\"")
        let column = try #require(code.text.range(of: "ok")).lowerBound
        let byte = code.text.utf8.distance(from: code.text.utf8.startIndex, to: column.samePosition(in: code.text.utf8) ?? code.text.utf8.startIndex)
        let source = Int(code.startOffset) + byte
        let rendered = try #require(document.renderedOffset(forSourceOffset: source))
        let block = try #require(document.block(id: "L\(code.number)"))
        let local = rendered - block.renderedRange.lowerBound
        let characters = Array(String(block.text.characters))
        #expect(String(characters[local ..< local + 2]) == "ok")
        #expect(document.sourceMap.sourceOffset(forRenderedOffset: rendered) == source)
    }

    @Test func headingsAreBoldKeywordColourAndTheGutterStaysQuiet() async throws {
        let rig = try await ModesRig.make()
        let document = try rig.builder().firstDocument(lines: rig.lines, hasMore: false)
        let heading = try text(document, line: rig.line(containing: "# Trim gateway"))
        #expect(heading.foreground(of: "Trim gateway") == CodeSyntax.color(for: .keyword))
        let weight = heading.fontTraits(of: "Trim gateway")?.weight ?? 0
        let plain = try text(document, line: rig.line(containing: "Done here."))
        let plainWeight = plain.fontTraits(of: "Done here.")?.weight ?? 0
        #expect(weight > plainWeight)
        #expect(plain.foreground(of: "Done here.") != CodeSyntax.color(for: .keyword))
        let number = try String(rig.line(containing: "# Trim gateway").number)
        #expect(heading.foreground(of: number) == DSPlatformColor.ds.labelTertiary)
        #expect(plain.fontTraits(of: "Done here.")?.monospaced == true)
    }

    @Test func frontmatterAndFencesTakeTheCommentColour() async throws {
        let rig = try await ModesRig.make()
        let document = try rig.builder().firstDocument(lines: rig.lines, hasMore: false)
        let comment = CodeSyntax.color(for: .comment)
        #expect(try text(document, line: rig.line(containing: "title: Trim")).foreground(of: "title: Trim") == comment)
        let fences = rig.lines.filter { $0.text.hasPrefix("```") }
        #expect(fences.count == 2)
        for fence in fences {
            #expect(try text(document, line: fence).foreground(of: "```") == comment)
        }
    }

    @Test func codeLinesTakeTheTokenClassesTheTreeCarries() async throws {
        let rig = try await ModesRig.make()
        let document = try rig.builder().firstDocument(lines: rig.lines, hasMore: false)
        let signature = try text(document, line: rig.line(containing: "func trim"))
        #expect(signature.foreground(of: "func") == CodeSyntax.color(for: .keyword))
        #expect(signature.foreground(of: "String") == CodeSyntax.color(for: .type))
        let limit = try text(document, line: rig.line(containing: "let limit"))
        #expect(limit.foreground(of: "42") == CodeSyntax.color(for: .number))
        let comment = try text(document, line: rig.line(containing: "// Trim the gateway"))
        #expect(comment.foreground(of: "// Trim the gateway") == CodeSyntax.color(for: .comment))
        let string = try text(document, line: rig.line(containing: "return \"ok\""))
        #expect(string.foreground(of: "\"ok\"") == CodeSyntax.color(for: .string))
        #expect(string.foreground(of: "+") != CodeSyntax.color(for: .string), "text between two tokens stays plain")
    }

    @Test func linksTakeTheAccentColour() async throws {
        let rig = try await ModesRig.make()
        let document = try rig.builder().firstDocument(lines: rig.lines, hasMore: false)
        let intro = try text(document, line: rig.line(containing: "the guide"))
        #expect(intro.foreground(of: "the guide") == DSPlatformColor.ds.accent)
        #expect(intro.foreground(of: "for more.") != DSPlatformColor.ds.accent)
    }

    @Test func withoutATreeNothingIsColouredBecauseNoMarkdownIsParsed() async throws {
        let rig = try await ModesRig.make()
        let document = try rig.builder(structure: SourceStructure()).firstDocument(lines: rig.lines, hasMore: false)
        let heading = try text(document, line: rig.line(containing: "# Trim gateway"))
        #expect(heading.foreground(of: "Trim gateway") != CodeSyntax.color(for: .keyword))
        let fence = try #require(rig.lines.first { $0.text.hasPrefix("```") })
        #expect(try text(document, line: fence).foreground(of: "```") != CodeSyntax.color(for: .comment))
        let signature = try text(document, line: rig.line(containing: "func trim"))
        #expect(signature.foreground(of: "func") != CodeSyntax.color(for: .keyword))
    }

    @Test func pagesAppendWithoutMovingWhatIsAlreadyThere() async throws {
        let rig = try await ModesRig.make()
        let builder = rig.builder()
        let split = 6
        let first = try builder.firstDocument(lines: Array(rig.lines[..<split]), hasMore: true)
        #expect(!first.isComplete)
        let full = try builder.appending(lines: Array(rig.lines[split...]), to: first, hasMore: false)
        #expect(full.isComplete)
        #expect(full.blocks.count == rig.lines.count)
        for (before, after) in zip(first.blocks, full.blocks) {
            #expect(before.text == after.text)
            #expect(before.renderedRange == after.renderedRange)
        }
        let whole = try builder.firstDocument(lines: rig.lines, hasMore: false)
        #expect(full.blocks.map(\.text) == whole.blocks.map(\.text), "appended pages build the same lines as one page")
    }

    @Test func theGutterIsAsWideForTheFirstPageAsForTheLast() async throws {
        let rig = try await ModesRig.make()
        let small = try rig.builder(totalLines: 99).firstDocument(lines: Array(rig.lines.prefix(3)), hasMore: true)
        let large = try rig.builder(totalLines: 5206).firstDocument(lines: Array(rig.lines.prefix(3)), hasMore: true)
        let smallWidth = String(small.blocks[0].text.characters).prefix { $0 == " " || $0.isNumber }.count
        let largeWidth = String(large.blocks[0].text.characters).prefix { $0 == " " || $0.isNumber }.count
        #expect(largeWidth == smallWidth + 2, "four digits take two more columns than two")
        let appended = try rig.builder(totalLines: 5206).appending(lines: Array(rig.lines.dropFirst(3).prefix(2)), to: large, hasMore: true)
        #expect(String(appended.blocks[3].text.characters).prefix { $0 == " " || $0.isNumber }.count == largeWidth)
    }

    @Test func aBlankLineIsABlockWithoutSourceText() async throws {
        let rig = try await ModesRig.make()
        let document = try rig.builder().firstDocument(lines: rig.lines, hasMore: false)
        let blank = try #require(rig.lines.first { $0.text.isEmpty })
        let block = try #require(document.block(id: "L\(blank.number)"))
        #expect(block.sourceRange.startOffset == block.sourceRange.endOffset)
        #expect(String(block.text.characters).hasSuffix("\n"))
    }

    @Test func aDocumentOfAnotherContentVersionNeverAppendsToThisOne() async throws {
        let rig = try await ModesRig.make()
        let first = try rig.builder().firstDocument(lines: Array(rig.lines.prefix(3)), hasMore: true)
        var other = rig.builder()
        other = SourceModeBuilder(
            structure: other.structure,
            context: other.context,
            docUID: other.docUID,
            contentOid: "another",
            totalLines: other.totalLines,
            meta: other.meta
        )
        #expect(throws: RenderDocumentError.self) {
            _ = try other.appending(lines: Array(rig.lines.dropFirst(3)), to: first, hasMore: false)
        }
    }
}

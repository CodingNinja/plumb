import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// The code block builder: runs, token colours, plain fallbacks, the catalog the card and the copy button read.
@Suite("Code block builder")
struct CodeBlockTests {
    @Test func linesAreSFMonoRunsOnTheCodeRhythm() async throws {
        let rig = try await CodeRig.make(CodeFixtures.swift)
        let text = try rig.built
        #expect(text.string == CodeFixtures.swift.text + "\n")
        let font = try #require(text.font(at: "func trim"))
        #expect(font.isMonospaced)
        #expect(font.pointSize == 13)
        let paragraph = try #require(text.paragraph(at: "func trim"))
        #expect(paragraph.minimumLineHeight == 20 && paragraph.maximumLineHeight == 20)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.BlockKindAttribute.self, at: "func trim") == .code)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.BlockIDAttribute.self, at: "return") == rig.codeID)
    }

    @Test func tokenClassesMapToTheSyntaxColours() async throws {
        let rig = try await CodeRig.make(CodeFixtures.swift)
        let text = try rig.built
        let expected: [(String, String)] = [
            ("// Trim the gateway", "DS/syntax.comment"), ("func", "DS/syntax.keyword"), ("trim(", "DS/syntax.function"),
            ("String", "DS/syntax.type"), ("42", "DS/syntax.number"), ("\"ok\"", "DS/syntax.string"), ("count", "DS/syntax.property"),
            ("return", "DS/syntax.keyword"),
        ]
        for (needle, name) in expected {
            #expect(text.color(at: needle) == name, "\(needle)")
        }
        // Text between spans, and punctuation, stays reader.text.
        #expect(text.color(at: "limit =") == DSName.text)
        #expect(text.color(at: "{") == DSName.text)
    }

    @Test func goTokensMapToo() async throws {
        let rig = try await CodeRig.make(CodeFixtures.go)
        let text = try rig.built
        #expect(text.color(at: "package") == "DS/syntax.keyword")
        #expect(text.color(at: "Trim(") == "DS/syntax.function")
        #expect(text.color(at: "// Trim returns") == "DS/syntax.comment")
        #expect(text.color(at: "42") == "DS/syntax.number")
    }

    @Test func aBlockWithoutSpansIsPlainReaderText() async throws {
        let rig = try await CodeRig.make(CodeFixtures.unknown)
        let text = try rig.built
        for needle in ["FROB", "--level", "done"] {
            #expect(text.color(at: needle) == DSName.text, "\(needle)")
        }
        #expect(try #require(text.font(at: "FROB")).isMonospaced)
        #expect(rig.support.catalog.info(for: rig.codeID)?.highlighted == false)
        #expect(rig.support.catalog.info(for: rig.codeID)?.language == "frobnicate")
    }

    @Test func plainAndUnknownTokenClassesStayReaderText() {
        #expect(CodeSyntax.color(for: .plain) == nil)
        #expect(CodeSyntax.color(for: SyntaxToken(rawValue: "decorator")) == nil)
        #expect(SyntaxToken.allKnown.filter { CodeSyntax.color(for: $0) != nil }.count == 7)
    }

    @Test func spansAreUTF8OffsetsSoMultibyteTextKeepsItsColours() async throws {
        let fixture = CodeFixtures.Fixture(
            language: "swift",
            text: "let café = \"naïve ☕\"\nlet n = 1",
            tokens: [("let", .keyword), ("\"naïve ☕\"", .string), ("let", .keyword), ("1", .number)]
        )
        let rig = try await CodeRig.make(fixture)
        let text = try rig.built
        #expect(text.color(at: "\"naïve ☕\"") == "DS/syntax.string")
        #expect(text.color(at: "☕") == "DS/syntax.string")
        #expect(text.color(at: "café") == DSName.text)
        #expect(text.color(at: "n = ") == DSName.text)
        #expect(text.color(at: "1\n") == "DS/syntax.number")
    }

    @Test func aSpanCrossingLinesColoursEachLineItTouches() async throws {
        let fixture = CodeFixtures.Fixture(language: "swift", text: "/* one\n   two */\nlet x = 1", tokens: [("/* one\n   two */", .comment), ("let", .keyword)])
        let rig = try await CodeRig.make(fixture)
        let text = try rig.built
        #expect(text.color(at: "/* one") == "DS/syntax.comment")
        #expect(text.color(at: "two */") == "DS/syntax.comment")
        #expect(text.color(at: "let") == "DS/syntax.keyword")
    }

    @Test func catalogHoldsTheExactSourceAndLinePlacement() async throws {
        let rig = try await CodeRig.make(CodeFixtures.swift)
        let info = try #require(rig.support.catalog.info(for: rig.codeID))
        #expect(info.source == CodeFixtures.swift.text + "\n")
        #expect(info.lineCount == 5)
        #expect(info.lineStarts == [0, 20, 53, 72, 102])
        #expect(info.line(atRelativeOffset: 0) == 0)
        #expect(info.line(atRelativeOffset: 19) == 0)
        #expect(info.line(atRelativeOffset: 20) == 1)
        #expect(info.line(atRelativeOffset: 80) == 3)
        let text = try rig.built
        #expect(text.string.utf16.count == info.lineStarts.last.map { $0 + 2 })
        #expect(info.gap == 14 && info.lineHeight == 20)
    }

    @Test func eachLineIsItsOwnParagraphWithThePaddingOnTheEnds() async throws {
        let rig = try await CodeRig.make(CodeFixtures.swift)
        let text = try rig.built
        let first = try #require(text.paragraph(at: "// Trim"))
        let middle = try #require(text.paragraph(at: "let limit"))
        let last = try #require(text.paragraph(at: "}"))
        #expect(first.paragraphSpacingBefore == 14 && first.paragraphSpacing == 0)
        #expect(middle.paragraphSpacingBefore == 0 && middle.paragraphSpacing == 0)
        #expect(last.paragraphSpacingBefore == 0 && last.paragraphSpacing == 28)
        #expect(last.lineBreakMode == .byClipping)
    }

    @Test func aSingleLineBlockPadsBothEnds() async throws {
        let rig = try await CodeRig.make(CodeFixtures.Fixture(language: "sh", text: "make test", tokens: []))
        let paragraph = try #require(rig.built.paragraph(at: "make"))
        #expect(paragraph.paragraphSpacingBefore == 14 && paragraph.paragraphSpacing == 28)
    }

    @Test func emptyCodeStillHasAParagraphForTheCard() async throws {
        let rig = try await CodeRig.make(CodeFixtures.Fixture(language: "", text: "", tokens: []))
        #expect(String(rig.block.text.characters) == "\n")
        #expect(rig.support.catalog.info(for: rig.codeID)?.lineCount == 1)
    }

    @Test func wrapOffClipsAndScrollsAndWrapOnBreaksAtTheAllowedPoints() async throws {
        let off = try await CodeRig.make(CodeFixtures.longLine, context: RenderContext(wrapCode: false))
        let clipped = try #require(off.built.paragraph(at: "let message"))
        #expect(clipped.lineBreakMode == .byClipping)
        let width = try #require(off.support.catalog.info(for: off.codeID)?.contentWidth)
        #expect(width > 600, "the long line's natural width is kept for the scroll")
        let on = try await CodeRig.make(CodeFixtures.longLine, context: RenderContext(wrapCode: true))
        let wrapped = try #require(on.built.paragraph(at: "let message"))
        #expect(wrapped.lineBreakMode == .byWordWrapping)
        #expect(on.support.catalog.info(for: on.codeID)?.contentWidth == nil)
    }

    @Test func wrapPutsAnInvisibleBreakMarkerAfterEachCommaOutsideStringsAndNothingElse() async throws {
        let text = "{\"a\":\"x,y\",\"b\":1,\"c\":[1,2]}\nplain, line;"
        let fixture = CodeFixtures.Fixture(language: "json", text: text, tokens: [])
        let probe = try await CodeRig.make(fixture)
        let rig = try await CodeRig.make(fixture, context: RenderContext(wrapCode: true, codeFormat: [probe.codeID: false]))
        let shown = try rig.built.string
        let marker = "\u{200B}"
        #expect(shown.replacingOccurrences(of: marker, with: "") == text + "\n", "the marker is the only difference")
        #expect(shown.contains(",\(marker)\"b\""))
        #expect(shown.contains("x,y"), "not inside the string")
        #expect(shown.contains("[1,\(marker)2]"), "outside strings a comma is a break")
        #expect(shown.contains("plain, line;"), "a comma followed by a space is the line breaker's own break")
        let info = try #require(rig.support.catalog.info(for: rig.codeID))
        #expect(info.source == text + "\n", "Copy code and the source never have the marker")
        // The second line starts where the rendered text says it does.
        let first = shown.split(separator: "\n", omittingEmptySubsequences: false)[0]
        #expect(info.lineStarts == [0, first.utf16.count + 1])
        // Without wrap there are none.
        let plain = try await CodeRig.make(fixture, context: RenderContext(wrapCode: false, codeFormat: [probe.codeID: false]))
        #expect(try !plain.built.string.contains(marker))
    }

    @Test func wrappedLinesHangUnderTheirOwnIndentPlusTwoColumns() async throws {
        let fixture = CodeFixtures.Fixture(language: "sh", text: "run\n    --flag one, two\n\t--tab", tokens: [])
        let rig = try await CodeRig.make(fixture, context: RenderContext(wrapCode: true))
        let text = try rig.built
        let flat = try #require(text.paragraph(at: "run"))
        let spaces = try #require(text.paragraph(at: "--flag"))
        let tab = try #require(text.paragraph(at: "--tab"))
        let column = flat.headIndent / 2
        #expect(column > 5 && column < 10, "SF Mono 13 advances about 7.8pt")
        #expect(abs(spaces.headIndent - 6 * column) < 0.001)
        #expect(abs(tab.headIndent - 6 * column) < 0.001)
        #expect(spaces.firstLineHeadIndent == 0)
    }

    @Test func compactJSONShowsFormattedWithTheSourceKeptForCopy() async throws {
        let source = "{\"b\":1.50,\"a\":[true,null,\"x\"]}"
        let rig = try await CodeRig.make(CodeFixtures.Fixture(language: "json", text: source, tokens: [("\"b\"", .string)]))
        let text = try rig.built
        let expected = "{\n  \"b\": 1.50,\n  \"a\": [\n    true,\n    null,\n    \"x\"\n  ]\n}\n"
        #expect(text.string == expected)
        let info = try #require(rig.support.catalog.info(for: rig.codeID))
        #expect(info.source == source + "\n", "Copy keeps the text as written")
        #expect(info.formatted && info.canFormat)
        #expect(info.formattedSource == expected)
        #expect(info.lineCount == 8)
        #expect(text.color(at: "\"b\"") == "DS/syntax.property")
        #expect(text.color(at: "1.50") == "DS/syntax.number")
        #expect(text.color(at: "\"x\"") == "DS/syntax.string")
        #expect(text.color(at: "true") == "DS/syntax.keyword")
    }

    @Test func aChoiceOrAnAnchorKeepsJSONAsWritten() async throws {
        let source = "{\"a\":1}"
        let fixture = CodeFixtures.Fixture(language: "json", text: source, tokens: [])
        let probe = try await CodeRig.make(fixture)
        let id = probe.codeID
        for context in [RenderContext(codeFormat: [id: false]), RenderContext(codeAnchored: [id])] {
            let rig = try await CodeRig.make(fixture, context: context)
            #expect(try rig.built.string == source + "\n")
            let info = try #require(rig.support.catalog.info(for: rig.codeID))
            #expect(!info.formatted && info.canFormat, "still switchable")
        }
        // An explicit choice beats the anchor default.
        let forced = try await CodeRig.make(fixture, context: RenderContext(codeFormat: [id: true], codeAnchored: [id]))
        #expect(try forced.built.string == "{\n  \"a\": 1\n}\n")
    }

    @Test func aJSONBlockThatIsAlreadyMultiLineOrDoesNotParseStaysAsWrittenSilently() async throws {
        let layout = "{\n  \"a\": 1\n}"
        let broken = "{\"a\": 1,}"
        for source in [layout, broken, "not json at all", "42"] {
            let rig = try await CodeRig.make(CodeFixtures.Fixture(language: "", text: source, tokens: []))
            #expect(try rig.built.string == source + "\n")
            #expect(rig.support.catalog.info(for: rig.codeID)?.formatted == false)
        }
        let layoutRig = try await CodeRig.make(CodeFixtures.Fixture(language: "json", text: layout, tokens: []))
        #expect(layoutRig.support.catalog.info(for: layoutRig.codeID)?.canFormat == true, "valid, so the switch is offered")
        let brokenRig = try await CodeRig.make(CodeFixtures.Fixture(language: "json", text: broken, tokens: []))
        #expect(brokenRig.support.catalog.info(for: brokenRig.codeID)?.canFormat == false)
        let swift = try await CodeRig.make(CodeFixtures.Fixture(language: "swift", text: "[1,2]", tokens: []))
        #expect(swift.support.catalog.info(for: swift.codeID)?.canFormat == false, "only json or untagged blocks")
    }

    @Test func theSourceMapCoversTheWholeBlock() async throws {
        let rig = try await CodeRig.make(CodeFixtures.swift)
        let block = rig.block
        let middle = Int(block.sourceRange.startOffset + block.sourceRange.endOffset) / 2
        let rendered = try #require(rig.document.renderedOffset(forSourceOffset: middle))
        #expect(block.renderedRange.contains(rendered))
    }

    @Test func aNonCodeBlockIsRefused() throws {
        var tree = SyntheticTree()
        let paragraph = tree.paragraph { [$0.text("x")] }
        #expect(throws: CodeBlockExtension.BuildError.notCode(kind: "paragraph")) {
            try CodeBlockExtension(catalog: CodeBlockCatalog()).build(paragraph, context: .standard, inlines: RenderInlineBuilder())
        }
    }

    @Test func lineNumbersFollowClaimsAndEvidenceNotSearchHits() {
        let range = 100 ..< 200
        func overlay(_ state: RenderOverlay.State, source: Range<Int> = 120 ..< 130, blockID: String? = nil) -> RenderOverlay {
            RenderOverlay(id: "o", state: state, sourceRange: source, blockID: blockID, basis: .observed)
        }
        func shows(_ overlays: [RenderOverlay]) -> Bool {
            CodeBlockCatalog.showsLineNumbers(blockID: "b", blockRange: range, overlays: overlays)
        }
        #expect(!shows([]))
        #expect(shows([overlay(.claim(.supported))]))
        #expect(shows([overlay(.finding(.high))]))
        #expect(shows([overlay(.reference(.resolved))]))
        #expect(shows([overlay(.claim(.supported), source: 0 ..< 1, blockID: "b")]))
        #expect(!shows([overlay(.claim(.supported), source: 0 ..< 1, blockID: "other")]))
        #expect(!shows([overlay(.claim(.supported), source: 0 ..< 50)]))
        #expect(!shows([overlay(.searchHit(current: true)), overlay(.diffHighlight(.added))]))
    }

    @Test func demoFixtureWithSpansMapsToColours() async throws {
        // The M6a demo page carries spans from the Go core; its first code block must come out coloured.
        let envelope = try CoreFixtures.page(CoreFixtures.readerElementsPage)
        let highlighted = TreeWalk.blocks(envelope.blocks).compactMap { block -> RenderBlock? in
            if case let .code(code) = block.data, code.highlights?.isEmpty == false { return block }
            return nil
        }
        let block = try #require(highlighted.first, "the demo reader page has a highlighted code block")
        let support = CodeBlockSupport()
        let built = try support.builder.build(block, context: .standard, inlines: RenderInlineBuilder())
        let text = try BuiltText(built)
        let names = Set(["DS/syntax.keyword", "DS/syntax.string", "DS/syntax.number", "DS/syntax.comment", "DS/syntax.type", "DS/syntax.function", "DS/syntax.property"])
        var seen = Set<String>()
        for run in text.ns.string.indices {
            let location = text.ns.string.utf16.distance(from: text.ns.string.startIndex, to: run)
            if let color = text.ns.attribute(.foregroundColor, at: location, effectiveRange: nil) as? NSColor {
                seen.insert(BuiltText.name(of: color))
            }
        }
        #expect(!seen.isDisjoint(with: names))
    }
}

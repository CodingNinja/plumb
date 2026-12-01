import Foundation
import PlumbClient
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

@Suite("RenderDocument")
struct RenderDocumentTests {
    @Test func appendsEveryPageOfTheLongDocumentInOrder() throws {
        let source = try FixturesDemo.data(CoreFixtures.longDocSource)
        let pages = try CoreFixtures.longDocPages.map(CoreFixtures.page)
        var document = try RenderDocument(firstPage: pages[0], blocks: CoreFixtures.blocks(for: pages[0], source: source))
        #expect(document.isComplete == false)
        #expect(document.anchors.anchors.isEmpty == false)
        for page in pages.dropFirst() {
            #expect(document.nextCursor != nil)
            try document.append(page: page, blocks: CoreFixtures.blocks(for: page, source: source))
        }
        #expect(document.isComplete)
        #expect(document.blocks.count == document.meta.totalBlocks)
        #expect(document.blocks.map(\.id) == pages.flatMap { $0.blocks.map(\.id) })
        // Rendered ranges tile the installed text without gaps.
        var end = 0
        for block in document.blocks {
            #expect(block.renderedRange.lowerBound == end)
            end = block.renderedRange.upperBound
        }
        #expect(end == document.renderedLength)
        #expect(CoreFixtures.installedText(document).utf16.count == document.renderedLength)
        // Every anchor of the first page resolves once its block is appended.
        for anchor in document.anchors.anchors {
            #expect(document.block(anchor: anchor.slug)?.id == anchor.blockID)
        }
        // A complete document takes no more pages.
        #expect(throws: RenderDocumentError.complete) { try document.append(page: pages[1], blocks: []) }
    }

    @Test func sourceRangesMapToTheInstalledTextIncludingNonASCII() throws {
        let source = try FixturesDemo.data(CoreFixtures.longDocSource)
        let pages = try CoreFixtures.longDocPages.map(CoreFixtures.page)
        var document = try RenderDocument(firstPage: pages[0], blocks: CoreFixtures.blocks(for: pages[0], source: source))
        for page in pages.dropFirst() {
            try document.append(page: page, blocks: CoreFixtures.blocks(for: page, source: source))
        }
        let installed = Array(CoreFixtures.installedText(document).utf16)
        var checked = 0
        var nonASCII = 0
        for page in pages {
            for block in page.blocks {
                for (inline, string) in CoreFixtures.textInlines(CoreFixtures.inlines(of: block) ?? []) where !string.isEmpty {
                    let range = try #require(document.renderedRange(for: inline.range))
                    #expect(installed.slice(range) == string)
                    // And back: the start of the run maps to the start of its source span.
                    #expect(document.sourceMap.sourceOffset(forRenderedOffset: range.lowerBound) == Int(inline.range.startOffset))
                    checked += 1
                    if string.utf8.count != string.utf16.count {
                        nonASCII += 1
                    }
                }
            }
        }
        #expect(checked > 1000)
        #expect(nonASCII > 0)
    }

    @Test func offsetsInsideAVerbatimRunMapByScalar() {
        // "a😀b": UTF-8 offsets 0, 1, 5, 6 -> UTF-16 offsets 0, 1, 3, 4.
        var text = AttributedString("a😀b")
        text.plumb.sourceRange = SourceRange(startLine: 1, startColumn: 1, endLine: 1, endColumn: 7, startOffset: 10, endOffset: 16)
        var segments: [SourceMap.Segment] = []
        let length = SourceMap.collectSegments(of: text, startingAt: 100, into: &segments)
        var map = SourceMap()
        map.append(segments)
        #expect(length == 4)
        #expect(map.renderedOffset(forSourceOffset: 10) == 100)
        #expect(map.renderedOffset(forSourceOffset: 11) == 101)
        #expect(map.renderedOffset(forSourceOffset: 13) == 101) // inside the emoji: rounds down
        #expect(map.renderedOffset(forSourceOffset: 15) == 103)
        #expect(map.renderedRange(forSource: 11 ..< 13) == 101 ..< 103) // the end rounds up to cover the emoji
        #expect(map.sourceOffset(forRenderedOffset: 103) == 15)
        #expect(map.sourceOffset(forRenderedOffset: 104) == nil)
        // Markup before the run maps to the run's start; nothing after the last run.
        #expect(map.renderedOffset(forSourceOffset: 2) == 100)
        #expect(map.renderedOffset(forSourceOffset: 16) == nil)
    }

    @Test func nonVerbatimRunsMapToTheirEdges() {
        // A decoded entity: "&amp;" (5 bytes) shows as "&".
        var text = AttributedString("&")
        text.plumb.sourceRange = SourceRange(startLine: 1, startColumn: 1, endLine: 1, endColumn: 6, startOffset: 0, endOffset: 5)
        var segments: [SourceMap.Segment] = []
        _ = SourceMap.collectSegments(of: text, startingAt: 0, into: &segments)
        #expect(segments.map(\.verbatim) == [false])
        var map = SourceMap()
        map.append(segments)
        #expect(map.renderedOffset(forSourceOffset: 3) == 0)
        #expect(map.renderedRange(forSource: 1 ..< 3) == 0 ..< 1)
    }

    @Test func runsThatDifferOnlyInOtherAttributesAreOneSegment() {
        let range = SourceRange(startLine: 1, startColumn: 1, endLine: 1, endColumn: 12, startOffset: 0, endOffset: 11)
        var first = AttributedString("hello ")
        first.plumb.sourceRange = range
        first.plumb.anchor = "hello"
        var second = AttributedString("world")
        second.plumb.sourceRange = range
        var segments: [SourceMap.Segment] = []
        _ = SourceMap.collectSegments(of: first + second, startingAt: 0, into: &segments)
        #expect(segments.count == 1)
        #expect(segments.first?.verbatim == true)
    }

    @Test func refusesPagesOfAnotherDocumentAndMismatchedBlocks() throws {
        let source = try FixturesDemo.data(CoreFixtures.longDocSource)
        let first = try CoreFixtures.page(CoreFixtures.longDocPages[0])
        let second = try CoreFixtures.page(CoreFixtures.longDocPages[1])
        let other = try CoreFixtures.page(CoreFixtures.readerElementsPage)
        let otherSource = try FixturesDemo.data(CoreFixtures.readerElementsSource)
        var document = try RenderDocument(firstPage: first, blocks: CoreFixtures.blocks(for: first, source: source))
        #expect(throws: RenderDocumentError.self) { try document.append(page: other, blocks: CoreFixtures.blocks(for: other, source: otherSource)) }
        let built = CoreFixtures.blocks(for: second, source: source)
        #expect(throws: RenderDocumentError.self) { try document.append(page: second, blocks: Array(built.dropLast())) }
        #expect(throws: RenderDocumentError.self) {
            _ = try RenderDocument(firstPage: first, blocks: CoreFixtures.blocks(for: first, source: source).reversed())
        }
        // The failed appends changed nothing.
        #expect(document.blocks.count == first.blocks.count)
        try document.append(page: second, blocks: built)
        #expect(document.blocks.count == first.blocks.count + second.blocks.count)
    }

    @Test func everyWireBlockKindHasItsOwnCase() throws {
        for kind in RenderBlockKind.allKnown {
            let mapped = RenderDocument.BlockKind(kind)
            #expect(RenderDocument.BlockKind.known.contains(mapped), "\(kind.rawValue)")
            #expect(mapped.renderBlockKind == kind)
        }
        #expect(Set(RenderDocument.BlockKind.known.map(\.renderBlockKind)) == Set(RenderBlockKind.allKnown))
        let future = RenderBlockKind(rawValue: "timeline")
        #expect(RenderDocument.BlockKind(future) == .unrecognized("timeline"))
        #expect(RenderDocument.BlockKind(future).renderBlockKind == future)
        // The demo's every-element document only uses kinds this build knows.
        let page = try CoreFixtures.page(CoreFixtures.readerElementsPage)
        for block in page.blocks {
            #expect(RenderDocument.BlockKind.known.contains(RenderDocument.BlockKind(block.kind)), "\(block.kind.rawValue)")
        }
    }

    @Test func contextClampsTheBaseSize() {
        #expect(RenderContext(baseSize: 9).baseSize == 13)
        #expect(RenderContext(baseSize: 40).baseSize == 21)
        #expect(RenderContext.standard.withBaseSize(17).baseSize == 17)
        #expect(RenderContext.standard.baseSize == 15)
    }
}

@testable import PlumbRender
import Testing

/// ENG-21: appending a page keeps the by-source index sorted without re-sorting everything.
@Suite("Source map append")
struct SourceMapAppendTests {
    func segment(source: Range<Int>, rendered: Range<Int>) -> SourceMap.Segment {
        SourceMap.Segment(source: source, rendered: rendered, verbatim: true, text: nil)
    }

    @Test func pagesInSourceOrderMapBothWays() {
        var map = SourceMap()
        map.append([segment(source: 0 ..< 10, rendered: 0 ..< 10), segment(source: 20 ..< 30, rendered: 10 ..< 20)])
        map.append([segment(source: 40 ..< 50, rendered: 20 ..< 30)])
        #expect(map.renderedOffset(forSourceOffset: 45) == 25)
        #expect(map.renderedOffset(forSourceOffset: 25) == 15)
        #expect(map.sourceOffset(forRenderedOffset: 22) == 42)
    }

    @Test func aPageThatSitsBeforeEarlierRunsInTheSourceIsMerged() {
        var map = SourceMap()
        map.append([segment(source: 100 ..< 110, rendered: 0 ..< 10), segment(source: 300 ..< 310, rendered: 10 ..< 20)])
        // Installed after, but from earlier in the file (and one between).
        map.append([segment(source: 0 ..< 10, rendered: 20 ..< 30), segment(source: 200 ..< 210, rendered: 30 ..< 40)])
        #expect(map.renderedOffset(forSourceOffset: 5) == 25)
        #expect(map.renderedOffset(forSourceOffset: 105) == 5)
        #expect(map.renderedOffset(forSourceOffset: 205) == 35)
        #expect(map.renderedOffset(forSourceOffset: 305) == 15)
        #expect(map.renderedRange(forSource: 100 ..< 110) == 0 ..< 10)
    }

    @Test func manyPagesStayCorrect() {
        var map = SourceMap()
        for page in 0 ..< 200 {
            map.append([segment(source: page * 10 ..< page * 10 + 8, rendered: page * 8 ..< page * 8 + 8)])
        }
        #expect(map.segments.count == 200)
        #expect(map.renderedOffset(forSourceOffset: 1503) == 150 * 8 + 3)
    }
}

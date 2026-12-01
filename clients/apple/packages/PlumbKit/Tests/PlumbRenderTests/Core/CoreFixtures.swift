import Foundation
import PlumbClient
@testable import PlumbRender
import PlumbSnapshotSupport

/// fixtures-demo render pages and a minimal test-only block builder: every paragraph's top-level text inlines become
/// verbatim runs with their source ranges (the way RenderService marks runs), every other block one run of its
/// raw source bytes.
enum CoreFixtures {
    static let longDocPages = (0 ... 5).map { String(format: "responses/reader/documents.render/demo-long-doc-md-p%02d.json", $0) }
    static let readerElementsPage = "responses/reader/documents.render/demo-reader-elements-md-p00.json"
    static let longDocSource = "world/docs/telltale/demo/LONG_DOC.md"
    static let readerElementsSource = "world/docs/telltale/demo/READER_ELEMENTS.md"

    static func page(_ path: String) throws -> RenderPage {
        try PlumbCoding.makeDecoder().decode(RenderPage.self, from: FixturesDemo.data(path))
    }

    static func decode<T: Decodable>(_ type: T.Type, _ path: String) throws -> T {
        try PlumbCoding.makeDecoder().decode(type, from: FixturesDemo.data(path))
    }

    /// The inlines a paragraph or heading holds; other blocks have none here.
    static func inlines(of block: RenderBlock) -> [RenderInline]? {
        switch block.data {
        case let .paragraph(paragraph): paragraph.inlines
        case let .heading(heading): heading.inlines
        default: nil
        }
    }

    /// Text inlines in reading order, through emphasis, strong, strikethrough and link children.
    static func textInlines(_ inlines: [RenderInline]) -> [(RenderInline, String)] {
        inlines.flatMap { inline -> [(RenderInline, String)] in
            switch inline.data {
            case let .text(text): [(inline, text.text)]
            case let .emphasis(span), let .strong(span), let .strikethrough(span): textInlines(span.children)
            default: []
            }
        }
    }

    static func blocks(for page: RenderPage, source: Data) -> [RenderDocument.Block] {
        page.blocks.map { block in
            var text = AttributedString()
            if let inlines = inlines(of: block) {
                for (inline, string) in textInlines(inlines) {
                    var part = AttributedString(string)
                    part.plumb.sourceRange = inline.range
                    part.plumb.blockID = block.id
                    text += part
                    text += AttributedString(" ")
                }
            } else {
                let bytes = source[Int(block.range.startOffset) ..< Int(block.range.endOffset)]
                var part = AttributedString(String(decoding: bytes, as: UTF8.self))
                part.plumb.sourceRange = block.range
                part.plumb.blockID = block.id
                text += part
            }
            text += AttributedString("\n")
            return RenderDocument.Block(id: block.id, kind: .init(block.kind), sourceRange: block.range, sectionPath: block.sectionPath, text: text)
        }
    }

    /// The installed text of a document: its blocks concatenated.
    static func installedText(_ document: RenderDocument) -> String {
        document.blocks.map { String($0.text.characters) }.joined()
    }
}

extension [UInt16] {
    /// The text at UTF-16 offsets (TextKit's unit).
    func slice(_ range: Range<Int>) -> String {
        String(decoding: self[range], as: UTF16.self)
    }
}

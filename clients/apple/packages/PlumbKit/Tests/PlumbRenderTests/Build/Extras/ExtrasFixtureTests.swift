import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// The demo world's READER_ELEMENTS page (a real render tree from plumbd's fixtures) through the extras.
@Suite("Extras on the demo page")
struct ExtrasFixtureTests {
    func document() async throws -> (RenderDocument, RenderPage) {
        let page = try CoreFixtures.page(CoreFixtures.readerElementsPage)
        let document = try await RenderService().build(firstPage: page, context: .standard, extensions: ExtrasPage.extensions)
        return (document, page)
    }

    @Test func calloutsFootnotesAndDetailsAreBuilt() async throws {
        let (document, page) = try await document()
        #expect(document.blocks.map(\.id) == page.blocks.map(\.id))
        let callouts = page.blocks.filter { $0.kind == .callout }
        #expect(callouts.count == 4)
        for block in callouts {
            let text = try BuiltText(#require(document.block(id: block.id)))
            guard case let .callout(callout) = block.data else { continue }
            let glyph = try #require(text.attributed.runs.compactMap { $0[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] }.first)
            #expect(glyph.kind == .calloutGlyph)
            #expect(ExtrasSymbolProvider.symbol(for: glyph).name == CalloutStyle(callout).symbolName)
            #expect(text.string.hasPrefix("\u{FFFC} "))
            #expect(text.string.count > 4)
        }
        let footnotes = page.blocks.filter { $0.kind == .footnoteDefinition }
        #expect(footnotes.count == 2)
        for block in footnotes {
            guard case let .footnoteDefinition(footnote) = block.data else { continue }
            let text = try BuiltText(#require(document.block(id: block.id)))
            #expect(text.string.hasPrefix(footnote.label + " "))
        }
        let details = try #require(page.blocks.first { $0.kind == .details })
        let text = try BuiltText(#require(document.block(id: details.id)))
        // ENG-15: no disclosure chevron any more, so the block starts with its summary.
        #expect(text.string.hasPrefix("Why does the rate differ"))
    }

    @Test func rawHTMLBlocksStayDimmedSource() async throws {
        let (document, page) = try await document()
        let raws = page.blocks.filter { $0.kind == .htmlRaw }
        #expect(raws.count == 2)
        for block in raws {
            guard case let .htmlRaw(raw) = block.data else { continue }
            let text = try BuiltText(#require(document.block(id: block.id)))
            #expect(text.string.trimmingCharacters(in: .newlines) == raw.source.trimmingCharacters(in: .newlines))
            #expect(text.color(at: String(raw.source.prefix(4))) == DSName.secondary)
            #expect(text.attributed.runs.allSatisfy { $0[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] == nil })
        }
    }

    @Test func footnoteReferencesPointAtTheirDefinitions() async throws {
        let (_, page) = try await document()
        let definitions = Set(page.blocks.filter { $0.kind == .footnoteDefinition }.map(\.id))
        let references = page.blocks.flatMap { TreeWalk.all(TreeWalk.inlines(of: $0)) }.compactMap { inline -> RenderFootnoteRef? in
            if case let .footnoteRef(reference) = inline.data { reference } else { nil }
        }
        #expect(references.count == 2)
        #expect(references.allSatisfy { $0.blockID.map(definitions.contains) ?? false })
    }

    @Test func everySourceRunStillMapsBackToItsSourceBytes() async throws {
        let (document, _) = try await document()
        let source = try FixturesDemo.data(CoreFixtures.readerElementsSource)
        for block in document.blocks where block.kind == .callout || block.kind == .details || block.kind == .footnoteDefinition {
            for run in block.text.runs {
                guard let range = run[AttributeScopes.PlumbAttributes.SourceRangeAttribute.self] else { continue }
                let text = String(block.text[run.range].characters)
                if text.utf8.count == Int(range.endOffset - range.startOffset) {
                    #expect(String(decoding: source[Int(range.startOffset) ..< Int(range.endOffset)], as: UTF8.self) == text, "run \(text) in \(block.id)")
                }
            }
        }
    }
}

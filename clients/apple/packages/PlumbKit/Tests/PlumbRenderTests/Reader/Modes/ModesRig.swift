import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender

/// A document with frontmatter, a heading, a paragraph with a link, a Swift code block and a closing paragraph, over
/// a real synthetic source, built the way the reader builds it (RenderService with the code support installed).
struct ModesRig {
    var document: RenderDocument
    var source: String
    var lines: [SourceLine]
    var structure: SourceStructure
    var ids: [String: String]

    static func make(context: RenderContext = .standard) async throws -> ModesRig {
        var tree = SyntheticTree()
        var ids: [String: String] = [:]
        let frontmatter = tree.span("---\ntitle: Trim\n---")
        tree.markup("\n\n")
        var blocks: [RenderBlock] = []
        let heading = tree.heading(1, "Trim gateway", anchor: "trim-gateway")
        ids["heading"] = heading.id
        blocks.append(heading)
        let intro = tree.paragraph { [$0.text("See "), $0.link("the guide", target: "docs/guide.md", status: .ok), $0.text(" for more.")] }
        ids["intro"] = intro.id
        blocks.append(intro)
        let code = tree.codeBlock(CodeFixtures.swift)
        ids["code"] = code.id
        blocks.append(code)
        let outro = tree.paragraph { [$0.text("Done here.")] }
        ids["outro"] = outro.id
        blocks.append(outro)
        var page = tree.page(blocks)
        page.frontmatter = RenderFrontmatter(format: .yaml, range: frontmatter, properties: [])
        let support = CodeBlockSupport()
        var extensions = RenderExtensions.core
        support.install(into: &extensions)
        let document = try await RenderService().build(firstPage: page, context: context, extensions: extensions)
        let lines = Self.lines(of: tree.source)
        return ModesRig(document: document, source: tree.source, lines: lines, structure: SourceStructure(document: document), ids: ids)
    }

    /// The raw lines the way documents.source sends them (1-based, UTF-8 start offsets, no newline).
    static func lines(of source: String) -> [SourceLine] {
        var out: [SourceLine] = []
        var offset = 0
        var number: Int64 = 1
        var parts = source.split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
        if parts.last == "" {
            parts.removeLast()
        }
        for part in parts {
            out.append(SourceLine(number: number, startOffset: Int64(offset), text: part))
            offset += part.utf8.count + 1
            number += 1
        }
        return out
    }

    func builder(context: RenderContext = .standard, structure: SourceStructure? = nil, totalLines: Int? = nil) -> SourceModeBuilder {
        SourceModeBuilder(
            structure: structure ?? self.structure,
            context: context,
            docUID: document.id.docUID,
            contentOid: document.id.contentOid,
            totalLines: totalLines ?? lines.count,
            meta: document.meta.result
        )
    }

    func line(containing needle: String) throws -> SourceLine {
        try #require(lines.first { $0.text.contains(needle) })
    }
}

#if canImport(AppKit)
    import AppKit
    import Testing

    extension AttributedString {
        /// The foreground colour of the first run of `needle`.
        func foreground(of needle: String) -> NSColor? {
            guard let range = range(of: needle) else { return nil }
            return self[range].runs.first?[PlatformAttributes.ForegroundColorAttribute.self]
        }

        /// The weight (-1...1) and whether the first run of `needle` is monospaced.
        func fontTraits(of needle: String) -> (weight: CGFloat, monospaced: Bool)? {
            guard let range = range(of: needle),
                  let native = try? NSAttributedString(AttributedString(self[range]), including: \.plumb),
                  native.length > 0,
                  let font = native.attribute(.font, at: 0, effectiveRange: nil) as? NSFont
            else { return nil }
            return (CGFloat(NSFontManager.shared.weight(of: font)), font.isFixedPitch)
        }
    }
#endif

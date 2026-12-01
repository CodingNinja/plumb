import Foundation
import PlumbClient
@testable import PlumbRender

/// A document over a real synthetic source for the evidence tests: a heading, a paragraph with inline formatting, a
/// non-ASCII paragraph, a list, a fenced Swift block and a closing paragraph, built the way the reader builds it.
struct EvidenceRig {
    var document: RenderDocument
    var page: RenderPage
    var source: String
    var lines: [SourceLine]

    static func make() async throws -> EvidenceRig {
        var tree = SyntheticTree()
        var blocks: [RenderBlock] = []
        blocks.append(tree.heading(1, "Evidence rig", anchor: "evidence-rig"))
        blocks.append(tree.paragraph { [
            $0.text("Body with "), $0.emphasis("emphasis"), $0.text(" and "), $0.strong("strong"), $0.text(" and "), $0.code("inline code"),
            $0.text(" and "), $0.link("guide", target: "docs/guide.md", status: .ok), $0.text("."),
        ] })
        blocks.append(tree.paragraph { [$0.text("Café "), $0.strong("déjà"), $0.text(" vu, naïve.")] })
        blocks.append(tree.heading(2, "Lists and code", anchor: "lists-and-code"))
        blocks.append(tree.list([.init(text: "First item"), .init(text: "Second item")]))
        blocks.append(tree.code(language: "swift", "let alpha = 1\nlet beta = 2\nlet gamma = 3"))
        blocks.append(tree.paragraph { [$0.text("Closing words.")] })
        let page = tree.page(blocks, anchors: [
            RenderAnchor(slug: "evidence-rig", blockID: blocks[0].id, source: .heading),
            RenderAnchor(slug: "lists-and-code", blockID: blocks[3].id, source: .heading),
        ])
        var extensions = RenderExtensions.core
        CodeBlockSupport().install(into: &extensions)
        let document = try await RenderService().build(firstPage: page, context: .standard, extensions: extensions)
        return EvidenceRig(document: document, page: page, source: tree.source, lines: ModesRig.lines(of: tree.source))
    }

    /// The 1-based number of the first line containing `needle`.
    func number(containing needle: String) throws -> Int {
        try Int(#require(lines.first { $0.text.contains(needle) }).number)
    }

    /// The installed text a target maps to ("" when it does not map).
    func shown(_ target: EvidenceTarget) -> String? {
        guard let source = EvidenceSpan.sourceRange(for: target, lines: lines),
              let rendered = EvidenceSpan.renderedRange(for: source, lines: lines, in: document)
        else {
            return nil
        }
        return Array(CoreFixtures.installedText(document).utf16).slice(rendered)
    }
}

import Testing

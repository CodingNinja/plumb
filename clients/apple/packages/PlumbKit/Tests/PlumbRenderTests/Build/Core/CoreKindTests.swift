import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// Attribute assertions per core kind on the synthetic core-blocks page (APP_DESIGN §5.3.2, §4.5.9, §5.4.1).
@Suite("RenderService core kinds")
struct CoreKindTests {
    let built = CoreBlocksPage.make()

    func document(_ context: RenderContext = .standard, extensions: RenderExtensions = .core) async throws -> RenderDocument {
        try await RenderService().build(firstPage: built.page, context: context, extensions: extensions)
    }

    func builtText(_ role: String, in document: RenderDocument) throws -> BuiltText {
        let id = try #require(built.ids[role])
        return try BuiltText(#require(document.block(id: id)))
    }

    @Test func everyPageBlockBecomesOneBlockInOrder() async throws {
        let document = try await document()
        #expect(document.blocks.map(\.id) == built.page.blocks.map(\.id))
        #expect(document.isComplete)
        for block in document.blocks where !block.text.characters.isEmpty {
            #expect(block.text.characters.last == "\n", "block \(block.id) must end with its paragraph separator")
        }
    }

    @Test func paragraphBodyIsReaderTextAtBase() async throws {
        let text = try await builtText("inlines", in: document())
        let font = try #require(text.font(at: "Body with"))
        #expect(font.pointSize == 15)
        #expect(text.color(at: "Body with") == DSName.text)
        let paragraph = try #require(text.paragraph(at: "Body with"))
        #expect(paragraph.minimumLineHeight == 24 && paragraph.maximumLineHeight == 24)
        #expect(paragraph.paragraphSpacing == 14)
        #expect(paragraph.hyphenationFactor == 0)
    }

    @Test func emphasisStrongStrikethroughAndInlineCode() async throws {
        let text = try await builtText("inlines", in: document())
        #expect(try #require(text.font(at: "emphasis")).isItalic)
        #expect(try #require(text.font(at: "strong")).weight == .semibold)
        #expect(try #require(text.font(at: "Body with")).weight == .regular)
        #expect(text.attributes(at: "struck")[.strikethroughStyle] as? Int == NSUnderlineStyle.single.rawValue)
        let code = try #require(text.font(at: "inline code"))
        #expect(code.isMonospaced)
        #expect(abs(code.pointSize - 15 * 0.88) < 0.01)
        #expect(text.background(at: "inline code") == DSName.sunken)
        #expect(text.background(at: "Body with") == nil)
    }

    @Test func linksAreAccentAndCarryTheirResolution() async throws {
        let text = try await builtText("inlines", in: document())
        #expect(text.color(at: "guide") == DSName.systemAccent)
        let guide = try #require(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "guide"))
        #expect(guide.kind == .link && guide.rawTarget == "docs/guide.md" && guide.resolution.status == .ok)
        #expect(guide.livingReference == .resolved)

        let external = try #require(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "external site"))
        #expect(external.resolution.status == .externalUnchecked && external.livingReference == .unchecked)
        #expect(text.color(at: "external site") == DSName.systemAccent)
        #expect(text.underline(at: "external site") == nil, "external links are never checked, so they get no reference underline")
    }

    @Test func livingReferencesUnderlineByState() async throws {
        let text = try await builtText("inlines", in: document())
        // Resolved file, symbol or doc: 1pt dotted label.tertiary.
        for resolved in ["guide", "src/trim/README.md", "Setup"] {
            let underline = try #require(text.underline(at: resolved), "\(resolved)")
            #expect(underline.style == NSUnderlineStyle.single.union(.patternDot).rawValue)
            #expect(underline.color == DSName.tertiary)
        }
        // Missing: the heavier dashed underline in signal.act.
        for missing in ["missing page", "trim_gateway()"] {
            let underline = try #require(text.underline(at: missing), "\(missing)")
            #expect(underline.style == NSUnderlineStyle.thick.union(.patternDash).rawValue)
            #expect(underline.color == DSName.act)
        }
        #expect(text.color(at: "src/trim/README.md") == DSName.text, "mentions keep the body colour: accent never means a state")
        let mention = try #require(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "src/trim/README.md"))
        #expect(mention.kind == .mention)
        let codeMention = try #require(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "trim_gateway()"))
        #expect(codeMention.kind == .codeMention && codeMention.resolution.status == .missingSymbol)
        let wikilink = try #require(text.plumb(AttributeScopes.PlumbAttributes.LinkTargetAttribute.self, at: "Setup"))
        #expect(wikilink.kind == .wikilink)
    }

    @Test func brokenReferencesBecomeFindingDotOverlays() async throws {
        let document = try await document()
        let overlays = document.livingReferenceOverlays
        #expect(overlays.count == 2)
        #expect(overlays.allSatisfy { $0.state == .reference(.broken) && $0.blockID == built.ids["inlines"] })
        let slices = overlays.map { overlay in
            String(decoding: Array(built.tree.source.utf8)[overlay.sourceRange], as: UTF8.self)
        }
        #expect(slices == ["missing page", "`trim_gateway()`"])
        #expect(Set(overlays.map(\.id)).count == overlays.count)
    }

    @Test func softAndHardBreaks() async throws {
        let text = try await builtText("inlines", in: document())
        #expect(text.string.contains("guide plus an"), "a soft break reads as a space")
        #expect(text.string.contains(".\u{2028}Mentions"), "a hard break is a line separator inside the paragraph")
    }

    @Test func headingsFollowTheTypeScaleAndCarryAnchors() async throws {
        let document = try await document()
        let expected: [(String, String, CGFloat, CGFloat, String)] = [
            ("title", "Core blocks", 30, 36, DSName.text),
            ("h2", "Lists", 21, 28, DSName.text),
            ("h3", "Quotes and rules", 17, 24, DSName.text),
            ("h4", "Fourth level", 15, 22, DSName.text),
            ("h5", "Fifth level", 13, 18, DSName.secondary),
            ("h6", "Sixth level", 13, 18, DSName.secondary),
        ]
        for (role, title, size, line, color) in expected {
            let text = try builtText(role, in: document)
            let font = try #require(text.font(at: title))
            #expect(font.pointSize == size, "\(role)")
            #expect(font.weight == .semibold, "\(role)")
            #expect(text.paragraph(at: title)?.minimumLineHeight == line, "\(role)")
            #expect(text.color(at: title) == color, "\(role)")
            #expect(text.plumb(AttributeScopes.PlumbAttributes.BlockKindAttribute.self, at: title) == .heading)
        }
        #expect(try builtText("title", in: document).font(at: "Core blocks")?.fontName.contains("NewYork") == true, "H1 is New York")
        #expect(try builtText("h2", in: document).plumb(AttributeScopes.PlumbAttributes.AnchorAttribute.self, at: "Lists") == "lists")
        #expect(try builtText("h2", in: document).paragraph(at: "Lists")?.paragraphSpacingBefore == 36)
    }

    @Test func h1EqualToTheDocumentTitleIsNotRepeated() async throws {
        let titled = try await document(RenderContext(documentTitle: "Core blocks"))
        let id = try #require(built.ids["title"])
        let block = try #require(titled.block(id: id))
        #expect(block.text.characters.isEmpty, "the header shows the title")
        #expect(titled.block(anchor: "core-blocks")?.id == id, "the anchor still lands on the block")
        let other = try await document(RenderContext(documentTitle: "Another title"))
        #expect(try String(#require(other.block(id: id)).text.characters) == "Core blocks\n")
        let h2 = try await document(RenderContext(documentTitle: "Lists"))
        #expect(try String(#require(h2.block(id: built.ids["h2"] ?? "")).text.characters) == "Lists\n", "only an H1 is suppressed")
    }

    @Test func bulletsNestWithMarkersIndentAndSpacing() async throws {
        let text = try await builtText("bullets", in: document())
        #expect(text.string == "\u{2022}\tFirst bullet\n\u{25E6}\tNested bullet\n\u{25AA}\tDeeper bullet\n\u{2022}\tSecond bullet\n")
        #expect(text.color(at: "\u{2022}") == DSName.secondary)
        #expect(text.color(at: "First bullet") == DSName.text)
        for (item, level) in [("First bullet", 0), ("Nested bullet", 1), ("Deeper bullet", 2)] {
            let paragraph = try #require(text.paragraph(at: item))
            #expect(paragraph.firstLineHeadIndent == CGFloat(22 * level), "\(item)")
            #expect(paragraph.headIndent == CGFloat(22 * (level + 1)), "\(item)")
            #expect(paragraph.paragraphSpacing == 4, "tight lists: 4pt between items")
        }
        #expect(text.paragraph(at: "Second bullet")?.paragraphSpacing == 14, "the list ends with body spacing")
        #expect(text.plumb(AttributeScopes.PlumbAttributes.BlockKindAttribute.self, at: "\u{2022}") == .list)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.SourceRangeAttribute.self, at: "\u{2022}") == nil, "markers are not source text")
    }

    @Test func orderedListsCountFromStartAndLooseListsSpaceItems() async throws {
        let text = try await builtText("ordered", in: document())
        #expect(text.string == "3.\tThird step\n4.\tFourth step\n")
        #expect(text.color(at: "3.") == DSName.secondary)
        #expect(text.paragraph(at: "Third step")?.paragraphSpacing == 10, "loose lists: 10pt between items")
    }

    @Test func taskListsAreReadOnlyAccentSquares() async throws {
        let text = try await builtText("tasks", in: document())
        let marker = TaskMarkerAttachmentProvider.attachmentCharacter
        #expect(text.string == "\(marker)\tOpen task\n\(marker)\tDone task\n")
        let runs = text.attributed.runs.compactMap { $0[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] }
        #expect(runs.map(\.kind) == [.taskOpen, .taskDone])
        #expect(runs.allSatisfy { $0.placement == .inline })
        #expect(text.color(at: marker) == DSName.systemAccent)
        #expect(text.color(at: "Open task") == DSName.text)
        #expect(text.color(at: "Done task") == DSName.secondary, "checked text is label.secondary")
        #expect(text.attributes(at: "Done task")[.strikethroughStyle] == nil, "no strikethrough")
        #expect(TaskMarkerAttachmentProvider(done: true).symbolName == "checkmark.square.fill")
        #expect(TaskMarkerAttachmentProvider(done: false).symbolName == "square")
        #expect(TaskMarkerAttachmentProvider(done: true).accessibilityLabel == "Task, done")
        #expect(TaskMarkerAttachmentProvider(done: false).accessibilityLabel == "Task, not done")
        #expect(RenderExtensions.core.provider(for: .taskOpen) != nil && RenderExtensions.core.provider(for: .taskDone) != nil)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.AnchorAttribute.self, at: "Open task") == nil)
    }

    @Test func blockQuotesCarryDepthIndentAndSecondaryText() async throws {
        let text = try await builtText("quote", in: document())
        #expect(text.string == "A quoted line.\nA nested quote.\n")
        #expect(text.plumb(AttributeScopes.PlumbAttributes.QuoteDepthAttribute.self, at: "A quoted line.") == 1)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.QuoteDepthAttribute.self, at: "A nested quote.") == 2)
        #expect(text.color(at: "A quoted line.") == DSName.secondary)
        #expect(text.paragraph(at: "A quoted line.")?.headIndent == 16)
        #expect(text.paragraph(at: "A nested quote.")?.headIndent == 32)
        #expect(text.font(at: "A quoted line.")?.isItalic == false, "technical quotes are upright")
        let editorial = try await builtText("quote", in: document(RenderContext(style: .editorial)))
        #expect(editorial.font(at: "A quoted line.")?.isItalic == true, "editorial quotes are New York Italic")
    }

    @Test func thematicBreakIsARuleParagraphOverItsSpan() async throws {
        let document = try await document()
        let id = try #require(built.ids["rule"])
        let text = try BuiltText(#require(document.block(id: id)))
        #expect(text.string == "\n")
        let range = try #require(text.attributed.runs.first?[AttributeScopes.PlumbAttributes.SourceRangeAttribute.self])
        #expect(range == built.page.blocks.first { $0.id == id }?.range)
        #expect(text.attributed.runs.first?[AttributeScopes.PlumbAttributes.BlockKindAttribute.self] == .thematicBreak)
        let paragraph = try #require(text.ns.attribute(.paragraphStyle, at: 0, effectiveRange: nil) as? NSParagraphStyle)
        #expect(paragraph.paragraphSpacingBefore == 32 && paragraph.paragraphSpacing == 32 && paragraph.alignment == .center)
    }

    @Test func everyRunCarriesBlockIDAndSourceTextMapsBack() async throws {
        let document = try await document()
        let source = Array(built.tree.source.utf8)
        let installed = document.installedUTF16
        for block in document.blocks {
            for run in block.text.runs {
                #expect(run[AttributeScopes.PlumbAttributes.BlockIDAttribute.self] == block.id)
                #expect(run[AttributeScopes.PlumbAttributes.BlockKindAttribute.self] != nil)
            }
        }
        for block in TreeWalk.blocks(built.page.blocks) {
            for (inline, text) in TreeWalk.verbatim(TreeWalk.inlines(of: block)) {
                let span = Int(inline.range.startOffset) ..< Int(inline.range.endOffset)
                #expect(String(decoding: source[span], as: UTF8.self) == text)
                let rendered = try #require(document.renderedRange(for: inline.range), "\(text)")
                #expect(String(decoding: installed[rendered], as: UTF16.self) == text)
            }
        }
    }

    @Test func customAnchorsLandOnTheirBlock() async throws {
        let document = try await document()
        let text = try builtText("tasks", in: document)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.AnchorAttribute.self, at: TaskMarkerAttachmentProvider.attachmentCharacter) == "custom-tasks")
        #expect(document.block(anchor: "custom-tasks")?.id == built.ids["tasks"])
    }
}

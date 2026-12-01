import Foundation
import PlumbClient
import PlumbDesign

/// Turns render-tree inlines into attributed runs (APP_DESIGN §5.3.2, §4.5.9). It only reads the tree: the text of a
/// run is the text the tree carries, never anything derived from markdown, and every run carries its inline's
/// source range.
struct InlineRenderer {
    let sheet: RenderStyleSheet
    /// True when the extras (m6b-15) are installed: footnote markers, `kbd`/`sup`/`sub`/`br` and images then go to
    /// ExtrasInlineRenderer; without them they read as plain text, as the core reader always did.
    var extras = false
    /// True when a `.math` attachment provider is installed: inline math is then an attachment (M6b math), not source.
    var mathAttachments = false

    /// U+2028: a line break inside the paragraph (hard breaks, `<br>`).
    static let lineSeparator = "\u{2028}"

    func render(_ inlines: [RenderInline], style: RunStyle) -> AttributedString {
        var out = AttributedString()
        append(inlines, style: style, into: &out)
        return out
    }

    func append(_ inlines: [RenderInline], style: RunStyle, into out: inout AttributedString) {
        for inline in inlines {
            append(inline, style: style, into: &out)
        }
    }

    func run(_ text: String, range: SourceRange?, style: RunStyle) -> AttributedString {
        AttributedString(text, attributes: style.attributes(sheet: sheet, sourceRange: range))
    }

    private func append(_ inline: RenderInline, style: RunStyle, into out: inout AttributedString) {
        var style = style
        if extras {
            switch inline.data {
            case .footnoteRef, .htmlInline, .image:
                out += ExtrasInlineRenderer(sheet: sheet).render([inline], style: style)
                return
            default:
                break
            }
        }
        switch inline.data {
        case let .text(text):
            out += run(text.text, range: inline.range, style: style)
        case let .emphasis(span):
            style.italic = true
            append(span.children, style: style, into: &out)
        case let .strong(span):
            style.strong = true
            append(span.children, style: style, into: &out)
        case let .strikethrough(span):
            style.strikethrough = true
            append(span.children, style: style, into: &out)
        case let .code(code):
            style.code = true
            if let mention = code.mention {
                style.link = LinkTarget(kind: .codeMention, rawTarget: code.text, resolution: mention.resolution)
            }
            out += run(code.text, range: inline.range, style: style)
        case let .link(link):
            style.tone = .accent
            style.link = LinkTarget(kind: .link, rawTarget: link.rawTarget, resolution: link.resolution)
            append(link.children, style: style, into: &out)
        case let .wikilink(wikilink):
            style.tone = .accent
            style.link = LinkTarget(kind: .wikilink, rawTarget: wikilink.rawTarget, resolution: wikilink.resolution)
            out += run(wikilink.text, range: inline.range, style: style)
        case let .mention(mention):
            style.link = LinkTarget(kind: .mention, rawTarget: "", resolution: mention.resolution)
            out += run(mention.text, range: inline.range, style: style)
        case .softBreak:
            out += run(" ", range: inline.range, style: style)
        case .hardBreak:
            out += run(Self.lineSeparator, range: inline.range, style: style)
        case let .htmlInline(html):
            // The safe subset (kbd, sup, sub, br) is drawn by the extras extension; here its content reads as text.
            if html.tag == .br {
                out += run(Self.lineSeparator, range: inline.range, style: style)
            } else {
                append(html.children, style: style, into: &out)
            }
        case let .image(image):
            // No image bytes in the core reader: the alt text, dimmed, as an honest caption of what is there.
            style.dimmed = true
            style.link = LinkTarget(kind: .image, rawTarget: image.rawSrc, resolution: image.resolution)
            out += run(image.alt.isEmpty ? image.rawSrc : image.alt, range: inline.range, style: style)
        case let .footnoteRef(reference):
            style.dimmed = true
            out += run(reference.label, range: inline.range, style: style)
        case .math where mathAttachments:
            // One attachment character aligned to the baseline; the TeX travels in the descriptor.
            let descriptor = AttachmentDescriptor(
                kind: .math,
                id: "\(style.blockID)@\(inline.range.startOffset)",
                placement: .inline,
                source: .inline(inline)
            )
            var attributes = style.attributes(sheet: sheet, sourceRange: inline.range)
            attributes[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] = descriptor
            out += AttributedString(TaskMarkerAttachmentProvider.attachmentCharacter, attributes: attributes)
        case let .math(math):
            style.dimmed = true
            style.code = true
            out += run(math.tex, range: inline.range, style: style)
        case let .htmlRaw(html):
            // Unsafe HTML is never executed: its source, dimmed (§10.3).
            style.dimmed = true
            style.code = true
            out += run(html.source, range: inline.range, style: style)
        case .unknown:
            // A kind from a newer daemon carries no data this client decoded, so there is no text to show.
            break
        }
    }
}

extension [RenderInline] {
    /// The text the inlines read as (heading titles, H1 against the document title). Breaks read as spaces.
    var plainText: String {
        var out = ""
        for inline in self {
            switch inline.data {
            case let .text(text): out += text.text
            case let .emphasis(span), let .strong(span), let .strikethrough(span): out += span.children.plainText
            case let .code(code): out += code.text
            case let .link(link): out += link.children.plainText
            case let .wikilink(wikilink): out += wikilink.text
            case let .mention(mention): out += mention.text
            case .softBreak, .hardBreak: out += " "
            case let .htmlInline(html): out += html.children.plainText
            case let .image(image): out += image.alt
            case let .footnoteRef(reference): out += reference.label
            case let .math(math): out += math.tex
            case let .htmlRaw(html): out += html.source
            case .unknown: break
            }
        }
        return out
    }
}

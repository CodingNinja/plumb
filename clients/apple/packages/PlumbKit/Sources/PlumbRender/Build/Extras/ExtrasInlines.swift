import Foundation
import PlumbClient
import PlumbDesign

/// The inline kinds the core reader only shows as plain text (APP_DESIGN §5.3.2, §10.3): footnote markers, the safe
/// HTML subset (`kbd`, `sup`, `sub`, `br`) and images. Everything else goes to the core InlineRenderer, so a run from
/// here carries the same link, living-reference and source-range attributes as one from there. Blocks of this folder
/// use it for their own inlines; the core builder's paragraphs can use it through `render(_:style:)` once its
/// InlineRenderer hands these three kinds over (handoffs/m6b-15.md, Needs).
struct ExtrasInlineRenderer {
    let sheet: RenderStyleSheet

    /// Superscript and subscript text is 0.75em; a footnote marker is 0.7em (the `footnoteMarker` element).
    static let scriptScale: CGFloat = 0.75
    /// The baseline shift of superscript text and footnote markers, in em of the surrounding text.
    static let superscriptRise: CGFloat = 0.38
    static let subscriptDrop: CGFloat = 0.2
    /// The narrow no-break space padding a keycap.
    static let keycapPadding = "\u{202F}"
    private static let separator = " \u{00B7} "

    static func rise(_ size: CGFloat) -> CGFloat {
        (size * superscriptRise * 100).rounded() / 100
    }

    static func drop(_ size: CGFloat) -> CGFloat {
        (size * subscriptDrop * 100).rounded() / 100
    }

    private var base: InlineRenderer { InlineRenderer(sheet: sheet) }

    func render(_ inlines: [RenderInline], style: RunStyle) -> AttributedString {
        var out = AttributedString()
        for inline in inlines {
            append(inline, style: style, into: &out)
        }
        return out
    }

    private func append(_ inline: RenderInline, style: RunStyle, into out: inout AttributedString) {
        var style = style
        switch inline.data {
        case let .emphasis(span):
            style.italic = true
            out += render(span.children, style: style)
        case let .strong(span):
            style.strong = true
            out += render(span.children, style: style)
        case let .strikethrough(span):
            style.strikethrough = true
            out += render(span.children, style: style)
        case let .link(link):
            style.tone = .accent
            style.link = LinkTarget(kind: .link, rawTarget: link.rawTarget, resolution: link.resolution)
            out += render(link.children, style: style)
        case let .footnoteRef(reference):
            out += footnote(reference, range: inline.range, style: style)
        case let .htmlInline(tag):
            out += html(tag, range: inline.range, style: style)
        case let .image(image):
            out += self.image(image, inline: inline, style: style)
        default:
            out += base.render([inline], style: style)
        }
    }

    // MARK: Footnotes

    /// The marker: the label at 0.7em, raised, in accent, linking to the footnote block when the tree found one.
    /// A footnote has no slug, so the link target carries the definition's block id in `resolution.anchor` and
    /// `[^label]` as the written target (decisions/m6b-15-extras-model.md).
    func footnote(_ reference: RenderFootnoteRef, range: SourceRange, style: RunStyle) -> AttributedString {
        var marker = style
        marker.element = .footnoteMarker
        marker.paragraph = style.paragraph
        marker.tone = .accent
        marker.dimmed = false
        marker.link = nil
        marker.strong = false
        marker.italic = false
        var run = AttributedString(reference.label, attributes: marker.attributes(sheet: sheet, sourceRange: range))
        if let blockID = reference.blockID {
            run[AttributeScopes.PlumbAttributes.LinkTargetAttribute.self] = LinkTarget(
                kind: .link,
                rawTarget: "[^\(reference.label)]",
                resolution: LinkResolution(status: .ok, anchor: blockID)
            )
        }
        let size = sheet.spec(style.element).size
        return ExtrasText.offsetBaseline(run, by: Self.rise(size))
    }

    // MARK: HTML subset

    private func html(_ html: RenderHtmlInline, range: SourceRange, style: RunStyle) -> AttributedString {
        switch html.tag {
        case .br:
            return base.run(InlineRenderer.lineSeparator, range: range, style: style)
        case .kbd:
            var keycap = style
            keycap.code = true
            keycap.strong = false
            let pad = base.run(Self.keycapPadding, range: nil, style: keycap)
            return pad + render(html.children, style: keycap) + pad
        case .sup:
            let size = sheet.spec(style.element).size
            return ExtrasText.scaleFonts(render(html.children, style: style), by: Self.scriptScale, baseline: Self.rise(size))
        case .sub:
            let size = sheet.spec(style.element).size
            return ExtrasText.scaleFonts(render(html.children, style: style), by: Self.scriptScale, baseline: -Self.drop(size))
        default:
            // A tag from a newer daemon: its children as text, like the core reader.
            return render(html.children, style: style)
        }
    }

    // MARK: Images

    /// The honest rendering while the reader has no image bytes (M6a has no image op): the image glyph and the alt
    /// text as a caption in label.secondary (the file name when there is no alt text). A remote image is never loaded
    /// and says so; the app fetches no URL. A repository image keeps its link target, so a broken path draws as one.
    func image(_ image: RenderImage, inline: RenderInline, style: RunStyle) -> AttributedString {
        var glyphStyle = style
        glyphStyle.link = nil
        glyphStyle.dimmed = true
        var container = glyphStyle.attributes(sheet: sheet, sourceRange: nil)
        container[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] = AttachmentDescriptor(
            kind: .imageGlyph,
            id: "\(style.blockID)/image/\(inline.range.startOffset)",
            placement: .inline,
            source: .inline(inline),
            sizeHint: ExtrasSymbolProvider.size(for: sheet.context)
        )
        var captionStyle = style
        captionStyle.dimmed = true
        captionStyle.link = LinkTarget(kind: .image, rawTarget: image.rawSrc, resolution: image.resolution)
        let caption = Self.caption(for: image)
        var out = AttributedString(TaskMarkerAttachmentProvider.attachmentCharacter, attributes: container)
        out += base.run(" ", range: nil, style: glyphStyle)
        out += base.run(caption, range: inline.range, style: captionStyle)
        if image.remoteBlocked {
            out += base.run(Self.separator + String(localized: "image.remoteBlocked", table: "Extras", bundle: .module), range: nil, style: glyphStyle)
        }
        return out
    }

    /// The alt text, else the file name of the source.
    static func caption(for image: RenderImage) -> String {
        if !image.alt.isEmpty {
            return image.alt
        }
        let name = image.rawSrc.split(separator: "/").last.map(String.init) ?? image.rawSrc
        return name.isEmpty ? image.rawSrc : name
    }
}

import Foundation
import PlumbClient
import PlumbDesign

/// Why a page could not be built.
public enum RenderBuildError: Error, Sendable, Equatable {
    /// An installed extension returned a block with another id than the render-tree block it was given.
    case extensionBlockMismatch(kind: String, expected: String, got: String)
}

/// Builds the RenderDocument blocks of one render page: the core kinds itself (paragraphs, headings, lists and task
/// lists, block quotes, thematic breaks and their inlines), every other kind through the installed RenderExtension,
/// and kinds without one as their source text dimmed in label.secondary (APP_DESIGN §10.3). It reads only the tree:
/// no markdown text decides anything. Not Sendable: it lives inside one RenderService call.
struct RenderTreeBuilder {
    let sheet: RenderStyleSheet
    let extensions: RenderExtensions
    /// Block id -> the first anchor slug that lands on it (custom `{#id}` and `<a name>` anchors on non-headings).
    let anchorsByBlock: [String: String]

    private var context: RenderContext { sheet.context }
    private var inlines: InlineRenderer {
        InlineRenderer(sheet: sheet, extras: extensions.provider(for: .imageGlyph) != nil,
                       mathAttachments: extensions.provider(for: .math) != nil)
    }

    /// Where a nested block sits: inside how many quotes, how far right, in which list level, and whether its text
    /// is dimmed (fallback source, checked tasks).
    private struct Frame {
        let blockID: String
        var quoteDepth = 0
        var indent: CGFloat = 0
        var listLevel = 0
        var dimmed = false
        /// Inside the dimmed fallback of a kind without an extension: nested blocks stay source too.
        var fallback = false
        var topLevel = true
    }

    init(sheet: RenderStyleSheet, extensions: RenderExtensions, anchors: AnchorTable) {
        self.sheet = sheet
        self.extensions = extensions
        var byBlock: [String: String] = [:]
        for anchor in anchors.anchors where byBlock[anchor.blockID] == nil {
            byBlock[anchor.blockID] = anchor.slug
        }
        anchorsByBlock = byBlock
    }

    /// One built block per page block, in page order.
    func blocks(for page: RenderPage) throws -> [RenderDocument.Block] {
        try page.blocks.map(block(_:))
    }

    func block(_ block: RenderBlock) throws -> RenderDocument.Block {
        let kind = RenderDocument.BlockKind(block.kind)
        if let built = try extensionBlock(block, topLevelID: block.id) {
            return built
        }
        let text = core(block, frame: Frame(blockID: block.id))
        return RenderDocument.Block(id: block.id, kind: kind, sourceRange: block.range, sectionPath: block.sectionPath, text: text)
    }

    // MARK: Dispatch

    /// The installed extension's block for this kind, with the top-level block id and kind stamped on runs that lack
    /// them. Nil when no extension claims the kind.
    private func extensionBlock(_ block: RenderBlock, topLevelID: String) throws -> RenderDocument.Block? {
        guard let renderExtension = extensions.builder(for: block.kind) else { return nil }
        let built = try renderExtension.build(block, context: context, inlines: RenderInlineBuilder())
        guard built.id == block.id else {
            throw RenderBuildError.extensionBlockMismatch(kind: block.kind.rawValue, expected: block.id, got: built.id)
        }
        var text = built.text
        let kind = RenderDocument.BlockKind(block.kind)
        for (value, range) in text.runs[AttributeScopes.PlumbAttributes.BlockIDAttribute.self] where value == nil {
            text[range][AttributeScopes.PlumbAttributes.BlockIDAttribute.self] = topLevelID
        }
        for (value, range) in text.runs[AttributeScopes.PlumbAttributes.BlockKindAttribute.self] where value == nil {
            text[range][AttributeScopes.PlumbAttributes.BlockKindAttribute.self] = kind
        }
        return RenderDocument.Block(
            id: built.id,
            kind: built.kind,
            sourceRange: built.sourceRange,
            sectionPath: built.sectionPath,
            text: text,
            attachment: built.attachment
        )
    }

    /// A block's text at its place in the tree. Nested blocks of other kinds go to their extension too (its text is
    /// spliced in; an attachment shows only if the extension put it on a run), else to the dimmed fallback.
    private func core(_ block: RenderBlock, frame: Frame) -> AttributedString {
        switch block.data {
        case let .paragraph(paragraph):
            return self.paragraph(paragraph.inlines, block: block, frame: frame)
        case let .heading(heading):
            return self.heading(heading, block: block, frame: frame)
        case let .blockquote(quote):
            return blockquote(quote.children, block: block, frame: frame)
        case let .list(list):
            return self.list(list, block: block, frame: frame)
        case .thematicBreak:
            return rule(block, frame: frame)
        default:
            return fallback(block, frame: frame)
        }
    }

    private func nested(_ block: RenderBlock, frame: Frame) -> AttributedString {
        if !frame.fallback, let built = try? extensionBlock(block, topLevelID: frame.blockID) {
            return placed(built.text, in: frame)
        }
        return core(block, frame: frame)
    }

    /// An extension's text at its place in a quote or list item: the frame's quote depth on runs that lack one (so
    /// the fragment draws the bar), and its paragraph styles shifted by the frame's indent (a run with none gets the
    /// body style at that indent), as the core kinds are.
    private func placed(_ text: AttributedString, in frame: Frame) -> AttributedString {
        guard frame.quoteDepth > 0 || frame.indent != 0 else { return text }
        var text = text
        if frame.quoteDepth > 0 {
            for (value, range) in text.runs[AttributeScopes.PlumbAttributes.QuoteDepthAttribute.self] where value == nil {
                text[range][AttributeScopes.PlumbAttributes.QuoteDepthAttribute.self] = frame.quoteDepth
            }
        }
        if frame.indent != 0 {
            for run in Array(text.runs) {
                text[run.range].mergeAttributes(sheet.shiftedParagraphAttributes(of: AttributedString(text[run.range]), by: frame.indent))
            }
        }
        return text
    }

    // MARK: Core kinds

    private func baseStyle(_ element: DSReaderElement, block: RenderBlock, frame: Frame) -> RunStyle {
        let quoted = frame.quoteDepth > 0
        let paragraphElement: DSReaderElement = element == .blockQuote ? .body : element
        var style = RunStyle(
            element: element,
            paragraph: sheet.paragraphStyle(paragraphElement, indent: frame.indent),
            blockID: frame.blockID,
            blockKind: RenderDocument.BlockKind(block.kind)
        )
        style.quoteDepth = frame.quoteDepth
        style.dimmed = frame.dimmed
        if quoted {
            style.tone = .secondary
        }
        if frame.topLevel, let slug = anchorsByBlock[block.id] {
            style.anchor = slug
        }
        return style
    }

    private func paragraph(_ content: [RenderInline], block: RenderBlock, frame: Frame) -> AttributedString {
        let style = baseStyle(frame.quoteDepth > 0 ? .blockQuote : .body, block: block, frame: frame)
        return closed(inlines.render(content, style: style), style: style)
    }

    private func heading(_ heading: RenderHeading, block: RenderBlock, frame: Frame) -> AttributedString {
        if frame.topLevel, heading.level == 1, let title = context.documentTitle,
           heading.inlines.plainText.trimmingCharacters(in: .whitespacesAndNewlines) == title.trimmingCharacters(in: .whitespacesAndNewlines) {
            // The header already shows the title (§5.3.2): the block stays (anchors land on it) but draws nothing.
            return AttributedString()
        }
        let element: DSReaderElement = switch heading.level {
        case ...1: .h1
        case 2: .h2
        case 3: .h3
        case 4: .h4
        case 5: .h5
        default: .h6
        }
        var style = baseStyle(element, block: block, frame: frame)
        style.anchor = heading.anchor.isEmpty ? style.anchor : heading.anchor
        return closed(inlines.render(heading.inlines, style: style), style: style)
    }

    private func blockquote(_ children: [RenderBlock], block _: RenderBlock, frame: Frame) -> AttributedString {
        var inner = frame
        inner.quoteDepth += 1
        inner.indent += sheet.typography.quoteIndent
        inner.topLevel = false
        var out = AttributedString()
        for child in children {
            out += nested(child, frame: inner)
        }
        return out
    }

    private func rule(_ block: RenderBlock, frame: Frame) -> AttributedString {
        var style = baseStyle(.horizontalRule, block: block, frame: frame)
        style.paragraph = sheet.ruleStyle(indent: frame.indent)
        // The rule has no text: its separator carries the block's span so overlays and positions find it.
        return AttributedString("\n", attributes: style.attributes(sheet: sheet, sourceRange: block.range))
    }

    private func list(_ list: RenderList, block: RenderBlock, frame: Frame) -> AttributedString {
        let loose = !list.tight
        var out = AttributedString()
        for (index, item) in list.items.enumerated() {
            let last = index == list.items.count - 1 && frame.listLevel == 0
            out += self.item(item, at: index, of: list, loose: loose, last: last, block: block, frame: frame)
        }
        return out
    }

    private func item(
        _ item: RenderListItem,
        at index: Int,
        of list: RenderList,
        loose: Bool,
        last: Bool,
        block: RenderBlock,
        frame: Frame
    ) -> AttributedString {
        let level = frame.listLevel
        var itemFrame = frame
        itemFrame.topLevel = false
        itemFrame.dimmed = frame.dimmed || item.task == .done
        var markerStyle = baseStyle(.listItem, block: block, frame: frame)
        markerStyle.paragraph = sheet.listItemStyle(level: level, loose: loose, indent: frame.indent, last: last && item.children.count <= 1)
        markerStyle.tone = .secondary
        if index > 0 {
            // A custom anchor on the list lands on its first marker.
            markerStyle.anchor = nil
        }

        var out = AttributedString()
        out += marker(for: item, at: index, of: list, level: level, block: block, style: markerStyle)
        out += AttributedString("\t", attributes: markerStyle.separatorAttributes(sheet: sheet))

        var children = item.children[...]
        if let first = children.first, case let .paragraph(paragraph) = first.data {
            children = children.dropFirst()
            var style = baseStyle(frame.quoteDepth > 0 ? .blockQuote : .listItem, block: first, frame: itemFrame)
            style.paragraph = markerStyle.paragraph
            out += closed(inlines.render(paragraph.inlines, style: style), style: style)
        } else {
            out += AttributedString("\n", attributes: markerStyle.separatorAttributes(sheet: sheet))
        }

        var childFrame = itemFrame
        for (offset, child) in children.enumerated() {
            let isLast = last && offset == children.count - 1
            if case let .list(nestedList) = child.data {
                var listFrame = childFrame
                listFrame.listLevel = level + 1
                out += self.list(nestedList, block: child, frame: listFrame)
            } else if case let .paragraph(paragraph) = child.data {
                var style = baseStyle(frame.quoteDepth > 0 ? .blockQuote : .listItem, block: child, frame: itemFrame)
                style.paragraph = sheet.listContinuationStyle(level: level, loose: loose, indent: frame.indent, last: isLast)
                out += closed(inlines.render(paragraph.inlines, style: style), style: style)
            } else {
                childFrame.indent = frame.indent + sheet.listTextIndent(level: level)
                out += nested(child, frame: childFrame)
            }
        }
        return out
    }

    /// Bullets • ◦ ▪ by level and ordered numbers, in label.secondary; task items get the read-only task square
    /// (an inline attachment the TaskMarkerAttachmentProvider draws in accent).
    private func marker(for item: RenderListItem, at index: Int, of list: RenderList, level: Int, block: RenderBlock, style: RunStyle) -> AttributedString {
        if item.task == .open || item.task == .done {
            var taskStyle = style
            taskStyle.tone = .accent
            taskStyle.dimmed = false
            var container = taskStyle.attributes(sheet: sheet, sourceRange: nil)
            let source = item.children.first ?? block
            container[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] = AttachmentDescriptor(
                kind: item.task == .done ? .taskDone : .taskOpen,
                id: "\(style.blockID)/task/\(item.range.startOffset)",
                placement: .inline,
                source: .block(source),
                sizeHint: TaskMarkerAttachmentProvider.size(for: context)
            )
            return AttributedString(TaskMarkerAttachmentProvider.attachmentCharacter, attributes: container)
        }
        let text = list.ordered ? "\(list.start + Int64(index))." : DSReaderTypography.listMarker(level: level)
        return AttributedString(text, attributes: style.attributes(sheet: sheet, sourceRange: nil))
    }

    // MARK: Fallback

    /// The honest rendering of a kind with no installed extension (§10.3): the source text the tree carries for it,
    /// dimmed in label.secondary. Containers show their children the same way.
    private func fallback(_ block: RenderBlock, frame: Frame) -> AttributedString {
        var dimmedFrame = frame
        dimmedFrame.dimmed = true
        dimmedFrame.fallback = true
        var style = baseStyle(.body, block: block, frame: dimmedFrame)
        var sourceStyle = baseStyle(.codeBlock, block: block, frame: dimmedFrame)
        sourceStyle.paragraph = sheet.paragraphStyle(.codeBlock, indent: frame.indent)

        switch block.data {
        case let .code(code):
            return source(code.text, block: block, style: sourceStyle)
        case let .mermaid(mermaid):
            return source(mermaid.source, block: block, style: sourceStyle)
        case let .math(math):
            return source(math.tex, block: block, style: sourceStyle)
        case let .htmlRaw(html):
            return source(html.source, block: block, style: sourceStyle)
        case let .table(table):
            var out = AttributedString()
            for row in [table.header] + table.rows.map(\.cells) {
                for (index, cell) in row.enumerated() {
                    if index > 0 {
                        out += AttributedString("\t", attributes: style.separatorAttributes(sheet: sheet))
                    }
                    out += inlines.render(cell.inlines, style: style)
                }
                out += AttributedString("\n", attributes: style.separatorAttributes(sheet: sheet))
            }
            return out
        case let .callout(callout):
            return titled(callout.title, children: callout.children, block: block, frame: dimmedFrame, style: style)
        case let .details(details):
            return titled(details.summary, children: details.children, block: block, frame: dimmedFrame, style: style)
        case let .footnoteDefinition(footnote):
            var out = AttributedString(footnote.label, attributes: style.attributes(sheet: sheet, sourceRange: nil))
            out += AttributedString("\n", attributes: style.separatorAttributes(sheet: sheet))
            return out + children(footnote.children, frame: dimmedFrame)
        default:
            style.italic = true
            let raw = RenderDocument.BlockKind(block.kind).renderBlockKind.rawValue
            let caption = String(localized: "fallback.unrecognizedKind \(raw)", table: "RenderBuild", bundle: .module)
            return closed(AttributedString(caption, attributes: style.attributes(sheet: sheet, sourceRange: block.range)), style: style)
        }
    }

    private func source(_ text: String, block: RenderBlock, style: RunStyle) -> AttributedString {
        var body = text
        while body.hasSuffix("\n") {
            body.removeLast()
        }
        return closed(AttributedString(body, attributes: style.attributes(sheet: sheet, sourceRange: block.range)), style: style)
    }

    private func titled(_ title: [RenderInline], children: [RenderBlock], block _: RenderBlock, frame: Frame, style: RunStyle) -> AttributedString {
        var out = AttributedString()
        if !title.isEmpty {
            var titleStyle = style
            titleStyle.strong = true
            out += closed(inlines.render(title, style: titleStyle), style: titleStyle)
        }
        return out + self.children(children, frame: frame)
    }

    private func children(_ blocks: [RenderBlock], frame: Frame) -> AttributedString {
        var inner = frame
        inner.topLevel = false
        var out = AttributedString()
        for child in blocks {
            out += core(child, frame: inner)
        }
        return out
    }

    // MARK: Helpers

    /// Ends a paragraph with its separator, styled like the paragraph.
    private func closed(_ text: AttributedString, style: RunStyle) -> AttributedString {
        text + AttributedString("\n", attributes: style.separatorAttributes(sheet: sheet))
    }
}

/// The InlineBuilding RenderService hands to extensions (tables, callouts, footnotes, details): the same runs,
/// links, living references and source ranges as the core kinds, in body style.
struct RenderInlineBuilder: InlineBuilding {
    func attributedString(for inlines: [RenderInline], context: RenderContext) -> AttributedString {
        let sheet = RenderStyleSheet(context: context)
        let style = RunStyle(element: .body, paragraph: sheet.paragraphStyle(.body, indent: 0), blockID: "", blockKind: .paragraph)
        var text = InlineRenderer(sheet: sheet).render(inlines, style: style)
        // RenderService stamps the extension block's id and kind on every run that has none.
        let whole = text.startIndex ..< text.endIndex
        text[whole][AttributeScopes.PlumbAttributes.BlockIDAttribute.self] = nil
        text[whole][AttributeScopes.PlumbAttributes.BlockKindAttribute.self] = nil
        return text
    }
}

#if os(macOS)
    import AppKit
    import PlumbDesign

    /// The reader's text container: the text column's width, no line fragment padding, and the surface layout
    /// fragments and attachments read their geometry from.
    final class ReaderTextContainer: NSTextContainer {
        let surface: ReaderSurface

        init(surface: ReaderSurface) {
            self.surface = surface
            super.init(size: CGSize(width: 0, height: CGFloat.greatestFiniteMagnitude))
            lineFragmentPadding = 0
            widthTracksTextView = false
            heightTracksTextView = false
        }

        /// Built only by ReaderTextView.
        required init(coder _: NSCoder) {
            preconditionFailure("ReaderTextContainer is never decoded")
        }
    }

    /// Hands TextKit 2 a ReaderLayoutFragment for every paragraph (APP_DESIGN §10.3: gutter badges via a custom
    /// NSTextLayoutFragment from the layout manager delegate). Stateless: the surface comes from the container.
    final class ReaderLayoutDelegate: NSObject, NSTextLayoutManagerDelegate {
        func textLayoutManager(_ textLayoutManager: NSTextLayoutManager, textLayoutFragmentFor _: any NSTextLocation, in textElement: NSTextElement) -> NSTextLayoutFragment {
            guard let surface = (textLayoutManager.textContainer as? ReaderTextContainer)?.surface else {
                return NSTextLayoutFragment(textElement: textElement, range: textElement.elementRange)
            }
            return ReaderLayoutFragment(textElement: textElement, range: textElement.elementRange, surface: surface)
        }
    }

    /// One paragraph of the reader. Draws, in order: the installed background decorations, the block-quote bars and
    /// the thematic-break rule, the text, then the gutter decorations. Its rendering surface grows to the gutter and
    /// the wide measure so decorations may draw there.
    final class ReaderLayoutFragment: NSTextLayoutFragment {
        let surface: ReaderSurface

        /// The quote bar (§5.3.2: 3pt left bar, separator.strong) and the rule (64pt centred, separator.strong).
        static let quoteBarWidth: CGFloat = 3
        static let ruleWidth: CGFloat = 64
        static let ruleThickness: CGFloat = 1

        init(textElement: NSTextElement, range: NSTextRange?, surface: ReaderSurface) {
            self.surface = surface
            super.init(textElement: textElement, range: range)
        }

        /// Fragments are made by the layout manager delegate, never decoded.
        required init?(coder _: NSCoder) {
            nil
        }

        // MARK: What the fragment shows

        struct Info {
            var blockID: String?
            var blockKind: RenderDocument.BlockKind?
            var quoteDepth: Int
            var renderedRange: Range<Int>
            var firstOfBlock: Bool
        }

        private static let blockIDKey = NSAttributedString.Key(AttributeScopes.PlumbAttributes.BlockIDAttribute.name)
        private static let blockKindKey = NSAttributedString.Key(AttributeScopes.PlumbAttributes.BlockKindAttribute.name)
        private static let quoteDepthKey = NSAttributedString.Key(AttributeScopes.PlumbAttributes.QuoteDepthAttribute.name)

        var info: Info {
            let paragraph = (textElement as? NSTextParagraph)?.attributedString
            let attributes = (paragraph?.length ?? 0) > 0 ? paragraph?.attributes(at: 0, effectiveRange: nil) ?? [:] : [:]
            let blockID = attributes[Self.blockIDKey] as? String
            var range = 0 ..< 0
            var firstOfBlock = true
            if let manager = textLayoutManager, let content = manager.textContentManager {
                let start = content.offset(from: content.documentRange.location, to: rangeInElement.location)
                let end = content.offset(from: content.documentRange.location, to: rangeInElement.endLocation)
                range = start ..< max(start, end)
                if start > 0, let storage = (content as? NSTextContentStorage)?.textStorage, start <= storage.length {
                    firstOfBlock = storage.attribute(Self.blockIDKey, at: start - 1, effectiveRange: nil) as? String != blockID
                }
            }
            return Info(
                blockID: blockID,
                blockKind: attributes[Self.blockKindKey] as? RenderDocument.BlockKind,
                quoteDepth: attributes[Self.quoteDepthKey] as? Int ?? 0,
                renderedRange: range,
                firstOfBlock: firstOfBlock
            )
        }

        /// True when the paragraph is a block attachment (a table, a diagram): its view overhangs the column to the wide
        /// measure, and sits above the text, so pins drawn in the column's gutter would be hidden under it.
        var isBlockAttachment: Bool {
            textLineFragments.contains { line in
                let characters = line.characterRange
                guard characters.length > 0, characters.location < line.attributedString.length else { return false }
                return (line.attributedString.attribute(.attachment, at: characters.location, effectiveRange: nil) as? ReaderTextAttachment)?.descriptor.placement == .block
            }
        }

        /// How far left the fragment's gutter sits from the column's: a block attachment's pins stand in the gutter just
        /// left of the block's own left edge, so a wide table never overhangs them (the wide measure always keeps at
        /// least the side padding, which is wider than the gutter, free left of it).
        func gutterShift(layout: ReaderColumnLayout) -> CGFloat {
            isBlockAttachment ? layout.wideOverhang : 0
        }

        /// The fragment as decorations see it, in the fragment's own coordinates (the container's x = 0 is the
        /// column's left edge).
        func decorationFragment(info: Info, layout: ReaderColumnLayout) -> DecorationFragment {
            let frame = layoutFragmentFrame
            let height = frame.height
            let column = CGRect(x: -frame.minX, y: 0, width: layout.measure, height: height)
            let gutter = CGRect(x: column.minX - layout.gutterWidth - gutterShift(layout: layout), y: 0, width: layout.gutterWidth, height: height)
            let wide = CGRect(x: column.minX - layout.wideOverhang, y: 0, width: layout.wideMeasure, height: height)
            let firstLine = textLineFragments.first?.typographicBounds ?? CGRect(x: 0, y: 0, width: frame.width, height: height)
            return DecorationFragment(
                blockID: info.blockID,
                blockKind: info.blockKind,
                quoteDepth: info.quoteDepth,
                renderedRange: info.renderedRange,
                frame: CGRect(origin: .zero, size: frame.size),
                firstLine: firstLine,
                gutter: gutter,
                column: column,
                wideColumn: wide
            )
        }

        // MARK: Drawing

        override var renderingSurfaceBounds: CGRect {
            let base = super.renderingSurfaceBounds
            let state = surface.snapshot
            let fragment = decorationFragment(info: info, layout: state.layout)
            var bounds = base.union(fragment.gutter).union(fragment.wideColumn)
            guard Thread.isMainThread else {
                return bounds
            }
            MainActor.assumeIsolated {
                for decoration in state.decorations {
                    bounds = bounds.union(decoration.drawingBounds(for: fragment))
                }
            }
            return bounds
        }

        override func draw(at point: CGPoint, in context: CGContext) {
            guard Thread.isMainThread else {
                super.draw(at: point, in: context)
                return
            }
            let state = surface.snapshot
            let info = info
            let fragment = decorationFragment(info: info, layout: state.layout)
            let overlays = ReaderSurface.overlays(in: state, blockID: info.blockID, range: info.renderedRange, firstOfBlock: info.firstOfBlock)
            // Safety: TextKit draws the reader's fragments on the main thread (checked above) and assumeIsolated runs
            // its closure synchronously on that thread, so the context never crosses threads.
            nonisolated(unsafe) let context = context
            MainActor.assumeIsolated {
                Self.drawDecorations(state.decorations, layer: .background, fragment: fragment, overlays: overlays, appearance: state.appearance, at: point, in: context)
                context.saveGState()
                context.translateBy(x: point.x, y: point.y)
                Self.drawQuoteBars(fragment, typography: DSReaderTypography(baseSize: state.context.baseSize), in: context)
                Self.drawRule(fragment, in: context)
                context.restoreGState()
            }
            let window = MainActor.assumeIsolated { state.decorations.lazy.compactMap { $0.textWindow(for: fragment) }.first }
            if let window {
                // A code line scrolled sideways: the text only shows inside the card's padding.
                context.saveGState()
                context.clip(to: window.clip.offsetBy(dx: point.x, dy: point.y))
                super.draw(at: CGPoint(x: point.x - window.offset, y: point.y), in: context)
                context.restoreGState()
            } else {
                super.draw(at: point, in: context)
            }
            MainActor.assumeIsolated {
                Self.drawDecorations(state.decorations, layer: .gutter, fragment: fragment, overlays: overlays, appearance: state.appearance, at: point, in: context)
            }
        }

        @MainActor private static func drawDecorations(
            _ decorations: [any FragmentDecoration],
            layer: DecorationLayer,
            fragment: DecorationFragment,
            overlays: [RenderOverlay],
            appearance: DSAppearance,
            at point: CGPoint,
            in context: CGContext
        ) {
            for decoration in decorations where decoration.layer == layer && decoration.applies(to: fragment, overlays: overlays) {
                context.saveGState()
                context.translateBy(x: point.x, y: point.y)
                decoration.draw(fragment, overlays: overlays, appearance: appearance, in: context)
                context.restoreGState()
            }
        }

        /// One bar per quote level, at the start of each level's 16pt indent, the fragment's full height (so the
        /// bars of consecutive quote paragraphs join through their spacing).
        @MainActor private static func drawQuoteBars(_ fragment: DecorationFragment, typography: DSReaderTypography, in context: CGContext) {
            guard fragment.quoteDepth > 0 else {
                return
            }
            context.setFillColor(DSPlatformColor.ds.separatorStrong.cgColor)
            for level in 0 ..< fragment.quoteDepth {
                let x = fragment.column.minX + CGFloat(level) * typography.quoteIndent
                context.fill(CGRect(x: x, y: 0, width: Self.quoteBarWidth, height: fragment.frame.height))
            }
        }

        @MainActor private static func drawRule(_ fragment: DecorationFragment, in context: CGContext) {
            guard fragment.blockKind == .thematicBreak else {
                return
            }
            let y = (fragment.frame.height / 2).rounded(.down)
            context.setFillColor(DSPlatformColor.ds.separatorStrong.cgColor)
            context.fill(CGRect(x: (fragment.column.midX - Self.ruleWidth / 2).rounded(), y: y, width: Self.ruleWidth, height: Self.ruleThickness))
        }
    }
#endif

#if os(macOS)
    import AppKit
    import CoreGraphics
    import PlumbDesign

    /// Draws the code card behind a code block (APP_DESIGN §10.3: background via the layout fragment, never a
    /// text attribute): bg.sunken, radius 10, out to the wide measure and never less than 16pt past the text, with
    /// the language label top right and, while a claim or evidence points into the block, line numbers in the gutter.
    /// Each code line is its own fragment, so a fragment draws its slice: the first one rounds the top corners, the
    /// last one the bottom ones. Needs the catalog's host (CodeBlockPresenter.attach) to know which line it is.
    public struct CodeBackgroundDecoration: FragmentDecoration {
        public let catalog: CodeBlockCatalog

        public init(catalog: CodeBlockCatalog) {
            self.catalog = catalog
        }

        public var layer: DecorationLayer { .background }

        @MainActor public func applies(to fragment: DecorationFragment, overlays _: [RenderOverlay]) -> Bool {
            fragment.blockKind == .code && fragment.blockID.flatMap { catalog.info(for: $0) } != nil
        }

        /// What a fragment draws: its place in the block and whether the block shows line numbers.
        struct Slice: Equatable {
            var line: Int
            var first: Bool
            var last: Bool
            var numbers: Bool
        }

        @MainActor func slice(for fragment: DecorationFragment, info: CodeBlockInfo) -> Slice {
            let host = catalog.hostSnapshot
            let block = host?.document?.block(id: info.blockID)
            guard let block else {
                return Slice(line: 0, first: true, last: true, numbers: false)
            }
            let line = info.line(atRelativeOffset: fragment.renderedRange.lowerBound - block.renderedRange.lowerBound)
            // Line numbers mean the original lines, so the formatted view (other lines) shows none.
            let numbers = !info.formatted && CodeBlockCatalog.showsLineNumbers(
                blockID: info.blockID,
                blockRange: Int(block.sourceRange.startOffset) ..< Int(block.sourceRange.endOffset),
                overlays: host?.overlays ?? []
            )
            return Slice(line: line, first: line == 0, last: line == info.lineCount - 1, numbers: numbers)
        }

        @MainActor public func drawingBounds(for fragment: DecorationFragment) -> CGRect {
            fragment.wideColumn.union(fragment.gutter).insetBy(dx: -DS.Metric.codeBlockPaddingH, dy: 0).union(fragment.frame.insetBy(dx: 0, dy: -1))
        }

        /// The sideways scroll of a block that does not wrap: its text shows through the card's inner width
        /// (16pt padding each side), shifted by how far the reader scrolled it. Nil when everything fits or it wraps.
        @MainActor public func textWindow(for fragment: DecorationFragment) -> DecorationTextWindow? {
            scrollGeometry(for: fragment).map { DecorationTextWindow(clip: $0.clip, offset: $0.offset) }
        }

        struct Scroll {
            var clip: CGRect
            var offset: CGFloat
            var maxOffset: CGFloat
            var last: Bool
        }

        @MainActor func scrollGeometry(for fragment: DecorationFragment) -> Scroll? {
            guard fragment.blockKind == .code, let blockID = fragment.blockID, let info = catalog.info(for: blockID), let width = info.contentWidth else { return nil }
            let slice = slice(for: fragment, info: info)
            let reach = CodeGeometry.reach(column: fragment.column, wide: fragment.wideColumn, gutterWidth: fragment.gutter.width, numbers: slice.numbers)
            let padding = DS.Metric.codeBlockPaddingH
            let minX = fragment.column.minX - reach.left + padding
            let maxX = fragment.column.maxX + reach.right - padding
            let maxOffset = max(0, fragment.column.minX + width - maxX)
            guard maxOffset > 0 else { return nil }
            let offset = min(max(0, catalog.scroll(for: blockID)), maxOffset)
            return Scroll(clip: CGRect(x: minX, y: 0, width: maxX - minX, height: fragment.frame.height), offset: offset, maxOffset: maxOffset, last: slice.last)
        }

        @MainActor public func draw(_ fragment: DecorationFragment, overlays _: [RenderOverlay], appearance _: DSAppearance, in context: CGContext) {
            guard let blockID = fragment.blockID, let info = catalog.info(for: blockID) else { return }
            let slice = slice(for: fragment, info: info)
            let reach = CodeGeometry.reach(column: fragment.column, wide: fragment.wideColumn, gutterWidth: fragment.gutter.width, numbers: slice.numbers)
            let minX = fragment.column.minX - reach.left
            let maxX = fragment.column.maxX + reach.right
            // The last slice stops before the block gap; the others reach half a point into the next slice so a
            // fractional fragment edge leaves no seam.
            let maxY = slice.last ? fragment.frame.height - info.gap : fragment.frame.height + 0.5
            let card = CGRect(x: minX, y: 0, width: maxX - minX, height: max(0, maxY))
            context.saveGState()
            context.setFillColor(NSColor.ds.bgSunken.cgColor)
            context.addPath(Self.cardPath(card, topRounded: slice.first, bottomRounded: slice.last))
            context.fillPath()
            context.restoreGState()
            if slice.first, !info.language.isEmpty {
                Self.drawLanguage(info.language, cardMaxX: maxX, in: context)
            }
            if slice.numbers {
                Self.drawLineNumber(slice.line + 1, fragment: fragment, info: info, in: context)
            }
        }

        // MARK: Drawing helpers

        /// The card as a path: square corners where it continues into the next slice.
        static func cardPath(_ rect: CGRect, topRounded: Bool, bottomRounded: Bool) -> CGPath {
            let radius = min(CodeGeometry.cornerRadius, rect.height / 2)
            let top = topRounded ? radius : 0
            let bottom = bottomRounded ? radius : 0
            let path = CGMutablePath()
            path.move(to: CGPoint(x: rect.minX + top, y: rect.minY))
            path.addLine(to: CGPoint(x: rect.maxX - top, y: rect.minY))
            if top > 0 {
                path.addArc(tangent1End: CGPoint(x: rect.maxX, y: rect.minY), tangent2End: CGPoint(x: rect.maxX, y: rect.minY + top), radius: top)
            }
            path.addLine(to: CGPoint(x: rect.maxX, y: rect.maxY - bottom))
            if bottom > 0 {
                path.addArc(tangent1End: CGPoint(x: rect.maxX, y: rect.maxY), tangent2End: CGPoint(x: rect.maxX - bottom, y: rect.maxY), radius: bottom)
            }
            path.addLine(to: CGPoint(x: rect.minX + bottom, y: rect.maxY))
            if bottom > 0 {
                path.addArc(tangent1End: CGPoint(x: rect.minX, y: rect.maxY), tangent2End: CGPoint(x: rect.minX, y: rect.maxY - bottom), radius: bottom)
            }
            path.addLine(to: CGPoint(x: rect.minX, y: rect.minY + top))
            if top > 0 {
                path.addArc(tangent1End: CGPoint(x: rect.minX, y: rect.minY), tangent2End: CGPoint(x: rect.minX + top, y: rect.minY), radius: top)
            }
            path.closeSubpath()
            return path
        }

        static var labelFont: NSFont { NSFont.systemFont(ofSize: DSTextStyle.caption.pointSize, weight: .medium) }
        static var numberFont: NSFont { NSFont.monospacedDigitSystemFont(ofSize: DSTextStyle.caption.pointSize, weight: .regular) }

        static func languageLabel(_ language: String) -> NSAttributedString {
            NSAttributedString(string: language, attributes: [.font: labelFont, .foregroundColor: NSColor.ds.labelSecondary])
        }

        /// The label's width (the hover button sits left of it).
        static func languageWidth(_ language: String) -> CGFloat {
            language.isEmpty ? 0 : languageLabel(language).size().width.rounded(.up)
        }

        private static func drawLanguage(_ language: String, cardMaxX: CGFloat, in context: CGContext) {
            let label = languageLabel(language)
            let size = label.size()
            draw(label, at: CGPoint(x: cardMaxX - CodeGeometry.languageInset - size.width, y: CodeGeometry.languageTop), in: context)
        }

        /// Line numbers right-aligned in the gutter, on the code line's baseline.
        private static func drawLineNumber(_ number: Int, fragment: DecorationFragment, info: CodeBlockInfo, in context: CGContext) {
            let text = NSAttributedString(string: String(number), attributes: [.font: numberFont, .foregroundColor: NSColor.ds.labelTertiary])
            let size = text.size()
            let line = fragment.firstLine
            let code = DSReaderTypography().font(.codeBlock)
            let baseline = line.minY + (info.lineHeight - (code.ascender - code.descender)) / 2 + code.ascender
            let x = fragment.column.minX - 10 - size.width
            // TextKit rounds the code baseline down to a whole point; the number follows it.
            draw(text, at: CGPoint(x: x, y: (baseline - numberFont.ascender).rounded() + 1), in: context)
        }

        /// Draws attributed text in the fragment's flipped context.
        private static func draw(_ text: NSAttributedString, at point: CGPoint, in context: CGContext) {
            NSGraphicsContext.saveGraphicsState()
            NSGraphicsContext.current = NSGraphicsContext(cgContext: context, flipped: true)
            text.draw(at: point)
            NSGraphicsContext.restoreGraphicsState()
        }
    }

    /// The 16pt edge fade of a code block that scrolls sideways (APP_DESIGN §5.3.2): bg.sunken fading out over the text
    /// at each edge where more code is hidden. Drawn after the text.
    public struct CodeScrollFade: FragmentDecoration {
        public let catalog: CodeBlockCatalog
        public static let width: CGFloat = 16

        public init(catalog: CodeBlockCatalog) {
            self.catalog = catalog
        }

        public var layer: DecorationLayer { .gutter }

        @MainActor public func applies(to fragment: DecorationFragment, overlays _: [RenderOverlay]) -> Bool {
            CodeBackgroundDecoration(catalog: catalog).scrollGeometry(for: fragment) != nil
        }

        @MainActor public func drawingBounds(for fragment: DecorationFragment) -> CGRect {
            fragment.frame
        }

        @MainActor public func draw(_ fragment: DecorationFragment, overlays _: [RenderOverlay], appearance _: DSAppearance, in context: CGContext) {
            guard let scroll = CodeBackgroundDecoration(catalog: catalog).scrollGeometry(for: fragment),
                  let info = fragment.blockID.flatMap({ catalog.info(for: $0) })
            else { return }
            let height = scroll.last ? fragment.frame.height - info.gap : fragment.frame.height
            let color = NSColor.ds.bgSunken.cgColor
            let clear = color.copy(alpha: 0) ?? color
            guard let gradient = CGGradient(colorsSpace: CGColorSpaceCreateDeviceRGB(), colors: [color, clear] as CFArray, locations: [0, 1]) else { return }
            context.saveGState()
            context.clip(to: CGRect(x: scroll.clip.minX, y: 0, width: scroll.clip.width, height: max(0, height)))
            if scroll.offset > 0 {
                context.drawLinearGradient(gradient, start: CGPoint(x: scroll.clip.minX, y: 0), end: CGPoint(x: scroll.clip.minX + Self.width, y: 0), options: [])
            }
            if scroll.offset < scroll.maxOffset {
                context.drawLinearGradient(gradient, start: CGPoint(x: scroll.clip.maxX, y: 0), end: CGPoint(x: scroll.clip.maxX - Self.width, y: 0), options: [])
            }
            context.restoreGState()
        }
    }
#endif

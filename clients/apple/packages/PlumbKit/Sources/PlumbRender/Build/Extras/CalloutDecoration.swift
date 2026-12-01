#if os(macOS)
    import AppKit
    import CoreGraphics
    import PlumbDesign

    /// Draws the card behind a callout (APP_DESIGN §5.3.2: background via the layout fragment, never a text
    /// attribute): the type's tint at 7% (12% in dark), radius 10, with a 3pt bar of the tint on its left edge. Every
    /// paragraph of a callout is its own fragment, so a fragment draws its slice: the first one rounds the top
    /// corners, the last one the bottom ones and stops before the block gap. Needs the catalog's host
    /// (ExtrasSupport.attach) to know which slice a fragment is; without one every fragment draws a square slice.
    public struct CalloutDecoration: FragmentDecoration {
        public static let cornerRadius: CGFloat = 10
        public static let lightOpacity: CGFloat = 0.07
        public static let darkOpacity: CGFloat = 0.12

        public let catalog: ExtrasCatalog

        public init(catalog: ExtrasCatalog) {
            self.catalog = catalog
        }

        public var layer: DecorationLayer { .background }

        @MainActor public func applies(to fragment: DecorationFragment, overlays _: [RenderOverlay]) -> Bool {
            fragment.blockID.flatMap { catalog.callout(for: $0) } != nil
        }

        /// A fragment's place in its callout.
        struct Slice: Equatable {
            var first: Bool
            var last: Bool
        }

        @MainActor func slice(for fragment: DecorationFragment, blockID: String) -> Slice {
            guard let block = catalog.hostSnapshot?.document?.block(id: blockID) else {
                return Slice(first: false, last: false)
            }
            return Slice(
                first: fragment.renderedRange.lowerBound <= block.renderedRange.lowerBound,
                last: fragment.renderedRange.upperBound >= block.renderedRange.upperBound
            )
        }

        @MainActor public func drawingBounds(for fragment: DecorationFragment) -> CGRect {
            fragment.column.union(fragment.frame.insetBy(dx: 0, dy: -1))
        }

        @MainActor public func draw(_ fragment: DecorationFragment, overlays _: [RenderOverlay], appearance: DSAppearance, in context: CGContext) {
            guard let blockID = fragment.blockID, let info = catalog.callout(for: blockID) else { return }
            let slice = slice(for: fragment, blockID: blockID)
            let maxY = slice.last ? fragment.frame.height - info.gap : fragment.frame.height
            let card = CGRect(x: fragment.column.minX, y: 0, width: fragment.column.width, height: max(0, maxY))
            let tint = info.style.tint.color
            context.saveGState()
            context.addPath(Self.cardPath(card, topRounded: slice.first, bottomRounded: slice.last))
            context.clip()
            context.setFillColor(Self.background(of: tint).cgColor)
            context.fill(card)
            context.setFillColor(tint.cgColor)
            context.fill(CGRect(x: card.minX, y: card.minY, width: CalloutExtension.barWidth, height: card.height))
            context.restoreGState()
            if appearance.increaseContrast {
                // Increase Contrast: a 1 pt strong separator round the card, so its edge does not rest on a tint (ENG-13).
                context.saveGState()
                context.addPath(Self.cardPath(card.insetBy(dx: 0.5, dy: 0.5), topRounded: slice.first, bottomRounded: slice.last))
                context.setStrokeColor(DSPlatformColor.ds.separatorStrong.cgColor)
                context.setLineWidth(1)
                context.strokePath()
                context.restoreGState()
            }
        }

        /// The tint at 7% in a light appearance and 12% in a dark one, resolved when it is drawn.
        static func background(of tint: NSColor) -> NSColor {
            NSColor(name: nil) { appearance in
                let dark = appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
                return tint.withAlphaComponent(dark ? darkOpacity : lightOpacity)
            }
        }

        /// The card as a path: square corners where it continues into the next slice.
        static func cardPath(_ rect: CGRect, topRounded: Bool, bottomRounded: Bool) -> CGPath {
            let radius = min(cornerRadius, rect.height / 2)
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
    }
#endif

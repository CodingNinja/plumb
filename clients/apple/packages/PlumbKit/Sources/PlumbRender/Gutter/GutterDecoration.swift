#if os(macOS)
    import AppKit
    import PlumbDesign

    /// The reader's gutter as a FragmentDecoration (APP_DESIGN §10.3: gutter badges via the custom
    /// NSTextLayoutFragment). It draws in the gutter layer, after the text: claim and finding markers in the 28pt
    /// gutter and, with the Claims lens on, the lens underlines under the text. The state it draws from (filters,
    /// focus, fades, the image cache) is its ReaderGutter's; get one from `ReaderGutter.decoration`.
    public struct GutterDecoration: FragmentDecoration {
        public let gutter: ReaderGutter

        public init(gutter: ReaderGutter) {
            self.gutter = gutter
        }

        public var layer: DecorationLayer { .gutter }

        @MainActor public func applies(to _: DecorationFragment, overlays: [RenderOverlay]) -> Bool {
            overlays.contains { GutterMarkerKind($0) != nil }
        }

        /// The gutter, the text column (lens underlines sit 3pt below the last baseline) and room below the fragment
        /// for a "+n" that hangs under its marker row, plus the focus ring's outset.
        @MainActor public func drawingBounds(for fragment: DecorationFragment) -> CGRect {
            let left = fragment.gutter.minX - ReaderGutter.focusRingOutset
            return CGRect(
                x: left,
                y: fragment.frame.minY,
                width: fragment.column.maxX - left,
                height: fragment.frame.height + ReaderGutter.overhangBelow
            )
        }

        @MainActor public func draw(_ fragment: DecorationFragment, overlays: [RenderOverlay], appearance: DSAppearance, in context: CGContext) {
            gutter.draw(fragment, overlays: overlays, appearance: appearance, in: context)
        }
    }

    /// Takes clicks on gutter pins (and only there: everywhere else hit-testing falls through to the text view, so
    /// selection, links and attachments behave as before). It covers the text view and draws nothing.
    final class GutterHitView: NSView {
        weak var gutter: ReaderGutter?

        init(gutter: ReaderGutter, frame: CGRect) {
            self.gutter = gutter
            super.init(frame: frame)
            autoresizingMask = [.width, .height]
        }

        /// Made in code by ReaderGutter.
        required init?(coder _: NSCoder) {
            nil
        }

        override var isFlipped: Bool { true }

        override func hitTest(_ point: NSPoint) -> NSView? {
            guard let superview, let gutter else {
                return nil
            }
            return gutter.pin(at: superview.convert(point, to: self)) == nil ? nil : self
        }

        override func acceptsFirstMouse(for _: NSEvent?) -> Bool {
            true
        }

        override func mouseDown(with event: NSEvent) {
            guard let gutter, let hit = gutter.pin(at: convert(event.locationInWindow, from: nil)) else {
                super.mouseDown(with: event)
                return
            }
            gutter.activate(hit)
        }

        override func resetCursorRects() {
            gutter?.addCursorRects(to: self)
        }
    }
#endif

#if os(macOS)
    import AppKit
    import PlumbDesign

    /// The block a pin belongs to (§4.5.9). The claim card is a popover pointing at the pin (`ReaderTextView.showPopover`),
    /// not a card inserted into the text.
    public struct GutterBlockRange: Sendable, Hashable {
        public var blockID: String
        /// UTF-8 byte offsets into the raw file.
        public var sourceRange: Range<Int>
        /// UTF-16 offsets into the installed text.
        public var renderedRange: Range<Int>

        public init(blockID: String, sourceRange: Range<Int>, renderedRange: Range<Int>) {
            self.blockID = blockID
            self.sourceRange = sourceRange
            self.renderedRange = renderedRange
        }
    }

    /// A pin under a point: the overlay it stands for (for "+n", the first one it hides), its block, and its rect in
    /// the text view's coordinates.
    public struct GutterPinHit: Sendable, Hashable {
        public var overlay: RenderOverlay
        public var block: GutterBlockRange
        public var rect: CGRect
        public var isMore: Bool
    }

    /// The reader's margin (APP_DESIGN §4.5.9, §5.7.6): claim and finding pins at paragraph level in the 28pt gutter,
    /// the Claims lens, pin hit-testing and next/previous pin navigation, over one ReaderTextView.
    ///
    /// The gutter owns the view's overlays: the session hands them to `show(_:)` (the reader's own action: first
    /// install, a toggle) or `stage(_:)` (background updates). A staged change to a pin whose paragraph is on screen
    /// waits for the next scroll stop (`applyStagedChanges()`, from the view's `onScrollStop`); one whose paragraph is
    /// off screen applies at once and fades in over 0.15 s, without a fade under Reduce Motion (§5.9). Overlays without
    /// pins (search hits, diff highlights) always apply at once.
    @MainActor
    public final class ReaderGutter {
        public private(set) weak var reader: ReaderTextView?

        /// A pin was clicked (or activated from the keyboard): its claim popover opens, pointing at the pin.
        public var onPinActivated: (@MainActor (RenderOverlay, GutterBlockRange) -> Void)?
        /// Called after the view shows a new set of overlays (the pins to step through changed).
        public var onShownChanged: (@MainActor () -> Void)?

        /// AI off hides hypothesis pins and their lens marks only (§4.5.24). A setting change applies at once.
        public var aiEnabled = true {
            didSet {
                if aiEnabled != oldValue {
                    show(target)
                }
            }
        }

        /// The Claims lens (⇧⌘K): claim spans get underlines and tints as rendering attributes. Toggling swaps the
        /// view's overlay style and never touches the installed text.
        public var isClaimsLensOn = false {
            didSet {
                if isClaimsLensOn != oldValue {
                    applyStyle()
                }
            }
        }

        /// The pin keyboard navigation is on (drawn with a focus ring).
        public private(set) var focusedPinID: String?
        /// The latest overlays from the session, and the ones the view shows (they differ while changes are staged).
        public private(set) var target: [RenderOverlay] = []
        public private(set) var shown: [RenderOverlay] = []
        public private(set) var hasStagedChanges = false

        /// §5.9: new gutter markers fade in over 0.15 s.
        static let fadeDuration: Duration = .milliseconds(150)
        static let frameInterval: Duration = .milliseconds(16)
        /// A Plumb rendering attribute that draws nothing: changing it repaints exactly the fragments it covers (the
        /// same mechanism as the view's overlay marker, decisions/m6b-05-overlay-redraw.md).
        static let repaintKey = NSAttributedString.Key("plumb.gutter.repaint")
        static let focusRingOutset: CGFloat = DS.Space.xxs
        static let focusRingWidth: CGFloat = DS.Stroke.increasedWidth
        /// How far below its fragment a "+n" may hang.
        static let overhangBelow: CGFloat = DS.Space.xl

        private var baseStyle: any ReaderOverlayStyling = ReaderOverlayStyle.standard
        private var fades: [String: ContinuousClock.Instant] = [:]
        private var fadingBlocks: Set<String> = []
        private var frameTask: Task<Void, Never>?
        private var repaintGeneration = 0
        private var images: [ImageKey: NSImage] = [:]
        private(set) var hitView: GutterHitView?
        private var raiseScheduled = false
        /// The time source of fades. Tests pin or advance it, so no assertion depends on how fast the machine runs.
        var now: () -> ContinuousClock.Instant = { .now }
        /// How many fragments the gutter has drawn, and the blocks of the last repaint (tests read them).
        private(set) var drawCount = 0
        private(set) var lastRepaint: Set<String> = []
        /// The scheduled fade frame, if any (tests await it).
        var pendingFadeFrame: Task<Void, Never>? { frameTask }

        public init() {}

        /// The decoration to install in the view's extensions (`attach(to:)` installs it if it is missing).
        public var decoration: GutterDecoration { GutterDecoration(gutter: self) }

        /// Drives `reader`: installs the decoration and the hit view, and takes the view's current overlay style as
        /// the base the lens draws over.
        public func attach(to reader: ReaderTextView) {
            self.reader = reader
            let current = reader.overlayStyle
            baseStyle = (current as? ClaimsLensStyle)?.base ?? current
            if !reader.extensions.decorations.contains(where: { ($0 as? GutterDecoration)?.gutter === self }) {
                var extensions = reader.extensions
                extensions.install(decoration)
                reader.extensions = extensions
            }
            if hitView == nil {
                let view = GutterHitView(gutter: self, frame: reader.nsTextView.bounds)
                reader.nsTextView.addSubview(view, positioned: .above, relativeTo: nil)
                hitView = view
            }
            reader.onReturnKey = { [weak self] in self?.activateFocusedPin() ?? false }
            applyStyle()
        }

        // MARK: Overlays

        /// Shows `overlays` now (the reader's own action, or a new page). Clears staged changes and fades.
        public func show(_ overlays: [RenderOverlay]) {
            target = overlays
            hasStagedChanges = false
            fades = [:]
            apply(admitted(overlays))
        }

        /// A background update: pins whose paragraph is on screen keep their current state until
        /// `applyStagedChanges()`; the rest apply now, new or changed ones fading in.
        public func stage(_ overlays: [RenderOverlay]) {
            target = overlays
            let wanted = admitted(overlays)
            let visible = visibleRenderedRange()
            let current = Dictionary(shown.filter(Self.isPinned).map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
            let next = Dictionary(wanted.filter(Self.isPinned).map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
            let reduceMotion = reader?.dsAppearance.reduceMotion ?? false
            let stagedAt = now()
            var held: [String: RenderOverlay?] = [:]
            for id in Set(current.keys).union(next.keys) where current[id] != next[id] {
                let onScreen = [current[id], next[id]].contains { overlay in overlay.map { isOnScreen($0, visible: visible) } ?? false }
                if onScreen {
                    held[id] = .some(current[id])
                } else if let incoming = next[id], current[id].map({ $0.state != incoming.state }) ?? true, !reduceMotion {
                    fades[id] = stagedAt
                }
            }
            var result: [RenderOverlay] = []
            for overlay in wanted {
                if Self.isPinned(overlay), let kept = held[overlay.id] {
                    if let kept {
                        result.append(kept)
                    }
                } else {
                    result.append(overlay)
                }
            }
            // Pins on screen that the update removes stay until the scroll stop.
            for overlay in shown where Self.isPinned(overlay) && next[overlay.id] == nil && held[overlay.id] != nil {
                result.append(overlay)
            }
            hasStagedChanges = !held.isEmpty
            apply(result)
        }

        /// Applies what `stage(_:)` held back (call it from the view's `onScrollStop`). On-screen pins appear without a
        /// fade, at the moment the reader stopped scrolling.
        public func applyStagedChanges() {
            guard hasStagedChanges else {
                return
            }
            hasStagedChanges = false
            apply(admitted(target))
        }

        private func admitted(_ overlays: [RenderOverlay]) -> [RenderOverlay] {
            let filter = GutterAIFilter(aiEnabled: aiEnabled)
            return overlays.filter(filter.admits)
        }

        private func apply(_ overlays: [RenderOverlay]) {
            shown = overlays
            if let focusedPinID, !overlays.contains(where: { $0.id == focusedPinID && Self.isPinned($0) }) {
                self.focusedPinID = nil
            }
            reader?.setOverlays(overlays)
            if let hitView {
                hitView.window?.invalidateCursorRects(for: hitView)
            }
            onShownChanged?()
        }

        private func applyStyle() {
            reader?.overlayStyle = isClaimsLensOn ? ClaimsLensStyle(base: baseStyle) : baseStyle
        }

        /// Overlays that draw a pin, so their changes are staged.
        static func isPinned(_ overlay: RenderOverlay) -> Bool {
            GutterMarkerKind(overlay) != nil
        }

        // MARK: Geometry

        /// The installed (UTF-16) range TextKit has laid out for the visible rect, nil before the first layout.
        func visibleRenderedRange() -> Range<Int>? {
            guard let reader, reader.window != nil, let viewport = reader.textLayoutManager.textViewportLayoutController.viewportRange else {
                return nil
            }
            let lower = offset(of: viewport.location), upper = offset(of: viewport.endLocation)
            return lower ..< max(lower, upper)
        }

        private func isOnScreen(_ overlay: RenderOverlay, visible: Range<Int>?) -> Bool {
            guard let visible, let range = renderedRange(of: overlay) else {
                return false
            }
            return range.overlaps(visible) || (range.isEmpty && visible.contains(range.lowerBound))
        }

        /// An overlay's installed range, or its block's when its span has no installed text.
        func renderedRange(of overlay: RenderOverlay) -> Range<Int>? {
            guard let document = reader?.document else {
                return nil
            }
            return document.sourceMap.renderedRange(forSource: overlay.sourceRange) ?? document.block(for: overlay)?.renderedRange
        }

        func blockRange(of overlay: RenderOverlay) -> GutterBlockRange? {
            guard let reader, let document = reader.document else {
                return nil
            }
            guard let block = document.block(for: overlay) ?? renderedRange(of: overlay).flatMap({ reader.block(containing: $0.lowerBound, in: document) }) else {
                return nil
            }
            return GutterBlockRange(
                blockID: block.id,
                sourceRange: Int(block.sourceRange.startOffset) ..< Int(block.sourceRange.endOffset),
                renderedRange: block.renderedRange
            )
        }

        private func offset(of location: any NSTextLocation) -> Int {
            guard let content = reader?.textContentStorage else {
                return 0
            }
            return content.offset(from: content.documentRange.location, to: location)
        }

        private func layoutFragment(at renderedOffset: Int) -> ReaderLayoutFragment? {
            guard let reader, let range = reader.textRange(renderedOffset ..< renderedOffset) else {
                return nil
            }
            return reader.textLayoutManager.textLayoutFragment(for: range.location) as? ReaderLayoutFragment
        }

        /// The pins of one layout fragment, in its own coordinates.
        func groups(in layoutFragment: NSTextLayoutFragment, fragment: DecorationFragment, overlays: [RenderOverlay]) -> [GutterGroup] {
            guard let reader, let blockID = fragment.blockID else {
                return []
            }
            let placed = reader.surface.snapshot.overlaysByBlock[blockID] ?? []
            let range = fragment.renderedRange
            var items: [GutterItem] = []
            for overlay in overlays {
                guard let kind = GutterMarkerKind(overlay) else {
                    continue
                }
                var start = 0
                if let rendered = placed.first(where: { $0.overlay.id == overlay.id })?.renderedRange {
                    start = rendered.lowerBound - range.lowerBound
                    // A pin draws once, in the fragment its span starts in.
                    guard start >= 0, start < max(1, range.count) else {
                        continue
                    }
                }
                items.append(GutterItem(overlay: overlay, kind: kind, start: start))
            }
            guard !items.isEmpty else {
                return []
            }
            let lines = layoutFragment.textLineFragments.map(Self.gutterLine)
            let text = (layoutFragment.textElement as? NSTextParagraph)?.attributedString.string ?? ""
            let moreFont = moreFont()
            return GutterLayout.groups(
                items: items,
                sentenceStarts: GutterLayout.sentenceStarts(in: text),
                lines: lines,
                gutter: fragment.gutter,
                moreSize: { Self.moreText($0, font: moreFont).size() }
            )
        }

        private static func gutterLine(_ line: NSTextLineFragment) -> GutterLine {
            let bounds = line.typographicBounds
            let characters = line.characterRange
            let baseline = bounds.minY + line.glyphOrigin.y
            var midY = bounds.midY
            if characters.length > 0, characters.location < line.attributedString.length,
               let font = line.attributedString.attribute(.font, at: characters.location, effectiveRange: nil) as? NSFont {
                let attachment = line.attributedString.attribute(.attachment, at: characters.location, effectiveRange: nil) as? ReaderTextAttachment
                midY = GutterLayout.markerMidY(
                    top: bounds.minY, baseline: baseline, capHeight: font.capHeight, isBlockAttachment: attachment?.descriptor.placement == .block
                )
            }
            return GutterLine(characterRange: characters.location ..< characters.location + characters.length, bounds: bounds, markerMidY: midY)
        }

        private func moreFont() -> NSFont {
            DSReaderTypography(baseSize: reader?.context.baseSize ?? DSReaderTypography.defaultBaseSize).font(.footnoteMarker)
        }

        /// "+n", with the number formatted for the locale.
        static func moreText(_ count: Int, font: NSFont) -> NSAttributedString {
            NSAttributedString(
                string: count.formatted(.number.sign(strategy: .always())),
                attributes: [.font: font, .foregroundColor: DSPlatformColor.ds.labelTertiary]
            )
        }

        // MARK: Drawing

        /// Views added after `attach(to:)` (block attachments, evidence accessories) land above the hit view and
        /// would cover pins that sit under their overhang. A draw is the moment they exist, so the hit view is raised
        /// right after it, never during it.
        func keepHitViewFrontmost() {
            guard let hitView, let superview = hitView.superview, superview.subviews.last !== hitView, !raiseScheduled else {
                return
            }
            raiseScheduled = true
            DispatchQueue.main.async { [weak self] in
                MainActor.assumeIsolated { self?.raiseHitView() }
            }
        }

        /// Puts the hit view above every sibling.
        func raiseHitView() {
            raiseScheduled = false
            guard let hitView, let superview = hitView.superview, superview.subviews.last !== hitView else {
                return
            }
            superview.addSubview(hitView, positioned: .above, relativeTo: nil)
        }

        func draw(_ fragment: DecorationFragment, overlays: [RenderOverlay], appearance: DSAppearance, in context: CGContext) {
            drawCount += 1
            keepHitViewFrontmost()
            guard let reader, let layoutFragment = layoutFragment(at: fragment.renderedRange.lowerBound) else {
                return
            }
            let viewAppearance = reader.nsTextView.effectiveAppearance
            let graphics = NSGraphicsContext(cgContext: context, flipped: true)
            NSGraphicsContext.saveGraphicsState()
            NSGraphicsContext.current = graphics
            defer { NSGraphicsContext.restoreGraphicsState() }
            viewAppearance.performAsCurrentDrawingAppearance {
                if isClaimsLensOn {
                    drawLensUnderlines(layoutFragment, fragment: fragment, in: context)
                }
                let font = moreFont()
                for group in groups(in: layoutFragment, fragment: fragment, overlays: overlays) {
                    drawGroup(group, blockID: fragment.blockID, font: font, appearance: viewAppearance, increaseContrast: appearance.increaseContrast, in: context)
                }
            }
        }

        private func drawGroup(_ group: GutterGroup, blockID: String?, font: NSFont, appearance: NSAppearance, increaseContrast: Bool, in context: CGContext) {
            for (item, rect) in zip(group.shownItems, group.markerRects) {
                let alpha = fadeAlpha(item.overlay.id, blockID: blockID)
                image(item.kind, appearance: appearance, increaseContrast: increaseContrast)
                    .draw(in: rect, from: .zero, operation: .sourceOver, fraction: alpha, respectFlipped: true, hints: nil)
                if item.overlay.id == focusedPinID {
                    drawFocusRing(around: rect, in: context)
                }
            }
            if let more = group.moreRect {
                let alpha = group.hiddenItems.map { fadeAlpha($0.overlay.id, blockID: blockID) }.max() ?? 1
                context.saveGState()
                context.setAlpha(alpha)
                Self.moreText(group.hiddenCount, font: font).draw(at: more.origin)
                context.restoreGState()
                if group.hiddenItems.contains(where: { $0.overlay.id == focusedPinID }) {
                    drawFocusRing(around: more, in: context)
                }
            }
        }

        private func drawFocusRing(around rect: CGRect, in context: CGContext) {
            let ring = rect.insetBy(dx: -Self.focusRingOutset, dy: -Self.focusRingOutset)
            context.saveGState()
            // The system's keyboard focus colour, as every focus ring on the Mac (audit ENG-23); it follows the
            // user's accent and Increase Contrast.
            context.setStrokeColor(NSColor.keyboardFocusIndicatorColor.withAlphaComponent(1).cgColor)
            context.setLineWidth(Self.focusRingWidth)
            context.addPath(CGPath(roundedRect: ring, cornerWidth: DS.Radius.xs / 2, cornerHeight: DS.Radius.xs / 2, transform: nil))
            context.strokePath()
            context.restoreGState()
        }

        /// The lens underlines in this fragment, read from the `ClaimsLensStyle.underlineKey` rendering attribute:
        /// 3pt below the baseline, 1.5pt thick, dashed for unsupported and AI-extracted claims.
        private func drawLensUnderlines(_ layoutFragment: NSTextLayoutFragment, fragment: DecorationFragment, in context: CGContext) {
            guard let reader, let start = reader.textRange(fragment.renderedRange.lowerBound ..< fragment.renderedRange.lowerBound) else {
                return
            }
            let range = fragment.renderedRange
            var runs: [(range: Range<Int>, state: DSClaimState)] = []
            reader.textLayoutManager.enumerateRenderingAttributes(from: start.location, reverse: false) { _, attributes, textRange in
                let lower = offset(of: textRange.location), upper = offset(of: textRange.endLocation)
                guard lower < range.upperBound else {
                    return false
                }
                let clippedLower = max(lower, range.lowerBound), clippedUpper = min(upper, range.upperBound)
                if clippedLower < clippedUpper, let raw = attributes[ClaimsLensStyle.underlineKey] as? String, let state = DSClaimState(rawValue: raw) {
                    runs.append((clippedLower - range.lowerBound ..< clippedUpper - range.lowerBound, state))
                }
                return true
            }
            guard !runs.isEmpty else {
                return
            }
            context.saveGState()
            defer { context.restoreGState() }
            context.setLineWidth(ClaimsLensStyle.underlineThickness)
            for run in runs {
                context.setStrokeColor(ClaimsLensStyle.color(run.state).cgColor)
                context.setLineDash(phase: 0, lengths: ClaimsLensStyle.isDashed(run.state) ? ClaimsLensStyle.dashPattern : [])
                for line in layoutFragment.textLineFragments {
                    let characters = line.characterRange.location ..< line.characterRange.location + line.characterRange.length
                    let spanLower = max(run.range.lowerBound, characters.lowerBound), spanUpper = min(run.range.upperBound, characters.upperBound)
                    guard spanLower < spanUpper else {
                        continue
                    }
                    let span = spanLower ..< spanUpper
                    let bounds = line.typographicBounds
                    let minX = bounds.minX + line.locationForCharacter(at: span.lowerBound).x
                    let maxX = bounds.minX + line.locationForCharacter(at: span.upperBound).x
                    let y = bounds.minY + line.glyphOrigin.y + ClaimsLensStyle.underlineOffset + ClaimsLensStyle.underlineThickness / 2
                    context.move(to: CGPoint(x: minX, y: y))
                    context.addLine(to: CGPoint(x: max(minX, maxX), y: y))
                    context.strokePath()
                }
            }
        }

        private struct ImageKey: Hashable {
            var kind: GutterMarkerKind
            var appearance: NSAppearance.Name
            var increaseContrast: Bool
        }

        /// m6b-09's 8pt renderers, cached per state, appearance and contrast.
        private func image(_ kind: GutterMarkerKind, appearance: NSAppearance, increaseContrast: Bool) -> NSImage {
            let key = ImageKey(kind: kind, appearance: appearance.name, increaseContrast: increaseContrast)
            if let cached = images[key] {
                return cached
            }
            let made = switch kind {
            case let .claim(state): ClaimMarker.image(state, appearance: appearance, increaseContrast: increaseContrast)
            case let .finding(severity): FindingDot.image(severity, appearance: appearance, increaseContrast: increaseContrast)
            case .brokenReference: FindingDot.image(GutterMarkerKind.brokenReferenceSeverity, appearance: appearance, increaseContrast: increaseContrast)
            }
            images[key] = made
            return made
        }

        // MARK: Fades and repaints

        /// Whether a pin is in its fade-in.
        func isFading(_ id: String) -> Bool {
            fades[id].map { now() - $0 < Self.fadeDuration } ?? false
        }

        /// The marker's opacity in its fade-in; a fragment drawn mid-fade gets another frame.
        func fadeAlpha(_ id: String, blockID: String?) -> CGFloat {
            guard let started = fades[id] else {
                return 1
            }
            let elapsed = now() - started
            guard elapsed < Self.fadeDuration else {
                fades[id] = nil
                return 1
            }
            if let blockID {
                fadingBlocks.insert(blockID)
                scheduleFadeFrame()
            }
            return CGFloat(elapsed / Self.fadeDuration)
        }

        private func scheduleFadeFrame() {
            guard frameTask == nil else {
                return
            }
            frameTask = Task { @MainActor [weak self] in
                try? await Task.sleep(for: Self.frameInterval)
                self?.fadeFrame()
            }
        }

        private func fadeFrame() {
            frameTask = nil
            let blocks = fadingBlocks
            fadingBlocks = []
            repaint(blocks: blocks)
        }

        /// Repaints the fragments of these blocks (focus and fade changes) without touching layout or the text.
        func repaint(blocks: Set<String>) {
            guard let reader, let document = reader.document, !blocks.isEmpty else {
                return
            }
            repaintGeneration += 1
            lastRepaint = blocks
            for id in blocks {
                guard let block = document.block(id: id), let range = reader.textRange(block.renderedRange) else {
                    continue
                }
                reader.textLayoutManager.addRenderingAttribute(Self.repaintKey, value: repaintGeneration, for: range)
            }
        }

        // MARK: Hit-testing

        /// The pin at a point in the text view's coordinates. A marker answers anywhere in its slot of the row, within
        /// the 20pt hit height; "+n" answers for the first marker it hides.
        public func pin(at point: CGPoint) -> GutterPinHit? {
            guard let reader else {
                return nil
            }
            let origin = reader.nsTextView.textContainerOrigin
            let local = CGPoint(x: point.x - origin.x, y: point.y - origin.y)
            let layout = reader.columnLayout
            // A block attachment's pins stand further left, beside the block's own left edge (ReaderLayoutFragment.gutterShift).
            let farthestMinX = -layout.gutterWidth - Self.focusRingOutset - layout.wideOverhang
            guard local.x >= farthestMinX, local.x < 0 else {
                return nil
            }
            var seen = Set<ObjectIdentifier>()
            var best: (hit: GutterPinHit, distance: CGFloat)?
            for y in [local.y, local.y - Self.overhangBelow] {
                guard let fragment = reader.textLayoutManager.textLayoutFragment(for: CGPoint(x: 0, y: y)) as? ReaderLayoutFragment,
                      seen.insert(ObjectIdentifier(fragment)).inserted else {
                    continue
                }
                for candidate in pinRects(in: fragment) {
                    let rect = candidate.rect.offsetBy(dx: fragment.layoutFragmentFrame.minX, dy: fragment.layoutFragmentFrame.minY)
                    var band = rect.insetBy(dx: -GutterLayout.markerSpacing(gutterWidth: layout.gutterWidth) / 2, dy: -(DS.Metric.hitArea - rect.height) / 2)
                    if candidate.isOuter {
                        let gutterMinX = candidate.gutterMinX + fragment.layoutFragmentFrame.minX
                        band = CGRect(x: gutterMinX, y: band.minY, width: band.maxX - gutterMinX, height: band.height)
                    }
                    guard band.contains(local) else {
                        continue
                    }
                    let distance = hypot(local.x - rect.midX, local.y - rect.midY)
                    guard let block = blockRange(of: candidate.overlay), best.map({ distance < $0.distance }) ?? true else {
                        continue
                    }
                    best = (GutterPinHit(overlay: candidate.overlay, block: block, rect: rect.offsetBy(dx: origin.x, dy: origin.y), isMore: candidate.isMore), distance)
                }
            }
            return best?.hit
        }

        private struct PinRect {
            var overlay: RenderOverlay
            var rect: CGRect
            var isMore: Bool
            /// The leftmost marker of its row also answers left of itself, to the gutter's edge.
            var isOuter: Bool
            /// The fragment's gutter edge (with the focus ring's outset), in the fragment's coordinates.
            var gutterMinX: CGFloat
        }

        /// Every pin's rect in a fragment's own coordinates.
        private func pinRects(in fragment: ReaderLayoutFragment) -> [PinRect] {
            guard let reader else {
                return []
            }
            let info = fragment.info
            let state = reader.surface.snapshot
            let decoration = fragment.decorationFragment(info: info, layout: state.layout)
            let overlays = ReaderSurface.overlays(in: state, blockID: info.blockID, range: info.renderedRange, firstOfBlock: info.firstOfBlock)
            let gutterMinX = decoration.gutter.minX - Self.focusRingOutset
            return groups(in: fragment, fragment: decoration, overlays: overlays).flatMap { group in
                var rects = zip(group.shownItems, group.markerRects).enumerated().map { index, pair in
                    PinRect(overlay: pair.0.overlay, rect: pair.1, isMore: false, isOuter: index == 0, gutterMinX: gutterMinX)
                }
                if let more = group.moreRect, let first = group.hiddenItems.first {
                    rects.append(PinRect(overlay: first.overlay, rect: more, isMore: true, isOuter: true, gutterMinX: gutterMinX))
                }
                return rects
            }
        }

        /// Where the pin of `overlay` is, in the text view's coordinates: its own marker, or the "+n" that hides it. This is
        /// the rect a popover points its arrow at. Nil when the pin's paragraph is not laid out.
        public func pinRect(of overlay: RenderOverlay) -> CGRect? {
            guard let reader, let range = renderedRange(of: overlay), let fragment = layoutFragment(at: range.lowerBound) else {
                return nil
            }
            let info = fragment.info
            let state = reader.surface.snapshot
            let decoration = fragment.decorationFragment(info: info, layout: state.layout)
            let overlays = ReaderSurface.overlays(in: state, blockID: info.blockID, range: info.renderedRange, firstOfBlock: info.firstOfBlock)
            let origin = reader.nsTextView.textContainerOrigin
            let frame = fragment.layoutFragmentFrame
            for group in groups(in: fragment, fragment: decoration, overlays: overlays) {
                let rect: CGRect?
                if let index = group.shownItems.firstIndex(where: { $0.overlay.id == overlay.id }) {
                    rect = group.markerRects[index - group.shownItems.startIndex]
                } else if group.hiddenItems.contains(where: { $0.overlay.id == overlay.id }) {
                    rect = group.moreRect
                } else {
                    rect = nil
                }
                if let rect {
                    return rect.offsetBy(dx: frame.minX + origin.x, dy: frame.minY + origin.y)
                }
            }
            return nil
        }

        /// A click on a pin: it takes the focus and the evidence card unfolds.
        func activate(_ hit: GutterPinHit) {
            focus(hit.overlay, scroll: false)
            onPinActivated?(hit.overlay, hit.block)
        }

        /// Pointing-hand cursor rects over the pins TextKit has laid out.
        func addCursorRects(to view: NSView) {
            guard let reader, let viewport = reader.textLayoutManager.textViewportLayoutController.viewportRange else {
                return
            }
            let origin = reader.nsTextView.textContainerOrigin
            reader.textLayoutManager.enumerateTextLayoutFragments(from: viewport.location, options: [.ensuresLayout]) { fragment in
                guard fragment.rangeInElement.location.compare(viewport.endLocation) == .orderedAscending else {
                    return false
                }
                if let fragment = fragment as? ReaderLayoutFragment {
                    for pin in pinRects(in: fragment) {
                        let rect = pin.rect.offsetBy(dx: fragment.layoutFragmentFrame.minX + origin.x, dy: fragment.layoutFragmentFrame.minY + origin.y)
                        view.addCursorRect(view.convert(rect, from: reader.nsTextView), cursor: .pointingHand)
                    }
                }
                return true
            }
        }

        // MARK: Navigation

        /// Every pinned overlay the view shows, in source order (pins behind "+n" included).
        public var pinsInSourceOrder: [RenderOverlay] {
            var placed: [(overlay: RenderOverlay, start: Int, index: Int)] = []
            for (index, overlay) in shown.filter(Self.isPinned).enumerated() {
                if let range = renderedRange(of: overlay) {
                    placed.append((overlay, range.lowerBound, index))
                }
            }
            placed.sort { lhs, rhs in lhs.start == rhs.start ? lhs.index < rhs.index : lhs.start < rhs.start }
            return placed.map(\.overlay)
        }

        /// ⌘L: the next pin after the focused one (or after the top of the visible text), wrapping at the end. It
        /// scrolls into view and takes the focus; nil when there are no pins.
        @discardableResult
        public func nextPin() -> RenderOverlay? {
            step(forward: true)
        }

        /// ⇧⌘L: the previous pin, wrapping at the start.
        @discardableResult
        public func previousPin() -> RenderOverlay? {
            step(forward: false)
        }

        /// Return on a focused pin: the evidence card unfolds, as for a click.
        @discardableResult
        public func activateFocusedPin() -> Bool {
            guard let focusedPinID, let overlay = shown.first(where: { $0.id == focusedPinID }), let block = blockRange(of: overlay) else {
                return false
            }
            onPinActivated?(overlay, block)
            return true
        }

        private func step(forward: Bool) -> RenderOverlay? {
            let pins = pinsInSourceOrder
            guard !pins.isEmpty else {
                return nil
            }
            let index: Int
            if let focusedPinID, let current = pins.firstIndex(where: { $0.id == focusedPinID }) {
                index = (current + (forward ? 1 : pins.count - 1)) % pins.count
            } else {
                let top = topVisibleRenderedOffset()
                let starts = pins.map { renderedRange(of: $0)?.lowerBound ?? 0 }
                if forward {
                    index = starts.firstIndex { $0 >= top } ?? 0
                } else {
                    index = starts.lastIndex { $0 < top } ?? pins.count - 1
                }
            }
            let pin = pins[index]
            focus(pin, scroll: true)
            return pin
        }

        private func topVisibleRenderedOffset() -> Int {
            guard let reader, let document = reader.document else {
                return 0
            }
            return document.renderedOffset(forSourceOffset: reader.readingPosition) ?? 0
        }

        private func focus(_ overlay: RenderOverlay, scroll: Bool) {
            guard let reader else {
                return
            }
            let previous = focusedPinID.flatMap { id in shown.first { $0.id == id } }
            focusedPinID = overlay.id
            if scroll, let range = renderedRange(of: overlay) {
                reader.nsTextView.scrollRangeToVisible(NSRange(location: range.lowerBound, length: 0))
                reader.layoutViewport()
            }
            let blocks = [previous, overlay].compactMap { $0.flatMap(blockRange)?.blockID }
            repaint(blocks: Set(blocks))
            if let kind = GutterMarkerKind(overlay) {
                NSAccessibility.post(
                    element: reader.nsTextView,
                    notification: .announcementRequested,
                    userInfo: [.announcement: kind.spokenLabel(reason: overlay.label), .priority: NSAccessibilityPriorityLevel.high.rawValue]
                )
            }
        }
    }
#endif

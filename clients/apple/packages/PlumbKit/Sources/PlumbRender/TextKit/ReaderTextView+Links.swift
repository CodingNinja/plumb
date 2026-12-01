#if os(macOS)
    import AppKit
    import PlumbClient
    import PlumbDesign
    import SwiftUI

    /// A click (or a menu choice) on a link of the reader's text.
    public struct ReaderLinkClick: Sendable {
        public var link: LinkTarget
        public var action: ReaderLinkAction
        public var modifiers: NSEvent.ModifierFlags
        /// The link's rendered range, when the click came from the text: where the host anchors a notice about it.
        public var range: Range<Int>?
        /// The text of the paragraph the link is in (filled for a probable link: words in it name the folder meant).
        public var context: String?

        public init(link: LinkTarget, action: ReaderLinkAction, modifiers: NSEvent.ModifierFlags = [], range: Range<Int>? = nil) {
            self.link = link
            self.action = action
            self.modifiers = modifiers
            self.range = range
        }
    }

    /// Following links in the rendered text (APP_DESIGN 4.5.9, 10.5). The renderer stores links as `plumb.linkTarget` runs,
    /// not as NSTextView links, so the text view finds them itself: a click follows, a pointer over one is a pointing hand,
    /// a broken one says why, and the context menu offers Open Link and Copy Link.
    extension ReaderTextView {
        /// The id of the notice a click on a broken link shows.
        static let linkNoticeID = "link.notice"

        /// The link run under `point` (text view coordinates): the character at the point, or the one just before it when the
        /// pointer is in the right half of the last glyph, whose rect contains the point.
        func linkHit(atViewPoint point: NSPoint) -> PeekHit? {
            guard let document else { return nil }
            let index = textView.characterIndexForInsertion(at: point)
            for candidate in [index, index - 1] where candidate >= 0 {
                guard let rect = viewRect(of: NSRange(location: candidate, length: 1)), rect.insetBy(dx: -1, dy: -1).contains(point) else { continue }
                if let hit = PeekHit.at(renderedOffset: candidate, in: document) {
                    return hit
                }
            }
            return nil
        }

        func viewRect(of range: NSRange) -> NSRect? {
            guard let window else { return nil }
            let screen = textView.firstRect(forCharacterRange: range, actualRange: nil)
            guard screen != .zero else { return nil }
            return textView.convert(window.convertFromScreen(screen), from: nil)
        }

        /// What a click on `hit` does in the open document.
        func linkClick(for hit: PeekHit, modifiers: NSEvent.ModifierFlags = []) -> ReaderLinkClick {
            ReaderLinkClick(
                link: hit.target, action: ReaderLinkAction.resolve(hit.target, currentDocUID: document?.id.docUID), modifiers: modifiers,
                range: hit.range
            )
        }

        /// A click at `point`: follows the link under it. False when there is none (or it goes nowhere), so the click is
        /// an ordinary one.
        @discardableResult
        func activateLink(atViewPoint point: NSPoint, modifiers: NSEvent.ModifierFlags = []) -> Bool {
            guard let hit = linkHit(atViewPoint: point) else { return false }
            return activate(linkClick(for: hit, modifiers: modifiers), over: hit.range)
        }

        /// Carries out `click`: scrolls within the document, shows why a broken link does not open, or hands the rest to the host.
        @discardableResult
        func activate(_ click: ReaderLinkClick, over range: Range<Int>? = nil) -> Bool {
            switch click.action {
            case let .goToAnchor(slug):
                return scrollTo(anchor: slug)
            case let .goToBlock(blockID):
                guard let block = document?.block(id: blockID) else { return false }
                return scrollTo(renderedOffset: block.renderedRange.lowerBound)
            case let .unavailable(reason):
                var click = click
                if click.range == nil { click.range = range }
                if let onProbableLink, ReaderLinkProbable.suggestion(for: click.link) != nil {
                    click.context = paragraphText(around: click.range)
                    onProbableLink(click, .click)
                    return true
                }
                showLinkNotice(reason, over: click.range)
                return true
            case .none:
                return false
            case .openDocument, .openSource, .openExternal:
                var click = click
                if click.range == nil { click.range = range }
                guard let onLinkActivated else {
                    // Never a silent no-op: a reader with no host to open links says so at the link.
                    showLinkNotice(ReaderLinkText.string("link.noHost"), over: click.range)
                    return true
                }
                onLinkActivated(click)
                return true
            }
        }

        /// A sentence about a link in a small popover at it (it closes with a click elsewhere): why a broken link does not
        /// open, or what the host did with a file it could not show (opened it in the editor, could not find it).
        public func showLinkNotice(_ reason: String, over range: Range<Int>?) {
            guard let range else { return }
            showPopover(LinkNoticeView(text: reason), id: Self.linkNoticeID) { [weak self] in
                self?.viewRect(of: NSRange(location: range.lowerBound, length: range.count))
            }
        }

        /// A SwiftUI view in a popover at a link (it closes with a click elsewhere): the host's choices for a probable link.
        @discardableResult
        public func showLinkPopover(_ content: some View, id: String, over range: Range<Int>?) -> Bool {
            guard let range else { return false }
            return showPopover(content, id: id) { [weak self] in
                self?.viewRect(of: NSRange(location: range.lowerBound, length: range.count))
            }
        }

        /// The text of the block that holds `range`, at most 600 characters around it.
        func paragraphText(around range: Range<Int>?) -> String? {
            guard let range, let document, let storage = textContentStorage.textStorage,
                  let block = document.blocks.first(where: { $0.renderedRange.contains(range.lowerBound) })
            else { return nil }
            let whole = block.renderedRange.clamped(to: 0 ..< storage.length)
            guard !whole.isEmpty else { return nil }
            let lower = max(whole.lowerBound, range.lowerBound - 300)
            let upper = min(whole.upperBound, range.upperBound + 300)
            return (storage.string as NSString).substring(with: NSRange(location: lower, length: upper - lower))
        }

        // MARK: Pointer affordances

        /// The links in the visible text with the rectangle of each line they cover (text view coordinates).
        func linkSegments(in visible: NSRect) -> [(rect: NSRect, hit: PeekHit)] {
            guard let document, document.blocks.isEmpty == false else { return [] }
            // The text TextKit laid out for the viewport (a little more than the visible rect, never the whole document).
            guard let viewport = textLayoutManager.textViewportLayoutController.viewportRange else { return [] }
            let range = offset(of: viewport.location) ..< max(offset(of: viewport.endLocation), offset(of: viewport.location) + 1)
            let origin = textView.textContainerOrigin
            var result: [(NSRect, PeekHit)] = []
            _ = origin
            for hit in PeekHit.hits(in: document, overlapping: range) {
                for rect in segmentRects(of: hit.range) where rect.intersects(visible) {
                    result.append((rect, hit))
                }
            }
            return result
        }

        /// The rectangle of each line the rendered range covers (text view coordinates).
        func segmentRects(of range: Range<Int>) -> [NSRect] {
            guard let textRange = textRange(range) else { return [] }
            let origin = textView.textContainerOrigin
            var rects: [NSRect] = []
            textLayoutManager.enumerateTextSegments(in: textRange, type: .standard, options: []) { _, frame, _, _ in
                let rect = frame.offsetBy(dx: origin.x, dy: origin.y)
                if rect.width > 0 { rects.append(rect) }
                return true
            }
            return rects
        }

        /// The context menu items for a right click on a link: Open Link, Open Link in New Window (documents), Copy Link.
        func linkMenuItems(for event: NSEvent) -> [NSMenuItem] {
            let point = textView.convert(event.locationInWindow, from: nil)
            guard let hit = linkHit(atViewPoint: point) else { return [] }
            return linkMenuItems(for: hit)
        }

        func linkMenuItems(for hit: PeekHit) -> [NSMenuItem] {
            let click = linkClick(for: hit)
            guard click.action != .none else { return [] }
            var items: [NSMenuItem] = []
            let open = LinkMenuItem(ReaderLinkText.string("menu.openLink")) { [weak self] in
                self?.activate(click, over: hit.range)
            }
            open.isEnabled = click.action.navigates || click.action.unavailableReason != nil
            items.append(open)
            if click.action.canOpenInNewWindow {
                var tabClick = click
                tabClick.modifiers = .command
                items.append(LinkMenuItem(ReaderLinkText.string("menu.openLinkInNewTab")) { [weak self] in
                    self?.activate(tabClick, over: hit.range)
                })
                var windowClick = click
                windowClick.modifiers = .option
                items.append(LinkMenuItem(ReaderLinkText.string("menu.openLinkInNewWindow")) { [weak self] in
                    self?.activate(windowClick, over: hit.range)
                })
            }
            let copy = linkCopyText?(click) ?? click.action.copyText(for: click.link)
            let copyItem = LinkMenuItem(ReaderLinkText.string("menu.copyLink")) {
                guard let copy else { return }
                NSPasteboard.general.clearContents()
                NSPasteboard.general.setString(copy, forType: .string)
            }
            copyItem.isEnabled = copy != nil
            items.append(copyItem)
            return items
        }

        /// Rebuilds the tooltips of the links in view. Called from the text view's
        /// `resetCursorRects`, and by the reader after an install or a scroll stop.
        func resetLinkAffordances() {
            textView.removeAllToolTips()
            linkTips = []
            let visible = scrollView.contentView.bounds.intersection(textView.bounds)
            guard !visible.isEmpty else { return }
            for (rect, hit) in linkSegments(in: visible) {
                // A probable link explains itself in its popover, which a tooltip would cover.
                if onProbableLink != nil, ReaderLinkProbable.suggestion(for: hit.target) != nil { continue }
                let action = ReaderLinkAction.resolve(hit.target, currentDocUID: document?.id.docUID)
                let tip = action.unavailableReason ?? action.destinationHint(for: hit.target)
                if let tip, !tip.isEmpty {
                    linkTips.append(tip)
                    textView.addToolTip(rect, owner: textView, userData: UnsafeMutableRawPointer(bitPattern: linkTips.count))
                }
            }
        }

        // MARK: Pointer

        /// The cursor over `point` (text view coordinates): the pointing hand over a link that opens or explains itself, the
        /// text view's own I-beam everywhere else (the text is selectable).
        func cursor(atViewPoint point: NSPoint) -> NSCursor {
            guard let hit = linkHit(atViewPoint: point), isActionable(hit) else { return .iBeam }
            return .pointingHand
        }

        /// Sets the cursor for where the pointer is now, when it is over the text: after a scroll or a layout change moved a link
        /// under a pointer that did not move (no mouse event arrives then).
        func refreshPointerCursor() {
            guard let window, window.isKeyWindow else { return }
            let point = textView.convert(window.mouseLocationOutsideOfEventStream, from: nil)
            guard textView.visibleRect.contains(point) else { return }
            cursor(atViewPoint: point).set()
            updateHoveredLink(atViewPoint: point)
        }

        // MARK: Hover and keyboard focus

        /// Whether `hit` is a link the reader acts on (it opens, scrolls or says why it cannot).
        private func isActionable(_ hit: PeekHit) -> Bool {
            linkClick(for: hit).action != .none
        }

        /// The pointer moved to `point` (nil: it left the text): the link under it gets the hover tint.
        func updateHoveredLink(atViewPoint point: NSPoint?) {
            let hit = point.flatMap { linkHit(atViewPoint: $0) }.flatMap { isActionable($0) ? $0 : nil }
            guard hit?.range != hoveredLink?.range else { return }
            let previous = hoveredLink
            hoveredLink = hit
            scheduleProbableHover(for: hit)
            if let previous, let range = textRange(previous.range) {
                textLayoutManager.removeRenderingAttribute(.underlineStyle, for: range)
                textLayoutManager.removeRenderingAttribute(.underlineColor, for: range)
                restoreOverlayStyle(in: previous.range)
            }
            applyLinkHoverUnderline()
        }

        /// A pointer that rests on a probable link for as long as a tooltip takes shows its choices (the popover only; it
        /// never opens anything).
        private func scheduleProbableHover(for hit: PeekHit?) {
            probableHoverTask?.cancel()
            probableHoverTask = nil
            guard let hit, onProbableLink != nil, ReaderLinkProbable.suggestion(for: hit.target) != nil else { return }
            probableHoverTask = Task { @MainActor [weak self] in
                try? await Task.sleep(for: .milliseconds(900))
                guard !Task.isCancelled, let self, hoveredLink?.range == hit.range,
                      !isPopoverShown(id: ReaderLinkProbable.popoverID)
                else { return }
                var click = linkClick(for: hit)
                click.context = paragraphText(around: hit.range)
                onProbableLink?(click, .hover)
            }
        }

        /// Hover is shown the way Safari, Mail and Notes show it: the pointing hand, and the link's underline deepening from the
        /// faint reference grey to the link's own colour. It is a rendering attribute, so it sits on exactly the glyph runs, line
        /// by line, adds no background (a code span keeps its own fill) and never touches the text. (TextKit keeps the dotted or
        /// dashed pattern of the stored underline: it cannot be made solid from here without editing the text storage.)
        func applyLinkHoverUnderline() {
            guard let hit = hoveredLink, let range = textRange(hit.range), let storage = textContentStorage.textStorage,
                  hit.range.lowerBound < storage.length
            else { return }
            let color = storage.attribute(.foregroundColor, at: hit.range.lowerBound, effectiveRange: nil) as? NSColor ?? .labelColor
            let broken = hit.target.livingReference == .broken
            let style: NSUnderlineStyle = broken ? .thick : .single
            textLayoutManager.addRenderingAttribute(.underlineStyle, value: style.rawValue, for: range)
            textLayoutManager.addRenderingAttribute(.underlineColor, value: color, for: range)
        }

        private func invalidate(_ hit: PeekHit?) {
            guard let hit else { return }
            for run in linkGlyphRuns(of: hit.range) {
                textView.setNeedsDisplay(run.rect.insetBy(dx: -6, dy: -6))
            }
        }

        /// Tab and Shift-Tab step through the links of the document, as Safari does with "Press Tab to highlight each item".
        /// The step past the last (or before the first) link is not taken: the key then moves on to the next control.
        /// Starts from the link the keyboard is on, else from the top of the visible text.
        @discardableResult
        func moveLinkFocus(forward: Bool) -> Bool {
            guard let document else { return false }
            let all = PeekHit.hits(in: document, overlapping: 0 ..< max(1, installedLength)).filter(isActionable)
            let target: PeekHit?
            if let current = focusedLink {
                target = forward ? all.first { $0.range.lowerBound > current.range.lowerBound } : all.last { $0.range.lowerBound < current.range.lowerBound }
            } else {
                let top = visibleTopOffset
                target = forward ? all.first { $0.range.upperBound > top } : all.last { $0.range.lowerBound < top }
            }
            guard let target else {
                setFocusedLink(nil)
                return false
            }
            setFocusedLink(target)
            if let rect = segmentRects(of: target.range).first {
                textView.scrollToVisible(rect.insetBy(dx: 0, dy: -DS.Space.xxl))
            }
            return true
        }

        /// The installed offset at the top of the visible text.
        private var visibleTopOffset: Int {
            guard let viewport = textLayoutManager.textViewportLayoutController.viewportRange else { return 0 }
            return offset(of: viewport.location)
        }

        func setFocusedLink(_ hit: PeekHit?) {
            guard hit?.range != focusedLink?.range else { return }
            invalidate(focusedLink)
            focusedLink = hit
            invalidate(hit)
        }

        /// Return on the link the keyboard is on follows it (Command opens a tab, Option a window). False with no focused link.
        @discardableResult
        func activateFocusedLink(modifiers: NSEvent.ModifierFlags = []) -> Bool {
            guard let hit = focusedLink else { return false }
            return activate(linkClick(for: hit, modifiers: modifiers), over: hit.range)
        }

        /// One line of a link's text, as the glyphs sit on it (not the taller line fragment): where to draw its focus ring.
        struct LinkGlyphRun: Equatable {
            /// Tight to the glyphs of this line: from the font's ascender to its descender around the baseline.
            var rect: NSRect
            /// The baseline, in text view coordinates.
            var baseline: CGFloat
        }

        /// The runs of the rendered range, one per line it covers (a link that wraps has two or more).
        func linkGlyphRuns(of range: Range<Int>) -> [LinkGlyphRun] {
            guard let textRange = textRange(range), let storage = textContentStorage.textStorage else { return [] }
            let origin = textView.textContainerOrigin
            var runs: [LinkGlyphRun] = []
            textLayoutManager.enumerateTextSegments(in: textRange, type: .standard, options: [.rangeNotRequired]) { segment, frame, baselinePosition, _ in
                guard frame.width > 0 else { return true }
                let start = segment.map { offset(of: $0.location) } ?? range.lowerBound
                let probe = min(max(start, range.lowerBound), max(0, storage.length - 1))
                let font = storage.attribute(.font, at: probe, effectiveRange: nil) as? NSFont ?? NSFont.systemFont(ofSize: NSFont.systemFontSize)
                let baseline = frame.minY + origin.y + baselinePosition
                runs.append(LinkGlyphRun(
                    rect: NSRect(x: frame.minX + origin.x, y: baseline - font.ascender, width: frame.width, height: font.ascender - font.descender),
                    baseline: baseline
                ))
                return true
            }
            return runs
        }

        /// Draws the keyboard focus ring over the text (called after the text view has drawn): one rounded outline per line
        /// of the link, tight to the glyphs, like Safari's. (Hover has no drawing of its own: see `applyLinkHoverUnderline`.)
        func drawLinkHighlights(in dirty: NSRect) {
            if let hit = focusedLink {
                for run in linkGlyphRuns(of: hit.range) where run.rect.insetBy(dx: -4, dy: -4).intersects(dirty) {
                    let path = NSBezierPath(roundedRect: run.rect.insetBy(dx: -2, dy: -1), xRadius: 3, yRadius: 3)
                    NSColor.keyboardFocusIndicatorColor.setStroke()
                    path.lineWidth = dsAppearance.increaseContrast ? 3 : 2
                    path.stroke()
                }
            }
        }

        /// Asks AppKit to call `resetCursorRects` again (after an install or when scrolling stops).
        func invalidateLinkAffordances() {
            window?.invalidateCursorRects(for: textView)
        }
    }

    /// A menu item that runs a closure.
    final class LinkMenuItem: NSMenuItem {
        private let handler: () -> Void

        init(_ title: String, handler: @escaping () -> Void) {
            self.handler = handler
            super.init(title: title, action: #selector(run), keyEquivalent: "")
            target = self
        }

        @available(*, unavailable)
        required init(coder _: NSCoder) {
            fatalError("built in code")
        }

        @objc private func run() {
            handler()
        }
    }

    /// The one sentence a broken link's notice shows.
    private struct LinkNoticeView: View {
        let text: String

        var body: some View {
            Text(verbatim: text)
                .font(.callout)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: 280, alignment: .leading)
                .padding(DS.Space.m)
        }
    }
#endif

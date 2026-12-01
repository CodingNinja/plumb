#if os(macOS)
    import AppKit
    import PlumbDesign

    /// Marking the span a finding points at (decisions/lead-71-evidence-highlight.md): the native find indicator on
    /// just that span (Mail and Safari's "found it" bubble) and, under it, a soft tint kept as a rendering attribute
    /// on the layout manager, so the content is never touched. The tint stays until the user selects something or
    /// scrolls the span out of view. With Reduce Motion there is no indicator, only the tint.
    extension ReaderTextView {
        /// Tint strength of the evidence span: softer than a search hit (0.22), which can overlap it.
        static let evidenceTintAlpha: CGFloat = 0.18
        /// Space kept above a span taller than the window when it cannot be centred.
        private static let evidenceTopMargin: CGFloat = DS.Space.xl

        /// The installed (UTF-16) range now tinted, if any.
        public var evidenceTintedRange: Range<Int>? { evidenceRange }

        /// Scrolls the span to the middle of the window, tints it and shows the find indicator. False when the view
        /// does not hold the span yet (its pages are still arriving): ask again after the next install.
        @discardableResult
        public func showEvidence(_ focus: EvidenceFocus) -> Bool {
            guard focus.phase == .show, let document, let rendered = focus.renderedRange(in: document),
                  rendered.upperBound <= installedLength, let range = textRange(rendered)
            else {
                return false
            }
            clearEvidence()
            evidenceRange = rendered
            textLayoutManager.addRenderingAttribute(.backgroundColor, value: Self.evidenceTint, for: range)
            guard scrollToCentre(range) else {
                return true
            }
            if !dsAppearance.reduceMotion {
                textView.showFindIndicator(for: NSRange(location: rendered.lowerBound, length: rendered.count))
            }
            // Watching starts after the indicator and the scroll, which are not the user moving on.
            evidenceSelectionObserver = NotificationCenter.default.addObserver(
                forName: NSTextView.didChangeSelectionNotification, object: textView, queue: nil
            ) { [weak self] _ in
                MainActor.assumeIsolated { self?.dismissEvidence() }
            }
            return true
        }

        /// Takes the tint off (no callback). Overlays that share the background colour are drawn again.
        public func clearEvidence() {
            if let observer = evidenceSelectionObserver {
                NotificationCenter.default.removeObserver(observer)
                evidenceSelectionObserver = nil
            }
            guard let rendered = evidenceRange else {
                return
            }
            evidenceRange = nil
            if rendered.upperBound <= installedLength, let range = textRange(rendered) {
                textLayoutManager.removeRenderingAttribute(.backgroundColor, for: range)
            }
            if document != nil {
                setOverlays(overlays)
            }
        }

        /// The user moved on: the tint goes and the owner is told.
        func dismissEvidence() {
            guard evidenceRange != nil else {
                return
            }
            clearEvidence()
            onEvidenceDismissed?()
        }

        /// At a scroll stop: a span that is no longer in the visible rect is let go.
        func dismissEvidenceIfScrolledAway() {
            guard let rendered = evidenceRange, let range = textRange(rendered), let frame = evidenceFrame(range) else {
                return
            }
            let visible = scrollView.contentView.bounds
            if !frame.offsetBy(dx: 0, dy: textView.textContainerOrigin.y).intersects(visible) {
                dismissEvidence()
            }
        }

        /// Overlays redraw their attributes from scratch; the evidence tint goes back on top.
        func reapplyEvidenceTint() {
            guard let rendered = evidenceRange, rendered.upperBound <= installedLength, let range = textRange(rendered) else {
                return
            }
            textLayoutManager.addRenderingAttribute(.backgroundColor, value: Self.evidenceTint, for: range)
        }

        private static var evidenceTint: NSColor {
            ReaderOverlayStyle.tint(DSPlatformColor.ds.accent, evidenceTintAlpha)
        }

        /// The union of the span's line rectangles, in text container coordinates.
        private func evidenceFrame(_ range: NSTextRange) -> CGRect? {
            var frame: CGRect?
            textLayoutManager.enumerateTextSegments(in: range, type: .standard, options: []) { _, rect, _, _ in
                frame = frame.map { $0.union(rect) } ?? rect
                return true
            }
            return frame
        }

        /// Scrolls so the span's middle is the window's middle; a span taller than the window starts below the top margin.
        private func scrollToCentre(_ range: NSTextRange) -> Bool {
            textLayoutManager.textViewportLayoutController.relocateViewport(to: range.location)
            textLayoutManager.ensureLayout(for: range)
            guard let frame = evidenceFrame(range) else {
                return false
            }
            let visible = scrollView.contentView.bounds
            let top = frame.minY + textView.textContainerOrigin.y
            let centred = frame.midY + textView.textContainerOrigin.y - visible.height / 2
            let wanted = frame.height > visible.height ? top - Self.evidenceTopMargin : centred
            let limit = max(0, textView.frame.height - visible.height)
            scrollView.contentView.scroll(to: CGPoint(x: 0, y: min(max(0, wanted), limit)))
            scrollView.reflectScrolledClipView(scrollView.contentView)
            layoutViewport()
            return true
        }
    }
#endif

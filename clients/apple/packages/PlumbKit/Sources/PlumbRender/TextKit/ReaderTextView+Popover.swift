#if os(macOS)
    import AppKit
    import PlumbDesign
    import SwiftUI

    /// One popover open over the reader's text.
    @MainActor
    final class ReaderPopover: NSObject, NSPopoverDelegate {
        let popover = NSPopover()
        /// Where the anchor is now, in the text view's coordinates (nil: it is gone).
        let anchor: () -> CGRect?
        /// The user closed it (a click elsewhere, Escape); not called when the reader closes it itself.
        var userClosed: ((ReaderPopover) -> Void)?
        let onClose: (() -> Void)?
        let id: String
        /// Set when the reader closes it itself, so the close is not taken for the user moving on.
        var closing = false

        init(id: String, anchor: @escaping () -> CGRect?, onClose: (() -> Void)?) {
            self.id = id
            self.anchor = anchor
            self.onClose = onClose
            super.init()
            popover.delegate = self
        }

        func popoverDidClose(_: Notification) {
            if !closing { userClosed?(self) }
        }
    }

    /// Popovers anchored to the reader's gutter pins (HIG, Popovers): they float over the content in their own window,
    /// so showing, resizing or closing one never changes the text's layout or the scroll position (the inline card this
    /// replaces widened a paragraph's spacing, which re-laid the text out below it). The arrow points at the pin and the
    /// popover opens on the pin's leading side, over the margin, so it does not cover the text the pin belongs to; AppKit
    /// flips it to the other side when the screen has no room.
    extension ReaderTextView {
        /// The popover's edge preference for a pin: the leading (gutter) side, unless the screen has no room left of the
        /// pin for it, then the side toward the text. `anchor` and `visibleScreen` are in screen coordinates.
        nonisolated static func popoverEdge(anchor: CGRect, popoverWidth: CGFloat, visibleScreen: CGRect) -> NSRectEdge {
            anchor.minX - popoverWidth - Self.popoverGap >= visibleScreen.minX ? .minX : .maxX
        }

        /// The gap AppKit leaves between the anchor and the popover's arrow tip is its own; this only keeps the choice honest
        /// at the screen edge.
        nonisolated static let popoverGap: CGFloat = 8

        /// The ids of the popovers shown.
        public var popoverIDs: [String] { popovers.keys.sorted() }

        public func isPopoverShown(id: String) -> Bool { popovers[id] != nil }

        /// A transient popover closed by a click within this long of a new request for it is that click's doing (the click
        /// on its own pin): the request closes it for good instead of opening it again.
        static let popoverReopenGuard: Duration = .milliseconds(250)

        /// Shows `content` in a popover whose arrow points at `anchor` (text view coordinates, re-read when the text moves).
        /// Other popovers close first: one at a time. False when it is not shown: no window yet, no anchor, or the user has
        /// just closed it with the click that asked again.
        @discardableResult
        public func showPopover(_ content: some View, id: String, anchor: @escaping () -> CGRect?, onClose: (() -> Void)? = nil) -> Bool {
            if let closed = popoverClosedAt.removeValue(forKey: id), now() - closed < Self.popoverReopenGuard {
                return false
            }
            closeAllPopovers()
            guard window != nil, let rect = anchor() else {
                return false
            }
            let entry = ReaderPopover(id: id, anchor: anchor, onClose: onClose)
            entry.userClosed = { [weak self] entry in
                guard let self, popovers[entry.id] === entry else { return }
                popovers.removeValue(forKey: entry.id)
                popoverClosedAt[entry.id] = now()
                entry.onClose?()
            }
            let controller = NSHostingController(rootView: content)
            // The popover follows the content's size: a claim that finished loading is taller than its loading line.
            controller.sizingOptions = .preferredContentSize
            entry.popover.contentViewController = controller
            entry.popover.behavior = .transient
            entry.popover.animates = !dsAppearance.reduceMotion
            popovers[id] = entry
            let edge = popoverEdgeForCurrentScreen(anchor: rect)
            entry.popover.show(relativeTo: rect, of: textView, preferredEdge: edge)
            guard entry.popover.isShown else {
                popovers.removeValue(forKey: id)
                return false
            }
            return true
        }

        /// Closes one popover (no-op when it is not open).
        public func closePopover(id: String) {
            guard let entry = popovers.removeValue(forKey: id) else { return }
            entry.closing = true
            entry.popover.close()
            entry.onClose?()
        }

        func closeAllPopovers() {
            for id in popovers.keys { closePopover(id: id) }
        }

        /// The text moved (a scroll stop, a refresh, a resize): each popover follows its anchor, and closes when the anchor
        /// is gone or scrolled out of the visible rect.
        func repositionPopovers() {
            let visible = scrollView.contentView.bounds
            for (id, entry) in popovers {
                guard let rect = entry.anchor(), rect.intersects(visible) else {
                    closePopover(id: id)
                    continue
                }
                if entry.popover.isShown, entry.popover.positioningRect != rect { entry.popover.positioningRect = rect }
            }
        }

        private func popoverEdgeForCurrentScreen(anchor: CGRect) -> NSRectEdge {
            guard let window, let screen = window.screen ?? NSScreen.main else { return .minX }
            let inWindow = textView.convert(anchor, to: nil)
            return Self.popoverEdge(anchor: window.convertToScreen(inWindow), popoverWidth: Self.popoverWidth, visibleScreen: screen.visibleFrame)
        }

        /// The claim popover's width (ClaimPopoverView.width, 360); the card's own size decides the real one.
        static let popoverWidth: CGFloat = 360
    }
#endif

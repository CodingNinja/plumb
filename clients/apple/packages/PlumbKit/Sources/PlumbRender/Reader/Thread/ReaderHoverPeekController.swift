#if os(macOS)
    import AppKit
    import PlumbClient
    import PlumbDesign
    import SwiftUI

    /// Hover peeks over the reader's text (APP_DESIGN 4.5.9): a system popover after the standard hover delay over a
    /// code path or symbol (current lines, mini-diff), an internal document link (the target's card) or a footnote
    /// marker (its text). The popover floats over the text; nothing in the text view changes, so nothing moves.
    ///
    /// It listens through a tracking area on the text view and finds the reference through the installed document
    /// (the link targets live in the render document, not in the text storage).
    @MainActor
    public final class ReaderHoverPeekController: NSObject, NSPopoverDelegate {
        /// The system's tooltip-like pause before a hover shows anything.
        public static let standardDelay: Duration = .milliseconds(500)

        private let textView: ReaderTextView
        private let session: ReaderSession
        private let delay: Duration
        private var trackingArea: NSTrackingArea?
        private var popover: NSPopover?
        private var hovered: PeekHit?
        private var showTask: Task<Void, Never>?

        /// What the popover shows now (nil: closed). Tests read it; the popover draws it.
        private(set) var presentedContent: HoverPeekContent?

        public init(textView: ReaderTextView, session: ReaderSession, delay: Duration = ReaderHoverPeekController.standardDelay) {
            self.textView = textView
            self.session = session
            self.delay = delay
            super.init()
        }

        /// Starts listening.
        public func start() {
            guard trackingArea == nil else { return }
            let area = NSTrackingArea(
                rect: .zero,
                options: [.mouseMoved, .mouseEnteredAndExited, .activeInKeyWindow, .inVisibleRect],
                owner: self,
                userInfo: nil
            )
            textView.nsTextView.addTrackingArea(area)
            trackingArea = area
        }

        /// Stops listening and closes any peek.
        public func stop() {
            if let trackingArea {
                textView.nsTextView.removeTrackingArea(trackingArea)
            }
            trackingArea = nil
            leave()
        }

        /// A popover is on screen.
        public var isPresenting: Bool { popover?.isShown == true }

        /// Waits for the peek being prepared (tests).
        public func settled() async {
            await showTask?.value
        }

        @objc func mouseMoved(with event: NSEvent) {
            hover(atViewPoint: textView.nsTextView.convert(event.locationInWindow, from: nil))
        }

        /// The tracking area asks for entered/exited events; its owner is an NSObject, not an NSResponder, so it must
        /// answer every event the area sends (a missing one throws "unrecognized selector" on each mouse entry).
        @objc func mouseEntered(with _: NSEvent) {}

        @objc func mouseExited(with _: NSEvent) {
            leave()
        }

        /// The pointer is at `point` (in the text view's coordinates). Starts the hover delay over a new reference;
        /// closes the peek when the pointer left the one it was over.
        func hover(atViewPoint point: NSPoint) {
            guard let hit = reference(at: point) else {
                leave()
                return
            }
            guard hit != hovered else { return }
            leave()
            hovered = hit
            guard let target = PeekTarget.resolve(hit.target) else { return }
            let wait = delay
            let session = session
            showTask = Task { [weak self] in
                try? await Task.sleep(for: wait)
                guard !Task.isCancelled else { return }
                let content = await HoverPeekContent.load(target, session: session)
                guard !Task.isCancelled, let self, hovered == hit, let content else { return }
                present(content, over: hit)
            }
        }

        private func leave() {
            showTask?.cancel()
            showTask = nil
            hovered = nil
            popover?.close()
            popover = nil
            presentedContent = nil
        }

        /// The link run under the pointer (the text view finds it: the same hit a click follows).
        private func reference(at point: NSPoint) -> PeekHit? {
            textView.linkHit(atViewPoint: point)
        }

        private func rect(of range: NSRange) -> NSRect? {
            let view = textView.nsTextView
            guard let window = view.window else { return nil }
            let screen = view.firstRect(forCharacterRange: range, actualRange: nil)
            guard screen != .zero else { return nil }
            return view.convert(window.convertFromScreen(screen), from: nil)
        }

        private func present(_ content: HoverPeekContent, over hit: PeekHit) {
            presentedContent = content
            guard let rect = rect(of: NSRange(location: hit.range.lowerBound, length: hit.range.count)) else { return }
            let popover = NSPopover()
            popover.behavior = .semitransient
            popover.animates = !MotionPolicy.current.reduces
            popover.delegate = self
            popover.contentViewController = NSHostingController(rootView: HoverPeekView(content: content))
            popover.show(relativeTo: rect, of: textView.nsTextView, preferredEdge: .maxY)
            self.popover = popover
        }

        public func popoverDidClose(_: Notification) {
            popover = nil
        }
    }

    @MainActor
    extension ThreadTextTarget {
        /// Draws the Thread's hits next to the session's own overlays and scrolls the text view.
        init(textView: ReaderTextView, session: ReaderSession) {
            self.init(
                setHits: { hits in textView.setOverlays(session.visibleOverlays + hits) },
                scrollTo: { textView.scrollTo(sourceOffset: $0) }
            )
        }
    }
#endif

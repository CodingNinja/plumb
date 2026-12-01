import AppKit
import SwiftUI

/// What the gestures of a window that has a history mean (Safari's): a swipe right or the mouse's back button goes
/// back, a swipe left or the forward button goes forward.
public enum HistoryGesture: Equatable, Sendable {
    case back
    case forward

    /// A three-finger or Magic Mouse swipe event: `deltaX` is -1 for a swipe right and 1 for a swipe left (NSEvent).
    public init?(swipeDeltaX deltaX: CGFloat) {
        if deltaX < 0 {
            self = .back
        } else if deltaX > 0 {
            self = .forward
        } else {
            return nil
        }
    }

    /// Mouse buttons 4 and 5 (`buttonNumber` 3 and 4).
    public init?(mouseButton number: Int) {
        switch number {
        case 3: self = .back
        case 4: self = .forward
        default: return nil
        }
    }

    /// A tracked two-finger swipe's final gesture amount: +1 completes a swipe right (back), -1 a swipe left (forward).
    public init?(finalGestureAmount amount: CGFloat) {
        if amount >= 1 {
            self = .back
        } else if amount <= -1 {
            self = .forward
        } else {
            return nil
        }
    }
}

extension View {
    /// Back and Forward by trackpad swipe, Magic Mouse swipe and mouse buttons 4 and 5 in this window, as Safari and
    /// Finder do. The two-finger swipe follows the user's "Swipe between pages" setting (`NSEvent`'s swipe tracking
    /// from scroll events is off when they turned it off); a direction the history cannot go is dampened, so the
    /// page does not move. Horizontally scrollable content keeps its own scrolling.
    public func historyGestures(
        canGoBack: Bool, canGoForward: Bool, goBack: @escaping @MainActor () -> Void, goForward: @escaping @MainActor () -> Void
    ) -> some View {
        background(HistoryGestureMonitor(canGoBack: canGoBack, canGoForward: canGoForward, goBack: goBack, goForward: goForward))
    }
}

private struct HistoryGestureMonitor: NSViewRepresentable {
    let canGoBack: Bool
    let canGoForward: Bool
    let goBack: @MainActor () -> Void
    let goForward: @MainActor () -> Void

    final class Anchor: NSView {
        var canGoBack = false
        var canGoForward = false
        var goBack: @MainActor () -> Void = {}
        var goForward: @MainActor () -> Void = {}
        private var monitor: Any?

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            if let monitor {
                NSEvent.removeMonitor(monitor)
                self.monitor = nil
            }
            guard window != nil else { return }
            // Local monitors see an event before the view under the pointer; only this window's events count.
            monitor = NSEvent.addLocalMonitorForEvents(matching: [.swipe, .otherMouseDown, .scrollWheel]) { [weak self] event in
                guard let self, event.window === window else { return event }
                // AppKit calls a local monitor on the main thread; NSEvent is not Sendable, so it crosses by hand.
                nonisolated(unsafe) let event = event
                let handled = MainActor.assumeIsolated { self.handle(event) }
                return handled ? nil : event
            }
        }

        private func perform(_ gesture: HistoryGesture) {
            switch gesture {
            case .back: if canGoBack { goBack() }
            case .forward: if canGoForward { goForward() }
            }
        }

        /// True when the event is ours (and is consumed).
        private func handle(_ event: NSEvent) -> Bool {
            switch event.type {
            case .swipe:
                guard let gesture = HistoryGesture(swipeDeltaX: event.deltaX) else { return false }
                perform(gesture)
                return true
            case .otherMouseDown:
                guard let gesture = HistoryGesture(mouseButton: event.buttonNumber) else { return false }
                perform(gesture)
                return true
            case .scrollWheel:
                return trackTwoFingerSwipe(event)
            default:
                return false
            }
        }

        private func trackTwoFingerSwipe(_ event: NSEvent) -> Bool {
            guard event.phase == .began, NSEvent.isSwipeTrackingFromScrollEventsEnabled, canGoBack || canGoForward,
                  abs(event.scrollingDeltaX) > abs(event.scrollingDeltaY), !scrollsHorizontally(under: event)
            else { return false }
            event.trackSwipeEvent(
                options: [.lockDirection, .clampGestureAmount],
                dampenAmountThresholdMin: canGoForward ? -1 : 0,
                max: canGoBack ? 1 : 0
            ) { [weak self] amount, phase, isComplete, _ in
                guard isComplete || phase == .ended else { return }
                MainActor.assumeIsolated {
                    if isComplete, let gesture = HistoryGesture(finalGestureAmount: amount) {
                        self?.perform(gesture)
                    }
                }
            }
            return true
        }

        /// A scroll view under the pointer that can scroll sideways keeps the gesture (a wide code block or table).
        private func scrollsHorizontally(under event: NSEvent) -> Bool {
            guard let content = window?.contentView, let hit = content.hitTest(content.convert(event.locationInWindow, from: nil)) else { return false }
            var view: NSView? = hit
            while let current = view {
                if let scroll = current as? NSScrollView, let document = scroll.documentView,
                   document.frame.width > scroll.contentView.bounds.width + 1
                {
                    return true
                }
                view = current.superview
            }
            return false
        }
    }

    func makeNSView(context: Context) -> Anchor {
        let anchor = Anchor()
        update(anchor)
        return anchor
    }

    func updateNSView(_ anchor: Anchor, context: Context) {
        update(anchor)
    }

    private func update(_ anchor: Anchor) {
        anchor.canGoBack = canGoBack
        anchor.canGoForward = canGoForward
        anchor.goBack = goBack
        anchor.goForward = goForward
    }
}

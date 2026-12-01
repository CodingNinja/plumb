import CoreGraphics
import Foundation

/// Who a scroll gesture moves: the page, or a block that scrolls sideways (a table, a code block). One rule for every
/// such block, as in Safari and Notes: the page always scrolls vertically, whatever is under the pointer; a block
/// takes a gesture only when it is clearly horizontal and the block really overflows; and whoever a gesture starts
/// with keeps it, momentum included, so a flick never changes hands halfway.
///
/// The decision is pure (no AppKit), so it is unit tested without a trackpad.
struct ScrollGestureRouter: Sendable {
    enum Route: Sendable, Equatable {
        case page
        case sideways
    }

    /// The phases of `NSEvent.phase` and `momentumPhase`, without AppKit.
    enum Phase: Sendable, Equatable {
        case none
        case mayBegin
        case began
        case stationary
        case changed
        case ended
        case cancelled
    }

    struct Input: Sendable, Equatable {
        var deltaX: CGFloat
        var deltaY: CGFloat
        var phase: Phase = .none
        var momentum: Phase = .none
        var shift = false
        /// Whether the block under the pointer (or the one that owns the gesture) really scrolls sideways.
        var overflows: Bool
    }

    /// A gesture counts as sideways only when its horizontal travel is this many times its vertical travel; a diagonal
    /// stroke is the page's.
    static let dominance: CGFloat = 1.5

    /// Who owns the trackpad gesture under way (nil between gestures).
    private(set) var owner: Route?

    var isInGesture: Bool { owner != nil }

    mutating func route(_ input: Input) -> Route {
        let isMomentum = input.momentum != .none
        // A mouse wheel has no phases: each event stands alone and nothing is remembered.
        guard input.phase != .none || isMomentum else {
            return Self.decide(input)
        }
        if isMomentum {
            // The flick after the fingers lift goes to whoever the gesture began with, never to what it drifts over.
            let result = owner ?? .page
            if input.momentum == .ended || input.momentum == .cancelled { owner = nil }
            return result
        }
        if input.phase == .began || input.phase == .mayBegin { owner = nil }
        if owner == nil, input.deltaX != 0 || input.deltaY != 0 {
            owner = Self.decide(input)
        }
        return owner ?? .page
    }

    /// The first movement of a gesture (or a wheel click) decides. Shift turns a wheel's vertical clicks sideways.
    private static func decide(_ input: Input) -> Route {
        guard input.overflows else { return .page }
        let wheel = input.phase == .none && input.momentum == .none
        if wheel, input.shift, input.deltaX != 0 || input.deltaY != 0 { return .sideways }
        return abs(input.deltaX) > abs(input.deltaY) * dominance ? .sideways : .page
    }
}

#if os(macOS)
    import AppKit

    extension ScrollGestureRouter.Phase {
        init(_ phase: NSEvent.Phase) {
            if phase.contains(.began) { self = .began } else if phase.contains(.mayBegin) { self = .mayBegin } else if phase.contains(.changed) { self = .changed } else if phase.contains(.ended) { self = .ended } else if phase.contains(.cancelled) { self = .cancelled } else if phase.contains(.stationary) { self = .stationary } else { self = .none }
        }
    }

    /// A block under the pointer that scrolls sideways.
    struct SidewaysScrollTarget {
        /// Whether its content is wider than the block, so there is something to scroll.
        let overflows: Bool
        /// Moves the block for a sideways event.
        let scroll: @MainActor (NSEvent) -> Void
    }

    /// Applies `ScrollGestureRouter` to real events: the reader's text view feeds it every scroll event, the ones
    /// that tables forward too, and it hands each to the page or to the block that owns the gesture.
    @MainActor
    final class SidewaysScrollCoordinator {
        private(set) var router = ScrollGestureRouter()
        /// The block that owns the gesture under way, kept so the gesture stays with it when the pointer moves on.
        private var target: SidewaysScrollTarget?

        func handle(_ event: NSEvent, candidate: SidewaysScrollTarget?, page: (NSEvent) -> Void) {
            let phase = ScrollGestureRouter.Phase(event.phase)
            let momentum = ScrollGestureRouter.Phase(event.momentumPhase)
            if momentum == .none, phase == .began || phase == .mayBegin { target = nil }
            let isWheel = phase == .none && momentum == .none
            let active = isWheel ? candidate : target ?? candidate
            let input = ScrollGestureRouter.Input(
                deltaX: event.scrollingDeltaX,
                deltaY: event.scrollingDeltaY,
                phase: phase,
                momentum: momentum,
                shift: event.modifierFlags.contains(.shift),
                overflows: active?.overflows ?? false
            )
            let route = router.route(input)
            if route == .sideways, let active {
                if router.isInGesture, !isWheel { target = active }
                active.scroll(event)
            } else {
                page(event)
            }
            if !router.isInGesture { target = nil }
        }
    }
#endif

import AppKit
@testable import PlumbRender
import Testing

/// The one rule for blocks that scroll sideways (tables, code blocks): the page always scrolls vertically, a block
/// takes only a clearly horizontal gesture and only when it overflows, and a gesture stays with whoever it began with.
/// A trackpad cannot be driven from a test; these cover the decision, and the AppKit wiring is checked by hand.
@Suite("Sideways scroll routing")
struct SidewaysScrollTests {
    typealias Input = ScrollGestureRouter.Input

    func input(_ dx: CGFloat, _ dy: CGFloat, _ phase: ScrollGestureRouter.Phase = .changed, momentum: ScrollGestureRouter.Phase = .none, shift: Bool = false, overflows: Bool = true) -> Input {
        Input(deltaX: dx, deltaY: dy, phase: phase, momentum: momentum, shift: shift, overflows: overflows)
    }

    // MARK: Trackpad

    @Test func aVerticalSwipeOverATableMovesThePage() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(0, 12, .began)) == .page)
        #expect(router.route(input(1, 30)) == .page)
        #expect(router.route(input(0, 0, .ended)) == .page)
    }

    @Test func aClearlyHorizontalSwipeMovesAnOverflowingTable() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(14, 1, .began)) == .sideways)
        #expect(router.route(input(20, 2)) == .sideways)
    }

    @Test func aDiagonalSwipeIsThePages() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(10, 10, .began)) == .page)
        // Still the page's when the stroke later turns sideways: the gesture does not change hands.
        #expect(router.route(input(40, 2)) == .page)
        var nearly = ScrollGestureRouter()
        #expect(nearly.route(input(14, 10, .began)) == .page)
    }

    @Test func aSidewaysSwipeKeepsTheTableEvenWhenItDriftsDown() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(30, 1, .began)) == .sideways)
        #expect(router.route(input(2, 25)) == .sideways)
    }

    @Test func aTableThatDoesNotOverflowNeverTakesAGesture() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(30, 0, .began, overflows: false)) == .page)
        #expect(router.route(input(30, 0, overflows: false)) == .page)
    }

    @Test func noMovementYetDecidesNothing() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(0, 0, .mayBegin)) == .page)
        #expect(!router.isInGesture)
        #expect(router.route(input(18, 0, .began)) == .sideways)
    }

    @Test func momentumStaysWithWhoeverStartedTheFlick() {
        var page = ScrollGestureRouter()
        _ = page.route(input(0, 40, .began))
        _ = page.route(input(0, 0, .ended))
        // The flick drifts over a table that overflows and even gains sideways travel: still the page.
        #expect(page.route(input(5, 30, .none, momentum: .began)) == .page)
        #expect(page.route(input(9, 4, .none, momentum: .changed)) == .page)
        #expect(page.route(input(0, 1, .none, momentum: .ended)) == .page)
        #expect(!page.isInGesture)

        var table = ScrollGestureRouter()
        _ = table.route(input(40, 0, .began))
        _ = table.route(input(0, 0, .ended))
        #expect(table.route(input(30, 0, .none, momentum: .began)) == .sideways)
        // Vertical momentum from a sideways flick never reaches the page mid-flight.
        #expect(table.route(input(1, 9, .none, momentum: .changed)) == .sideways)
        #expect(table.route(input(0, 0, .none, momentum: .ended)) == .sideways)
        #expect(!table.isInGesture)
    }

    @Test func momentumWithNoGestureBehindItIsThePages() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(30, 0, .none, momentum: .changed)) == .page)
    }

    @Test func aNewGestureStartsFresh() {
        var router = ScrollGestureRouter()
        _ = router.route(input(30, 0, .began))
        _ = router.route(input(0, 0, .ended))
        #expect(router.route(input(0, 20, .began)) == .page)
    }

    // MARK: Mouse wheel

    @Test func aWheelClickIsDecidedOnItsOwn() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(0, 3, .none)) == .page)
        #expect(router.route(input(6, 0, .none)) == .sideways)
        #expect(router.route(input(0, 3, .none)) == .page)
        #expect(!router.isInGesture)
    }

    @Test func shiftTurnsTheWheelSidewaysOnlyOverAnOverflowingBlock() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(0, 3, .none, shift: true)) == .sideways)
        #expect(router.route(input(0, 3, .none, shift: true, overflows: false)) == .page)
    }

    @Test func aWheelNeverOverflowsAnythingThatDoesNotOverflow() {
        var router = ScrollGestureRouter()
        #expect(router.route(input(8, 0, .none, overflows: false)) == .page)
    }

    // MARK: Phases

    @Test func eventPhasesMapOneToOne() {
        #expect(ScrollGestureRouter.Phase(.began) == .began)
        #expect(ScrollGestureRouter.Phase(.mayBegin) == .mayBegin)
        #expect(ScrollGestureRouter.Phase(.changed) == .changed)
        #expect(ScrollGestureRouter.Phase(.ended) == .ended)
        #expect(ScrollGestureRouter.Phase(.cancelled) == .cancelled)
        #expect(ScrollGestureRouter.Phase(.stationary) == .stationary)
        #expect(ScrollGestureRouter.Phase([]) == .none)
    }
}

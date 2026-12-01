import PlumbDesign
import SwiftUI

/// The one motion of the drill-in (design/ideas.drill-in-navigation.md section 2). Nothing else in the app defines a
/// curve for opening or leaving an item: every flight, the sidebar slide and the column all use `spring`, so going in and
/// coming back are the same move run in opposite directions.
enum DrillMotion {
    /// No bounce, settles in about 450 ms. A spring, so reversing or retargeting mid-flight keeps the velocity.
    static let spring: Animation = .spring(response: 0.42, dampingFraction: 0.86)

    /// What Reduce Motion substitutes: one quick cross-fade of the whole content area, in both directions.
    static let reduced: Animation = .easeInOut(duration: 0.15)

    /// The cross-fade of the detail when another item is picked in the column (no flight).
    static let switchFade: Animation = .easeInOut(duration: 0.12)

    /// How long the detail waits after the last pick before it loads its sections, so holding the down arrow never
    /// loads a page per row. The header shows at once from the row's own content.
    static let loadDebounce: Duration = .milliseconds(150)

    /// The animation for a move into or out of an item. `nil` under Reduce Motion where the move is not animated at all
    /// (the sidebar hides and shows without motion); the container itself uses `reduced` for its own cross-fade.
    static func animation(reduceMotion: Bool) -> Animation? {
        MotionPolicy(reduces: reduceMotion).animation(spring)
    }

    /// Runs `change` (a route change, a sidebar visibility change) inside the drill's animation. The window side wraps
    /// its drill and leave in this so the sidebar's slide and the container's flight share one spring.
    @MainActor static func perform(reduceMotion: Bool, _ change: () -> Void) {
        if let animation = animation(reduceMotion: reduceMotion) {
            withAnimation(animation, change)
        } else {
            var transaction = Transaction()
            transaction.disablesAnimations = true
            withTransaction(transaction, change)
        }
    }
}

/// Where along the flight (progress 0 is the overview, 1 is drilled in) each part fades. Every visible value of the
/// drill is a function of one animated progress, so Back is exactly the table run backwards and a reversal mid-flight
/// continues from wherever things are. The windows are fractions of the spring, roughly the milliseconds of the spec's
/// table (0.25 is about 120 ms, 0.85 about 300 ms).
struct DrillTimeline: Equatable, Sendable {
    /// The overview (cards, summaries, counts, marks) fades out here.
    var overviewFade: ClosedRange<CGFloat>
    /// The page content fades in over the landed surface.
    var detailFade: ClosedRange<CGFloat>
    /// The real column (rows, health words) fades in last, over the stand-ins that landed in its rows.
    var columnFade: ClosedRange<CGFloat>
    /// The stand-ins' icons and titles hand over to the real rows.
    var standInHandOver: ClosedRange<CGFloat>
    /// The opened card's title: the card-size copy fades out and the page-size copy fades in along the same path.
    var titleCrossFade: ClosedRange<CGFloat>

    static let flight = DrillTimeline(
        overviewFade: 0 ... 0.25, detailFade: 0.40 ... 0.85, columnFade: 0.80 ... 1,
        standInHandOver: 0.85 ... 1, titleCrossFade: 0.25 ... 0.65
    )

    /// Reduce Motion: one cross-fade, no flight.
    static let crossFade = DrillTimeline(
        overviewFade: 0 ... 1, detailFade: 0 ... 1, columnFade: 0 ... 1, standInHandOver: 0 ... 1, titleCrossFade: 0 ... 1
    )

    static func timeline(reduceMotion: Bool) -> DrillTimeline { reduceMotion ? crossFade : flight }
}

/// 0 before the window, 1 after it, a smooth ease between.
func drillSmooth(_ value: CGFloat, in window: ClosedRange<CGFloat>) -> CGFloat {
    let span = window.upperBound - window.lowerBound
    guard span > 0 else { return value >= window.upperBound ? 1 : 0 }
    let t = min(max((value - window.lowerBound) / span, 0), 1)
    return t * t * (3 - 2 * t)
}

/// Fades its content by a function of the animated progress without rebuilding the content: the progress is the
/// modifier's animatable data, so only this opacity is evaluated per frame (the 120 Hz rule of section 2).
struct DrillFade: ViewModifier, @preconcurrency Animatable {
    var progress: CGFloat
    let window: ClosedRange<CGFloat>
    /// True when the content is visible at the start of the window (it fades out as progress rises).
    let fadesOut: Bool

    var animatableData: CGFloat {
        get { progress }
        set { progress = newValue }
    }

    func body(content: Content) -> some View {
        let t = drillSmooth(progress, in: window)
        content.opacity(fadesOut ? 1 - t : t)
    }
}

extension View {
    func drillFadeIn(_ progress: CGFloat, window: ClosedRange<CGFloat>) -> some View {
        modifier(DrillFade(progress: progress, window: window, fadesOut: false))
    }

    func drillFadeOut(_ progress: CGFloat, window: ClosedRange<CGFloat>) -> some View {
        modifier(DrillFade(progress: progress, window: window, fadesOut: true))
    }
}

import Foundation

/// Exponential back-off with jitter: 0.5 s doubling to 30 s (AM1 5.3).
public struct ReconnectPolicy: Equatable, Sendable {
    public var initialDelay: Duration
    public var maximumDelay: Duration
    /// Each delay is spread uniformly over ±`jitter` of its base value, so many clients do not reconnect in step.
    public var jitter: Double

    public init(initialDelay: Duration = .milliseconds(500), maximumDelay: Duration = .seconds(30), jitter: Double = 0.2) {
        self.initialDelay = initialDelay
        self.maximumDelay = maximumDelay
        self.jitter = min(max(jitter, 0), 1)
    }

    /// The delay before reconnect attempt `attempt` (1-based), with `unit` in [0, 1) choosing the point in the
    /// jitter range. Whole milliseconds, never more than `maximumDelay`.
    public func delay(forAttempt attempt: Int, unit: Double) -> Duration {
        let doublings = min(max(attempt - 1, 0), 32)
        var base = initialDelay
        for _ in 0 ..< doublings where base < maximumDelay {
            base *= 2
        }
        base = min(base, maximumDelay)
        let factor = 1 - jitter + 2 * jitter * min(max(unit, 0), 1)
        let milliseconds = (base.timeInterval * factor * 1000).rounded()
        return min(.milliseconds(Int64(milliseconds)), maximumDelay)
    }

    /// The delay before reconnect attempt `attempt`, with random jitter.
    public func delay(forAttempt attempt: Int) -> Duration {
        delay(forAttempt: attempt, unit: Double.random(in: 0 ..< 1))
    }
}

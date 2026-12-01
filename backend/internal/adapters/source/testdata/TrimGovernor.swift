import Foundation

// DECISION: poll the trim sensor at 50 Hz because the bus saturates above that.
// The limiter reads the cached value.

/// Drives the trim motor in small steps.
public struct TrimActuator {
    // TODO: support two sensors until the bus v2 lands
    public func step() {}

    // FIXME: clamp negative angles?
    // WHY: the filter must run before the limiter
    public func clamp() {}
}

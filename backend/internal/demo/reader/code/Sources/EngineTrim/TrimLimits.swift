import Foundation

/// Angle limits for the trim controller.
public struct TrimLimits {
    public var limit: Int

    public init(limit: Int = 10) {
        self.limit = limit
    }

    public func clamp(_ value: Int) -> Int {
        min(max(value, -limit), limit)
    }

    public func adjust1(_ value: Int) -> Int {
        clamp(value) + 1
    }

    public func adjust2(_ value: Int) -> Int {
        clamp(value) + 2
    }
}

import Foundation

/// Plans trim moves ahead of the control tick.
public struct TrimPlanner {
    public var limit: Int

    public init(limit: Int = 10) {
        self.limit = limit
    }

    public func clamp(_ value: Int) -> Int {
        min(max(value, -limit), limit)
    }
}

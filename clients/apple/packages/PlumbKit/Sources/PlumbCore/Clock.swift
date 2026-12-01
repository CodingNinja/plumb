import Foundation

/// Engines never call `Date()`. The clock is injected, and `as_of` is frozen once per engine run (APP_DESIGN P1).
public protocol PlumbClock: Sendable {
    func now() -> Date
}

public struct SystemClock: PlumbClock {
    public init() {}
    public func now() -> Date {
        Date()
    }
}

/// A clock that returns one fixed instant. Tests, fixtures and `-PlumbFixedClock` launches use it.
public struct FixedClock: PlumbClock {
    public let instant: Date
    public init(_ instant: Date) {
        self.instant = instant
    }

    public init?(iso8601 text: String) {
        guard let date = try? Date(text, strategy: .iso8601) else { return nil }
        self.instant = date
    }

    public func now() -> Date {
        instant
    }
}

public extension PlumbClock {
    /// UTC milliseconds, the unit stored in `meta.as_of`.
    func nowMilliseconds() -> Int64 {
        Int64((now().timeIntervalSince1970 * 1000).rounded())
    }
}

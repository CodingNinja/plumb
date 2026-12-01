import Foundation

/// The largest trim the engine accepts.
public let maxTrim = 64

/// A trim engine.
///
/// It keeps state between calls.
public final class TrimEngine: Engine {
    /// The current level.
    public var level: Int = 0
    private var cache: [String: Int] = [:]

    public init(level: Int) {
        self.level = level
    }

    /// Applies a trim by amount.
    public func apply(amount: Int) -> Int {
        return level + amount
    }

    /// Applies a named trim.
    public func apply(named name: String) -> Int {
        return cache[name] ?? 0
    }

    func reset() {
        level = 0
    }
}

// A plain comment, not documentation.
struct Point {
    var x: Double
    var y: Double

    func distance(to other: Point) -> Double {
        let dx = x - other.x
        return dx
    }
}

enum Mode {
    case fast
    case slow
}

/// Things that can be engines.
public protocol Engine {
    func apply(amount: Int) -> Int
}

extension Point {
    /// The origin.
    static func origin() -> Point { Point(x: 0, y: 0) }
}

typealias Level = Int

/* A block comment
   over two lines. */
private func helper() {}

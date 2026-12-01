import Foundation

/// How long a counted stage has left, said only when it can be said steadily (b2-32): Finder's copy sheet shows "About
/// 2 minutes remaining" once its rate settles and never a number that jumps. It keeps the last 30 seconds of
/// (time, done) samples per stage, needs at least 4 of them over 6 seconds or more, and shows an estimate only when the
/// rate of the first half of the window and the second half agree within 40 percent. Pure; the model feeds it each time it
/// hears from the daemon.
struct IndexActivityEstimator: Sendable {
    struct Sample: Equatable, Sendable {
        let at: Date
        let done: Int64
    }

    static let window: TimeInterval = 30
    static let minimumSpan: TimeInterval = 6
    static let minimumSamples = 4

    private var samples: [String: [Sample]] = [:]

    /// Records where a stage is. A count that goes back (a new tier) starts the stage's window again.
    mutating func record(key: String, done: Int64, at: Date) {
        var list = samples[key] ?? []
        if let last = list.last, done < last.done { list = [] }
        if list.last?.done != done || list.isEmpty { list.append(Sample(at: at, done: done)) }
        list.removeAll { at.timeIntervalSince($0.at) > Self.window }
        samples[key] = list
    }

    mutating func forget(key: String) { samples[key] = nil }

    mutating func reset() { samples = [:] }

    /// Seconds left for `total - done` at the steady rate, or nil while the rate is not steady, the count has stood still
    /// for 10 seconds, or nothing is left.
    func remaining(key: String, done: Int64, total: Int64, now: Date) -> TimeInterval? {
        guard total > done, let list = samples[key], list.count >= Self.minimumSamples,
              let first = list.first, let last = list.last, now.timeIntervalSince(last.at) < 10 else { return nil }
        let span = last.at.timeIntervalSince(first.at)
        guard span >= Self.minimumSpan, last.done > first.done else { return nil }
        let whole = Double(last.done - first.done) / span
        let mid = list[list.count / 2]
        let early = rate(first, mid), late = rate(mid, last)
        guard let early, let late, early > 0, late > 0, late / early > 0.6, late / early < 1.67 else { return nil }
        return Double(total - done) / whole
    }

    private func rate(_ a: Sample, _ b: Sample) -> Double? {
        let dt = b.at.timeIntervalSince(a.at)
        return dt > 0 ? Double(b.done - a.done) / dt : nil
    }
}

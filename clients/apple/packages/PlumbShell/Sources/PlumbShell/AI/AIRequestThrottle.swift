import Foundation
import os
import PlumbClient

/// Lets only a few `ai.request` calls run at once; the rest wait their turn, in order. A waiting call whose task is
/// cancelled (its card scrolled off screen) leaves the queue without ever reaching plumbd. Counters and durations go to
/// the app log (subsystem "Plumb", category "ai-throttle") for the later performance pass; slow calls only warn.
actor AIRequestThrottle {
    static let defaultLimit = 4
    /// A request slower than this is logged as a warning (never an error, never a failure).
    static let slowWarning: Duration = .seconds(10)

    private let limit: Int
    private let clock: @Sendable () -> ContinuousClock.Instant
    private var running = 0
    private var waiting: [(id: UInt64, continuation: CheckedContinuation<Void, any Error>)] = []
    private var nextID: UInt64 = 0

    private(set) var started = 0
    private(set) var finished = 0
    private(set) var cancelledWhileWaiting = 0
    private(set) var totalDuration: Duration = .zero
    private(set) var longest: Duration = .zero

    private static let log = Logger(subsystem: "Plumb", category: "ai-throttle")

    init(limit: Int = AIRequestThrottle.defaultLimit, clock: @escaping @Sendable () -> ContinuousClock.Instant = { ContinuousClock.now }) {
        self.limit = max(1, limit)
        self.clock = clock
    }

    var waitingCount: Int { waiting.count }
    var runningCount: Int { running }

    func run<T: Sendable>(_ work: @Sendable () async throws -> T) async throws -> T {
        try await acquire()
        started += 1
        let begin = clock()
        defer { release(since: begin) }
        return try await work()
    }

    private func acquire() async throws {
        if running < limit, waiting.isEmpty { running += 1; return }
        let id = nextID
        nextID += 1
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (c: CheckedContinuation<Void, any Error>) in
                if Task.isCancelled {
                    cancelledWhileWaiting += 1
                    c.resume(throwing: CancellationError())
                } else {
                    waiting.append((id, c))
                }
            }
        } onCancel: {
            Task { await self.cancelWaiting(id) }
        }
    }

    private func cancelWaiting(_ id: UInt64) {
        guard let index = waiting.firstIndex(where: { $0.id == id }) else { return }
        let entry = waiting.remove(at: index)
        cancelledWhileWaiting += 1
        entry.continuation.resume(throwing: CancellationError())
    }

    private func release(since begin: ContinuousClock.Instant) {
        let took = clock() - begin
        finished += 1
        totalDuration += took
        if took > longest { longest = took }
        let ms = Int(took.components.seconds * 1000 + took.components.attoseconds / 1_000_000_000_000_000)
        if took > Self.slowWarning {
            Self.log.warning("ai.request slow: \(ms)ms (running \(self.running), waiting \(self.waiting.count))")
        } else {
            Self.log.debug("ai.request took \(ms)ms (running \(self.running), waiting \(self.waiting.count))")
        }
        if waiting.isEmpty {
            running -= 1
        } else {
            waiting.removeFirst().continuation.resume() // the slot passes straight to the next in line
        }
    }
}

/// An `AIReadingSource` that reads freely but sends `ai.request` through the throttle.
struct ThrottledAISource: AIReadingSource {
    let base: any AIReadingSource
    let throttle: AIRequestThrottle

    func aiResultsGet(_ params: AiResultsGetParams) async throws -> AIResultsGetResult {
        try await base.aiResultsGet(params)
    }

    func aiRequest(_ params: AiRequestParams) async throws -> AIRequestResult {
        try await throttle.run { try await base.aiRequest(params) }
    }
}

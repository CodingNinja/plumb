import Foundation
import PlumbClient

/// The worker side of plumb.v1's AI worker protocol (AM1 §5.7). `PlumbClientWorkerTransport` is the live one; tests
/// supply their own.
public protocol AIWorkerTransport: Sendable {
    func register(_ params: AiWorkerRegisterParams) async throws -> AIWorkerRegistration
    /// The worker's job offers: the `ai.jobs` subscription. The worker stays registered while it is iterated; the
    /// stream throws when plumbd ends it (a restart, an unknown worker) and the worker registers again.
    func offers(workerID: String) async -> AsyncThrowingStream<AIJobOffer, any Error>
    func conditions(_ params: AiWorkerConditionsParams) async throws
    func claim(_ params: AiJobClaimParams) async throws -> AIJobClaimResult
    func progress(_ params: AiJobProgressParams) async throws
    func complete(_ params: AiJobCompleteParams) async throws -> AIJobCompleteResult
}

/// The worker protocol over a `PlumbClient` of the worker's own (one connection, so the worker's lifetime is its
/// subscription's).
public struct PlumbClientWorkerTransport: AIWorkerTransport {
    public let client: PlumbClient

    public init(client: PlumbClient) {
        self.client = client
    }

    public func register(_ params: AiWorkerRegisterParams) async throws -> AIWorkerRegistration {
        try await client.api.aiWorkerRegister(params)
    }

    public func offers(workerID: String) async -> AsyncThrowingStream<AIJobOffer, any Error> {
        let subscription = await client.subscribe(.aiJobs(AIJobsTopicParams(workerID: workerID)))
        let (stream, sink) = AsyncThrowingStream<AIJobOffer, any Error>.makeStream()
        let pump = Task {
            do {
                for try await update in subscription {
                    if case let .event(event) = update, case let .aiJobOfferV1(offer) = event.data {
                        sink.yield(offer)
                    }
                }
                sink.finish(throwing: OfferStreamEnded())
            } catch {
                sink.finish(throwing: error)
            }
        }
        // Ending the iteration ends the subscription, which unregisters the worker in plumbd.
        sink.onTermination = { _ in pump.cancel() }
        return stream
    }

    public func conditions(_ params: AiWorkerConditionsParams) async throws {
        _ = try await client.api.aiWorkerConditions(params)
    }

    public func claim(_ params: AiJobClaimParams) async throws -> AIJobClaimResult {
        try await client.api.aiJobClaim(params)
    }

    public func progress(_ params: AiJobProgressParams) async throws {
        _ = try await client.api.aiJobProgress(params)
    }

    public func complete(_ params: AiJobCompleteParams) async throws -> AIJobCompleteResult {
        try await client.api.aiJobComplete(params)
    }
}

/// plumbd ended the offers subscription without an error; the worker registers again.
struct OfferStreamEnded: Error {}

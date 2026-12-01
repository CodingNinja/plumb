import Foundation
import Observation
import PlumbClient

/// The two plumbd calls the reading surfaces need. A host passes its backend (PlumbClient has both methods); tests pass
/// a stub. Kept apart from ShellBackend so every existing backend still compiles.
public protocol AIReadingSource: Sendable {
    func aiResultsGet(_ params: AiResultsGetParams) async throws -> AIResultsGetResult
    func aiRequest(_ params: AiRequestParams) async throws -> AIRequestResult
}

extension PlumbV1Client: AIReadingSource {}

/// One AI answer on screen: a document's one-line summary, a change's explanation or the Today briefing narrative.
/// Reads what plumbd already has; when there is nothing yet it asks for it at `visible` priority and checks again a few
/// times, slowing down (a bounded back-off, never a tight loop). The answer is always a hypothesis.
@MainActor @Observable
public final class AIReadingModel {
    public private(set) var state: AIReadingState = .idle

    private let source: any AIReadingSource
    private let repoID: String
    private let task: AITask
    private let subject: AISubject
    private let audience: String?
    private let question: String?
    private let delays: [Duration]
    private var loop: Task<Void, Never>?

    public init(
        source: any AIReadingSource, repoID: String, task: AITask, subject: AISubject,
        audience: String? = nil, question: String? = nil,
        recheckDelays: [Duration] = [.seconds(3), .seconds(8), .seconds(20), .seconds(45)]
    ) {
        self.source = source
        self.repoID = repoID
        self.task = task
        self.subject = subject
        self.audience = audience
        self.question = question
        delays = recheckDelays
    }

    /// Starts (or restarts) reading. Safe to call on every appearance.
    public func start() {
        loop?.cancel()
        loop = Task { [weak self] in await self?.run() }
    }

    public func stop() {
        loop?.cancel()
        loop = nil
    }

    /// Try Again: asks for a fresh answer.
    public func retry() {
        state = .summarising
        loop?.cancel()
        loop = Task { [weak self] in await self?.run(forceRequest: true) }
    }

    func run(forceRequest: Bool = false) async {
        var force = forceRequest
        var remaining = delays[...]
        while !Task.isCancelled {
            let next = await step(forceRequest: force)
            if Task.isCancelled { return } // left the screen: keep what was shown, say nothing new
            force = false
            state = next
            guard next == .summarising, let delay = remaining.popFirst() else { return }
            do { try await Task.sleep(for: delay) } catch { return }
        }
    }

    /// One look: the saved answer when there is one, otherwise a request.
    private func step(forceRequest: Bool) async -> AIReadingState {
        do {
            if !forceRequest {
                let got = try await source.aiResultsGet(AiResultsGetParams(repoID: repoID, subject: subject))
                if let s = AIReadingState.from(got, task: task, audience: audience) { return s }
            }
            let asked = try await source.aiRequest(AiRequestParams(
                repoID: repoID, task: task, subject: subject, audience: audience, question: question, priority: .visible
            ))
            return AIReadingState.from(asked)
        } catch {
            // Not being able to ask is the same to the person as no summary: the page is complete without it.
            return state == .summarising ? .summarising : .nothing
        }
    }
}

import Foundation
import Observation
import PlumbClient

/// Every state of the AI reading of one finding; each is said in a sentence.
enum AIJudgingState: Equatable, Sendable {
    case idle
    /// Queued or being written on this Mac.
    case checking
    case judged(AIJudgment)
    case drafted(AIDraftedPrompt)
    case off(AIUnavailableReason?)
    case nothing
    case failed

    /// The same state as the shared one-line states draw it (checking, off, nothing, failed).
    var asReading: AIReadingState {
        switch self {
        case .idle, .judged, .drafted: .idle
        case .checking: .summarising
        case let .off(reason): .off(reason)
        case .nothing: .nothing
        case .failed: .failed
        }
    }
}

/// One AI task about one finding: duplicate or contradiction adjudication, or the drafted fix prompt. Reads what plumbd
/// already has; with nothing yet it asks at `visible` priority and checks again a few times, slowing down (bounded).
@MainActor @Observable
final class AIJudgingModel {
    private(set) var state: AIJudgingState = .idle

    @ObservationIgnored private let source: any AIReadingSource
    @ObservationIgnored private let repoID: String
    @ObservationIgnored let task: AITask
    @ObservationIgnored private let subject: AISubject
    @ObservationIgnored private let delays: [Duration]
    @ObservationIgnored private var loop: Task<Void, Never>?

    init(
        source: any AIReadingSource, repoID: String, findingID: String, task: AITask,
        recheckDelays: [Duration] = [.seconds(3), .seconds(8), .seconds(20), .seconds(45)]
    ) {
        self.source = source
        self.repoID = repoID
        self.task = task
        subject = AISubject(kind: "finding", id: findingID)
        delays = recheckDelays
    }

    /// The drafted prompt, once there is one.
    var draft: AIDraftedPrompt? {
        if case let .drafted(d) = state { d } else { nil }
    }

    func start() {
        guard loop == nil else { return }
        loop = Task { [weak self] in await self?.run() }
    }

    func stop() {
        loop?.cancel()
        loop = nil
    }

    func retry() {
        loop?.cancel()
        state = .checking
        loop = Task { [weak self] in await self?.run(forceRequest: true) }
    }

    func run(forceRequest: Bool = false) async {
        var force = forceRequest
        var remaining = delays[...]
        while !Task.isCancelled {
            let next = await step(forceRequest: force)
            force = false
            state = next
            guard next == .checking, let delay = remaining.popFirst() else { return }
            do { try await Task.sleep(for: delay) } catch { return }
        }
    }

    private func step(forceRequest: Bool) async -> AIJudgingState {
        do {
            if !forceRequest {
                let got = try await source.aiResultsGet(AiResultsGetParams(repoID: repoID, subject: subject))
                if let s = Self.state(from: got, task: task) { return s }
            }
            let asked = try await source.aiRequest(AiRequestParams(repoID: repoID, task: task, subject: subject, priority: .visible))
            return Self.state(from: asked, task: task)
        } catch {
            // Not being able to ask is the same to the person as no AI note: the finding is complete without it.
            return state == .checking ? .checking : .nothing
        }
    }

    nonisolated static func state(from got: AIResultsGetResult, task: AITask) -> AIJudgingState? {
        guard got.ai.available else { return .off(got.ai.reason) }
        guard let r = got.results.first(where: { $0.task == task }) else { return nil }
        return state(from: r, task: task)
    }

    nonisolated static func state(from r: AISubjectResult, task: AITask) -> AIJudgingState {
        if task == .fixPromptDraft, let d = AIDraftedPrompt.make(r) { return .drafted(d) }
        if task != .fixPromptDraft, let j = AIJudgment.make(r) { return .judged(j) }
        if r.route == .queued { return .checking }
        if r.status == .failed || r.status == .refused { return .failed }
        return .nothing
    }

    nonisolated static func state(from r: AIRequestResult, task: AITask) -> AIJudgingState {
        if !r.ai.available { return .off(r.ai.reason) }
        if let res = r.result { return state(from: res, task: task) }
        if r.route == .queued { return .checking }
        switch r.skipReason {
        case "ai_off": return .off(r.ai.reason)
        case "no_worker": return .checking
        default: return .nothing
        }
    }
}

extension ShellBackend {
    /// The typed AI calls over this backend's connection, or nil for a backend with no daemon behind it (previews,
    /// fixtures): every AI surface then simply does not appear.
    var aiClient: PlumbV1Client? {
        (self as? PlumbClientShellBackend).map { PlumbV1Client(transport: $0.client) }
    }
}

/// The AI readings of the findings shown on one screen: one per finding and task, made when first asked for and kept
/// while the screen lives, so moving between findings never asks twice.
@MainActor
final class AIJudgingStore {
    private let source: (any AIReadingSource)?
    private let repoID: String
    private var models: [String: AIJudgingModel] = [:]

    init(source: (any AIReadingSource)?, repoID: String) {
        self.source = source
        self.repoID = repoID
    }

    /// The adjudication of a duplicate or contradiction finding; nil for any other finding or with no daemon.
    func judging(findingID: String, ruleID: String) -> AIJudgingModel? {
        guard let task = AIJudgingTask.task(forRule: ruleID) else { return nil }
        return model(findingID, task)
    }

    /// The drafted fix prompt of a finding (every finding that offers "Copy for an AI Agent").
    func fixPrompt(findingID: String) -> AIJudgingModel? { model(findingID, .fixPromptDraft) }

    /// The drafted prompt when one is ready now; copying never waits for it.
    func draft(findingID: String) -> AIDraftedPrompt? { models["\(findingID)|fix.prompt.draft"]?.draft }

    private func model(_ id: String, _ task: AITask) -> AIJudgingModel? {
        guard let source else { return nil }
        let key = "\(id)|\(task.rawValue)"
        if let m = models[key] { return m }
        let m = AIJudgingModel(source: source, repoID: repoID, findingID: id, task: task)
        models[key] = m
        return m
    }
}

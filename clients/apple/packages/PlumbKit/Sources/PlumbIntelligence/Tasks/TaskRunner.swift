import Foundation
import FoundationModels
import PlumbClient

/// How one job ended, ready for `ai.job.complete`.
public struct AIJobOutcome: Hashable, Sendable {
    public var status: AIResultStatus
    public var output: AIOutput?
    /// Why not ok, in a few words.
    public var skipReason: String?
    /// Put the job back in the queue (a temporary failure) instead of storing a result.
    public var retry: Bool
    /// The model asked to be left alone for a while (rate limited, busy, assets unavailable).
    public var backOff: Bool
    public var tokensIn: Int64?
    public var tokensOut: Int64?
    public var durationMS: Int64?

    public init(
        status: AIResultStatus, output: AIOutput? = nil, skipReason: String? = nil, retry: Bool = false,
        backOff: Bool = false, tokensIn: Int64? = nil, tokensOut: Int64? = nil, durationMS: Int64? = nil
    ) {
        self.status = status
        self.output = output
        self.skipReason = skipReason
        self.retry = retry
        self.backOff = backOff
        self.tokensIn = tokensIn
        self.tokensOut = tokensOut
        self.durationMS = durationMS
    }
}

/// Runs one offered job to an outcome. Cancelling the calling task stops it; it then throws `CancellationError`.
public protocol AIJobRunner: Sendable {
    /// `heartbeat` is called before every model call so the worker can keep the job's lease.
    func run(_ job: AIJobOffer, heartbeat: @escaping @Sendable () async -> Void) async throws -> AIJobOutcome
}

/// The model-independent job logic (APP_DESIGN §11.2): budgets from the runtime context size, chunking, map-reduce,
/// context-overflow halving (at most 3 levels), the guardrail and decoding retries, and the mapping of every model
/// failure to a result status plumbd understands.
struct TaskRunner: AIJobRunner {
    let backend: any LanguageModelBackend
    let prompts: PromptLibrary

    /// Split-in-half levels on context overflow before the job is skipped as too dense.
    static let maxSplitLevels = 3

    init(backend: any LanguageModelBackend = FoundationModelsBackend(), prompts: PromptLibrary = PromptLibrary()) {
        self.backend = backend
        self.prompts = prompts
    }

    func run(_ job: AIJobOffer, heartbeat: @escaping @Sendable () async -> Void) async throws -> AIJobOutcome {
        let started = ContinuousClock.now
        guard let prompt = prompts.prompt(job.task, version: Int(job.promptVersion)) else {
            return AIJobOutcome(status: .skipped, skipReason: "This version of Plumb can't run this task yet.")
        }
        if let lang = LanguageCheck.dominantLanguage(of: job.input.evidence.prefix(40).map(\.text).joined(separator: " ")),
           !backend.supportsLanguage(lang) {
            return AIJobOutcome(status: .skipped, skipReason: "The on-device model doesn't read this language.")
        }
        var call = Call(job: job, instructions: prompt.instructions, backend: backend, heartbeat: heartbeat,
                        budget: TokenBudget(contextSize: backend.contextSize))
        var outcome: AIJobOutcome
        do {
            let output = try await call.output()
            outcome = AIJobOutcome(status: .ok, output: output)
        } catch let failure as ModelFailure {
            outcome = Self.outcome(for: failure)
        }
        outcome.tokensIn = call.tokensIn
        outcome.durationMS = Int64((ContinuousClock.now - started) / .milliseconds(1))
        return outcome
    }

    /// The result status of a failure that survived the retries.
    static func outcome(for failure: ModelFailure) -> AIJobOutcome {
        switch failure {
        case .contextOverflow:
            AIJobOutcome(status: .contextOverflow, skipReason: "Too long for the on-device model, even split up.")
        case .guardrail:
            AIJobOutcome(status: .guardrail, skipReason: "The on-device model's safety rules stopped it.")
        case .refusal:
            AIJobOutcome(status: .refused, skipReason: "The on-device model declined.")
        case .unsupportedLanguage:
            AIJobOutcome(status: .skipped, skipReason: "The on-device model doesn't read this language.")
        case .rateLimited, .busy, .assetsUnavailable:
            AIJobOutcome(status: .unavailable, skipReason: "The on-device model was busy.", retry: true, backOff: true)
        case .decoding:
            AIJobOutcome(status: .failed, skipReason: "The on-device model's answer couldn't be read.")
        case let .other(what):
            AIJobOutcome(status: .failed, skipReason: "The on-device model failed (\(what)).")
        }
    }
}

/// One job's calls. A struct so the token tally stays local to the job.
private struct Call {
    let job: AIJobOffer
    let instructions: String
    let backend: any LanguageModelBackend
    let heartbeat: @Sendable () async -> Void
    let budget: TokenBudget
    private(set) var tokensIn: Int64?

    init(job: AIJobOffer, instructions: String, backend: any LanguageModelBackend,
         heartbeat: @escaping @Sendable () async -> Void, budget: TokenBudget) {
        self.job = job
        self.instructions = instructions
        self.backend = backend
        self.heartbeat = heartbeat
        self.budget = budget
    }

    var input: AIJobInput { job.input }

    /// Transformation-only tasks may retry a guardrail violation with permissive guardrails; judgements never do.
    var transformation: Bool { job.task == .docSummarize || job.task == .changeExplain }

    mutating func output() async throws -> AIOutput {
        switch job.task {
        case .docSummarize: return AIOutput(summary: try await summary())
        case .changeExplain: return AIOutput(change: try await change())
        case .answerCite: return AIOutput(answer: try await whole(FMCitedAnswer.self).wire)
        case .duplicateAdjudicate: return AIOutput(duplicate: try await whole(FMDuplicateAdjudication.self).wire)
        case .contradictionCheck: return AIOutput(contradiction: try await whole(FMContradictionCheck.self).wire)
        case .fixPromptDraft: return AIOutput(fixPrompt: try await whole(FMFixPromptDraft.self).wire)
        default: throw ModelFailure.other("unknown task \(job.task.rawValue)")
        }
    }

    // MARK: Map-reduce tasks

    /// doc.summarize: one call when the document fits; otherwise one summary per part (each told the previous part's
    /// one-liner), then a reduce over the one-liners only. Key sentences come from the parts, a few from each.
    mutating func summary() async throws -> AIDocSummary {
        let chunks = EvidenceChunker.chunks(input.evidence, budget: budget.input)
        var parts: [FMDocSummary] = []
        for chunk in chunks {
            let previous = parts.last?.oneLiner
            parts += try await mapped(FMDocSummary.self, chunk, level: 0, digest: previous)
        }
        guard parts.count > 1 else {
            guard let only = parts.first else { throw ModelFailure.other("no evidence") }
            return only.wire
        }
        let reduce = try await generate(FMSummaryReduce.self, prompt: PromptBuilder.reducePrompt(input, digests: parts.map(\.oneLiner)))
        return AIDocSummary(oneLiner: reduce.oneLiner, abstract: reduce.abstract.isEmpty ? nil : reduce.abstract,
                            keySentences: Self.roundRobin(parts.map(\.keySentences), limit: 5).map(Int64.init))
    }

    /// change.explain: one call per part (old and new kept side by side), changes merged in order, cosmetic ones
    /// dropped first when there are more than six.
    mutating func change() async throws -> AIChangeExplanation {
        let chunks = EvidenceChunker.chunks(input.evidence, budget: budget.input)
        var changes: [FMConceptChange] = []
        for chunk in chunks {
            for part in try await mapped(FMChangeExplanation.self, chunk, level: 0, digest: nil) {
                changes += part.changes
            }
        }
        if changes.count > 6 {
            let meaningful = changes.filter { $0.kind != .cosmetic }
            changes = Array((meaningful + changes.filter { $0.kind == .cosmetic }).prefix(6))
        }
        return AIChangeExplanation(changes: changes.map(\.wire))
    }

    /// One part's call; on context overflow, the part split in half (and again, up to 3 levels).
    private mutating func mapped<T: Generable>(
        _ type: T.Type, _ chunk: EvidenceChunk, level: Int, digest: String?
    ) async throws -> [T] {
        do {
            let prompt = PromptBuilder.prompt(input, chunk: chunk, digest: digest, budget: budget)
            return [try await generate(type, prompt: prompt)]
        } catch ModelFailure.contextOverflow where level < TaskRunner.maxSplitLevels && chunk.positions.count > 1 {
            var out: [T] = []
            for half in EvidenceChunker.halve(chunk, evidence: input.evidence) {
                out += try await mapped(type, half, level: level + 1, digest: digest)
            }
            return out
        }
    }

    // MARK: Whole-evidence tasks

    /// answer.cite, the adjudications and fix prompts answer from all their evidence at once: as much as fits, and on
    /// context overflow half as much (up to 3 levels).
    private mutating func whole<T: Generable>(_ type: T.Type) async throws -> T {
        var share = budget.input
        for level in 0...TaskRunner.maxSplitLevels {
            let chunk = EvidenceChunker.fit(input.evidence, budget: share)
            do {
                return try await generate(type, prompt: PromptBuilder.prompt(input, chunk: chunk, digest: nil, budget: budget))
            } catch ModelFailure.contextOverflow where level < TaskRunner.maxSplitLevels {
                share /= 2
            }
        }
        throw ModelFailure.contextOverflow
    }

    // MARK: One call

    /// One model call with the §11.2 retries: a decoding failure once; a guardrail violation once with permissive
    /// guardrails, for transformation tasks only.
    private mutating func generate<T: Generable>(_ type: T.Type, prompt: String) async throws -> T {
        try Task.checkCancellation()
        await heartbeat()
        if let n = await backend.tokenCount(instructions + "\n" + prompt) {
            tokensIn = (tokensIn ?? 0) + Int64(n)
        }
        var guardrail = GuardrailMode.standard
        var decodingRetried = false
        while true {
            do {
                return try await backend.generate(type, instructions: instructions, prompt: prompt,
                                                  guardrail: guardrail, maxTokens: budget.output)
            } catch ModelFailure.decoding where !decodingRetried {
                decodingRetried = true
            } catch ModelFailure.guardrail where transformation && guardrail == .standard {
                guardrail = .permissive
            }
            try Task.checkCancellation()
        }
    }

    /// Up to `limit` items taken one from each list in turn, without repeats.
    static func roundRobin(_ lists: [[Int]], limit: Int) -> [Int] {
        var out: [Int] = []
        var i = 0
        while out.count < limit, lists.contains(where: { $0.count > i }) {
            for list in lists where list.count > i && out.count < limit && !out.contains(list[i]) {
                out.append(list[i])
            }
            i += 1
        }
        return out
    }
}

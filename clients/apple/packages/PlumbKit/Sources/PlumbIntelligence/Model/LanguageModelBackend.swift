import Foundation
import FoundationModels
import NaturalLanguage

/// Which guardrails a call runs under (APP_DESIGN §11.2): `.standard` first; transformation-only tasks retry once with
/// `.permissive` after a guardrail violation; judgement tasks never do.
enum GuardrailMode: Hashable, Sendable {
    case standard
    case permissive
}

/// Why one model call failed, independent of the SDK's error type (so the task logic is testable without a model).
enum ModelFailure: Error, Hashable, Sendable {
    case contextOverflow
    case guardrail
    case decoding
    case rateLimited
    case assetsUnavailable
    case refusal
    case unsupportedLanguage
    case busy
    case other(String)
}

/// The model as the task runner sees it: one fresh session per call, greedy sampling, a response-token cap.
protocol LanguageModelBackend: Sendable {
    /// The context window, read at runtime (never assumed).
    var contextSize: Int { get }
    /// The model's own token count (macOS 26.4+); nil where it can't count, and the caller estimates.
    func tokenCount(_ text: String) async -> Int?
    /// Whether the model handles text in this BCP-47 language.
    func supportsLanguage(_ code: String) -> Bool
    /// One call in a fresh `LanguageModelSession`; throws `ModelFailure` or `CancellationError`.
    func generate<T: Generable>(
        _ type: T.Type, instructions: String, prompt: String, guardrail: GuardrailMode, maxTokens: Int
    ) async throws -> T
}

/// Apple's on-device system model (FoundationModels).
struct FoundationModelsBackend: LanguageModelBackend {
    var contextSize: Int { SystemLanguageModel.default.contextSize }

    func tokenCount(_ text: String) async -> Int? {
        if #available(macOS 26.4, iOS 26.4, *) {
            return try? await SystemLanguageModel.default.tokenCount(for: text)
        }
        return nil
    }

    func supportsLanguage(_ code: String) -> Bool {
        SystemLanguageModel.default.supportsLocale(Locale(identifier: code))
    }

    func generate<T: Generable>(
        _ type: T.Type, instructions: String, prompt: String, guardrail: GuardrailMode, maxTokens: Int
    ) async throws -> T {
        let model = switch guardrail {
        case .standard: SystemLanguageModel.default
        case .permissive: SystemLanguageModel(useCase: .general, guardrails: .permissiveContentTransformations)
        }
        // One fresh session per work item: no transcript carries over, so injected text can't persist (§11.2).
        let session = LanguageModelSession(model: model, instructions: instructions)
        let options = GenerationOptions(sampling: .greedy, temperature: nil, maximumResponseTokens: maxTokens)
        do {
            return try await session.respond(to: prompt, generating: type, includeSchemaInPrompt: true, options: options).content
        } catch let error as LanguageModelSession.GenerationError {
            throw Self.failure(error)
        }
    }

    /// The 26.x mapping; error cases added by later SDKs land in `.other` until they are mapped here.
    static func failure(_ error: LanguageModelSession.GenerationError) -> ModelFailure {
        switch error {
        case .exceededContextWindowSize: .contextOverflow
        case .guardrailViolation: .guardrail
        case .decodingFailure: .decoding
        case .rateLimited: .rateLimited
        case .assetsUnavailable: .assetsUnavailable
        case .refusal: .refusal
        case .unsupportedLanguageOrLocale: .unsupportedLanguage
        case .concurrentRequests: .busy
        case .unsupportedGuide: .other("unsupported schema guide")
        @unknown default: .other("model error")
        }
    }
}

/// The dominant language of a text, when NaturalLanguage is sure of it (§11.2: skip what the model can't read).
enum LanguageCheck {
    static func dominantLanguage(of text: String, confidence: Double = 0.8) -> String? {
        let recognizer = NLLanguageRecognizer()
        recognizer.processString(String(text.prefix(4000)))
        guard let best = recognizer.languageHypotheses(withMaximum: 1).first, best.value >= confidence else { return nil }
        return best.key.rawValue
    }
}

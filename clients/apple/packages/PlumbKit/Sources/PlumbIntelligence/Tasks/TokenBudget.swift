import Foundation

/// How one work item spends the model's context window (APP_DESIGN §11.2): every budget is a fraction of the
/// window `contextSize` reports at runtime, never a fixed number.
///
/// instructions 6% · schema 10% · input content 55% · output reserve 18% (enforced by `maximumResponseTokens`) ·
/// safety margin 10%. Tools take nothing: no v1 task uses one.
public struct TokenBudget: Hashable, Sendable {
    /// The window used when the model reports none (below 26.4 `contextSize` may be missing; §11.2 says 4,096).
    public static let fallbackContextSize = 4096

    public let contextSize: Int

    public init(contextSize: Int) {
        self.contextSize = contextSize > 0 ? contextSize : Self.fallbackContextSize
    }

    public var instructions: Int { contextSize * 6 / 100 }
    public var schema: Int { contextSize * 10 / 100 }
    /// The evidence and question one call may carry.
    public var input: Int { contextSize * 55 / 100 }
    /// `GenerationOptions.maximumResponseTokens`.
    public var output: Int { contextSize * 18 / 100 }
    public var safetyMargin: Int { contextSize * 10 / 100 }

    /// The heuristic token count where the model can't count (below macOS 26.4): Latin text `utf8 bytes / 3.2`, CJK
    /// one token per scalar, plus 10%.
    public static func estimate(_ text: String) -> Int {
        var latinBytes = 0
        var cjk = 0
        for scalar in text.unicodeScalars {
            if isCJK(scalar) { cjk += 1 } else { latinBytes += String(scalar).utf8.count }
        }
        let raw = Double(latinBytes) / 3.2 + Double(cjk)
        return Int((raw * 1.1).rounded(.up))
    }

    private static func isCJK(_ s: Unicode.Scalar) -> Bool {
        switch s.value {
        case 0x3040...0x30FF, 0x3400...0x4DBF, 0x4E00...0x9FFF, 0xAC00...0xD7AF, 0xF900...0xFAFF, 0x20000...0x2FA1F: true
        default: false
        }
    }
}

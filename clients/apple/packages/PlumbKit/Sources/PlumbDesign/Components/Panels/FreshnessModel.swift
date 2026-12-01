import Foundation

/// What a line of the "Why" list is made of. `age` is the `P_age` penalty, which is always listed, even when small.
public enum FreshnessContributionKind: String, CaseIterable, Sendable, Hashable {
    case drift, missingSymbol, brokenLink, changedSections, age, other
    /// A model's suspicion: listed, dashed, and never scored.
    case aiSignal
}

/// One signed line of the freshness breakdown (APP_DESIGN §5.7.4): "−22.0  8 of 11 dependencies changed ...".
public struct FreshnessContribution: Sendable, Hashable, Identifiable {
    public var id: String
    public var kind: FreshnessContributionKind
    /// The signed points this line moves the score by (negative penalties). Always 0 for an AI signal.
    public var points: Double
    public var text: String

    public init(id: String, kind: FreshnessContributionKind, points: Double, text: String) {
        self.id = id
        self.kind = kind
        self.points = kind == .aiSignal ? 0 : points
        self.text = text
    }

    public var isAISignal: Bool { kind == .aiSignal }

    /// "−22.0"; an AI signal always shows "0.0".
    public var pointsText: String { PanelText.signed(points) }

    /// "−22.0. 8 of 11 dependencies changed" or "Model suspects an outdated section. Not scored."
    public var spokenLabel: String {
        if isAISignal {
            return [text, PanelText.string("why.notScored", "not scored")].joined(separator: ". ")
        }
        return [pointsText.replacingOccurrences(of: "\u{2212}", with: "-"), text].joined(separator: ". ")
    }
}

/// The monitoring line: what keeps watching this document, with the band of the thing watched.
public struct FreshnessMonitoring: Sendable, Hashable {
    public var text: String
    public var band: DSFreshnessBand

    public init(text: String, band: DSFreshnessBand) {
        self.text = text
        self.band = band
    }
}

/// Everything the freshness popover shows. The score is never stored: it is derived from the contributions, so the
/// number the popover prints is always the sum of the lines above it (100 − 22 − 15 − 3 − 2.5 − 0.9 = 56.6 → 57).
public struct FreshnessPopoverModel: Sendable, Hashable {
    /// The score before any penalty.
    public static let baseline = 100.0

    public var band: DSFreshnessBand
    /// The one-sentence explanation of what freshness measures.
    public var explanation: String
    /// "modified 3 weeks ago".
    public var ageText: String
    public var validity: DSValidity
    /// "Evidence broken · 1 referenced symbol is missing (last verified a83f21d · 13 Nov)".
    public var validityText: String
    /// The signals behind the number, in the order the engine ranked them.
    public var contributions: [FreshnessContribution]
    public var monitoring: FreshnessMonitoring?
    /// The score the engine reported, when it reported one: only compared against the sum, never displayed.
    public var reportedScore: Int?

    public init(
        band: DSFreshnessBand,
        explanation: String,
        ageText: String,
        validity: DSValidity,
        validityText: String,
        contributions: [FreshnessContribution],
        monitoring: FreshnessMonitoring? = nil,
        reportedScore: Int? = nil
    ) {
        self.band = band
        self.explanation = explanation
        self.ageText = ageText
        self.validity = validity
        self.validityText = validityText
        self.contributions = contributions
        self.monitoring = monitoring
        self.reportedScore = reportedScore
    }

    /// 100 plus every scored line, clamped to 0...100, unrounded.
    public var exactScore: Double {
        let total = Self.baseline + contributions.filter { !$0.isAISignal }.reduce(0) { $0 + $1.points }
        return min(Self.baseline, max(0, total))
    }

    /// The score shown after "Why" and next to the band word: the exact sum, rounded half up (56.6 → 57, 41.6 → 42).
    public var score: Int { Int(exactScore.rounded(.toNearestOrAwayFromZero)) }

    /// Unknown and Exempt have nothing measured, so there is no number to show.
    public var showsScore: Bool { band != .unknown && band != .exempt }

    /// False when the engine's own number is not the rounded sum of the lines: the popover still shows the sum.
    public var agreesWithReportedScore: Bool { reportedScore.map { $0 == score } ?? true }

    /// `P_age` is always listed, even when small; a breakdown without it is incomplete.
    public var listsAge: Bool { contributions.contains { $0.kind == .age } }

    public var scoredContributions: [FreshnessContribution] { contributions.filter { !$0.isAISignal } }
    public var aiSignals: [FreshnessContribution] { contributions.filter(\.isAISignal) }

    /// "May be out of date. Score 57 of 100." plus the explanation: the popover's accessibility summary.
    public var spokenSummary: String {
        band.spokenLabel(reason: explanation, score: showsScore ? score : nil)
    }
}

/// The popover's optional actions: only the ones supplied render.
public struct FreshnessPopoverActions {
    public var markHistorical: (() -> Void)?
    public var verify: (() -> Void)?

    public init(markHistorical: (() -> Void)? = nil, verify: (() -> Void)? = nil) {
        self.markHistorical = markHistorical
        self.verify = verify
    }

    /// False when neither action was supplied: the popover then shows no action row.
    var hasAny: Bool { markHistorical != nil || verify != nil }
}

import SwiftUI

/// A finding's lifecycle state, shown as the pill in the card header.
public enum FindingCardState: String, CaseIterable, Sendable, Hashable {
    case confirmed, suspected, historical, intentional, dismissed, verified, resolved

    public var word: String {
        switch self {
        case .confirmed: CompositeText.string("finding.state.confirmed", "Checked")
        case .suspected: CompositeText.string("finding.state.suspected", "Possible")
        case .historical: CompositeText.string("finding.state.historical", "History")
        case .intentional: CompositeText.string("finding.state.intentional", "Intentional")
        case .dismissed: CompositeText.string("finding.state.dismissed", "Dismissed")
        case .verified: CompositeText.string("finding.state.verified", "Verified")
        case .resolved: CompositeText.string("finding.state.resolved", "Fixed")
        }
    }

    /// What the word means, for the tooltip: who or what checked, in everyday words (design/copy/finding-cards.md).
    public var help: String {
        switch self {
        case .confirmed: CompositeText.string("finding.state.confirmed.help", "Plumb checked this directly in your files, or you confirmed it. It is not a guess.")
        case .suspected: CompositeText.string("finding.state.suspected.help", "Plumb suspects this is a problem but could not check it directly. Take a look before acting on it.")
        case .historical: CompositeText.string("finding.state.historical.help", "You marked this as describing the past, so it is no longer treated as a mistake.")
        case .intentional: CompositeText.string("finding.state.intentional.help", "You marked this as on purpose. Plumb stays quiet about it until the text changes.")
        case .dismissed: CompositeText.string("finding.state.dismissed.help", "You decided this is not worth your time. It stays hidden unless the evidence changes materially.")
        case .verified: CompositeText.string("finding.state.verified.help", "You checked this and it is correct. Plumb reopens it if what it relies on changes.")
        case .resolved: CompositeText.string("finding.state.resolved.help", "The problem is gone. Plumb noticed by itself.")
        }
    }

    var symbol: DS.Symbol.FindingState {
        switch self {
        case .confirmed: .confirmed
        case .suspected: .suspected
        case .historical: .historical
        case .intentional: .intentional
        case .dismissed: .dismissed
        case .verified: .verified
        case .resolved: .resolved
        }
    }

    /// Intentional, historical and verified findings render as one line; dismissed ones sit behind "Show n dismissed"
    /// and also render as one muted line once shown.
    var collapsesByDefault: Bool {
        switch self {
        case .intentional, .historical, .verified, .dismissed: true
        case .confirmed, .suspected, .resolved: false
        }
    }
}

/// A reference the finding cites. The chip's tap is the card's `openEvidence` closure.
public struct FindingEvidence: Sendable, Hashable, Identifiable {
    public var kind: EvidenceKind
    public var text: String
    public var changedSinceVerification: Bool
    public var id: String { "\(kind.rawValue):\(text)" }

    public init(_ kind: EvidenceKind, _ text: String, changedSinceVerification: Bool = false) {
        self.kind = kind
        self.text = text
        self.changedSinceVerification = changedSinceVerification
    }
}

/// Up to three lines of the cited text and the span within them that the finding is about.
public struct FindingSnippet: Sendable, Hashable {
    /// Where the cited span sits: a line index into `lines` and a character range within that line.
    public struct Span: Sendable, Hashable {
        public var line: Int
        public var characters: Range<Int>

        public init(line: Int, characters: Range<Int>) {
            self.line = line
            self.characters = characters
        }
    }

    public static let maxLines = 3

    public var firstLineNumber: Int
    public var lines: [String]
    public var span: Span?

    public init(firstLineNumber: Int, lines: [String], span: Span? = nil) {
        self.firstLineNumber = firstLineNumber
        self.lines = Array(lines.prefix(Self.maxLines))
        self.span = span
    }

    /// One line with the cited span tinted (15% of the severity colour in the card).
    func attributed(line index: Int, tint: Color) -> AttributedString {
        var text = AttributedString(lines[index])
        guard let span, span.line == index else { return text }
        let characters = text.characters
        let count = characters.count
        let lower = min(max(span.characters.lowerBound, 0), count)
        let upper = min(max(span.characters.upperBound, lower), count)
        guard lower < upper else { return text }
        let start = characters.index(characters.startIndex, offsetBy: lower)
        let end = characters.index(characters.startIndex, offsetBy: upper)
        text[start ..< end].backgroundColor = tint.opacity(0.15)
        return text
    }
}

/// What a finding card shows (APP_DESIGN §5.7.5).
public struct FindingCardModel: Sendable, Hashable {
    public var severity: DSSeverity
    public var state: FindingCardState
    public var title: String
    public var description: String
    public var evidence: [FindingEvidence]
    public var snippet: FindingSnippet?
    public var detectedAt: Date
    /// Non-nil when a model raised this finding: dashed hypothesis border and bar, HypothesisMark, "Possibly".
    public var hypothesis: HypothesisSource?
    /// A note the user attached (not a repository change): adds the footnote.
    public var isAnnotation: Bool

    public init(
        severity: DSSeverity,
        state: FindingCardState = .confirmed,
        title: String,
        description: String,
        evidence: [FindingEvidence] = [],
        snippet: FindingSnippet? = nil,
        detectedAt: Date,
        hypothesis: HypothesisSource? = nil,
        isAnnotation: Bool = false
    ) {
        self.severity = severity
        self.state = state
        self.title = title
        self.description = description
        self.evidence = evidence
        self.snippet = snippet
        self.detectedAt = detectedAt
        self.hypothesis = hypothesis
        self.isAnnotation = isAnnotation
    }

    public var isAI: Bool { hypothesis != nil }
    /// Drawn in the hypothesis grammar: AI-raised, or a suspected state.
    public var isSuspected: Bool { isAI || state == .suspected }

    /// An AI finding with zero evidence chips is never rendered (the engine cannot emit one).
    public var isRenderable: Bool { !(isAI && evidence.isEmpty) }

    /// The description as shown: a suspected or AI finding starts with "Possibly".
    public var shownDescription: String {
        guard isSuspected else { return description }
        let prefix = CompositeText.string("finding.possibly.word", "Possibly")
        if description.lowercased().hasPrefix(prefix.lowercased()) { return description }
        var rest = description
        if let first = rest.first, first.isUppercase, rest.dropFirst().first?.isLowercase ?? false {
            rest = first.lowercased() + rest.dropFirst()
        }
        return String(format: CompositeText.string("finding.possibly", "Possibly %@"), rest)
    }

    public func spokenLabel(now: Date) -> String {
        let count = evidence.count
        return CompositeText.sentence([
            severity.spokenLabel(),
            state.word.lowercased(),
            isAI ? hypothesis.map { BasisText.hypothesisAccessibility(model: $0.model) } : nil,
            title,
            shownDescription,
            count > 0 ? String(localized: "finding.a11y.evidence \(count)", table: "Composites", bundle: .module) : nil,
            String(format: CompositeText.string("finding.detected", "Found %@"), DocumentAge(from: detectedAt, to: now).inWords),
        ])
    }
}

/// The footer actions: only the ones supplied render (the engine's rules decide which apply).
public struct FindingCardActions {
    public var open: (() -> Void)?
    public var copyFixPrompt: (() -> Void)?
    public var markIntentional: (() -> Void)?
    public var dismiss: (() -> Void)?

    public init(
        open: (() -> Void)? = nil,
        copyFixPrompt: (() -> Void)? = nil,
        markIntentional: (() -> Void)? = nil,
        dismiss: (() -> Void)? = nil
    ) {
        self.open = open
        self.copyFixPrompt = copyFixPrompt
        self.markIntentional = markIntentional
        self.dismiss = dismiss
    }

    /// Titles, tooltips and actions in footer order for the actions that were supplied.
    var supplied: [(title: String, help: String, run: () -> Void)] { supplied(wording: .current()) }

    func supplied(wording: DSWording) -> [(title: String, help: String, run: () -> Void)] {
        var items: [(String, String, () -> Void)] = []
        if let open {
            items.append((
                CompositeText.string("finding.open", "Show in document"),
                CompositeText.string("finding.open.help", "Opens the document at the line this is about."), open
            ))
        }
        if let copyFixPrompt {
            // One copy command, one name (pp-19): "Copy for an AI Assistant" for a reader, "Copy for an AI Agent" for a developer.
            let plain = wording == .plain
            items.append((
                plain ? CompositeText.string("finding.copyFix.plain", "Copy for an AI Assistant") : CompositeText.string("finding.copyFix", "Copy for an AI Agent"),
                plain
                    ? CompositeText.string("finding.copyFix.help.plain", "Copies written instructions for fixing this. Paste them into your AI assistant.")
                    : CompositeText.string("finding.copyFix.help", "Copies written instructions for fixing this. Paste them into Claude Code or another AI agent."),
                copyFixPrompt
            ))
        }
        if let markIntentional {
            items.append((
                CompositeText.string("finding.intentional", "Mark intentional…"),
                wording == .plain
                    ? CompositeText.string("finding.intentional.help.plain", "This is on purpose. The card closes, and any reason you add is shown to AI assistants.")
                    : CompositeText.string("finding.intentional.help", "This is on purpose. The card closes, and any reason you add is shown to AI agents."),
                markIntentional
            ))
        }
        if let dismiss {
            items.append((
                CompositeText.string("finding.dismiss", "Dismiss"),
                CompositeText.string("finding.dismiss.help", "Not worth your time. The card is hidden and comes back only if the evidence changes materially."),
                dismiss
            ))
        }
        return items
    }
}

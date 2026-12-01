import Foundation
import PlumbClient

/// A link to a missing file that plumbd has a likely match for (b2-41: `LinkResolution.probable`). Pure decisions the
/// text view, the style and VoiceOver share.
public enum ReaderLinkProbable {
    /// At or above this the guess is shown as a dotted link and a click opens it; below it a click shows the choices.
    /// Mirrors the ranker's high-confidence line (decisions/b2-41-probable-link.md).
    public static let highConfidence = 0.75

    /// The id of the popover that shows the choices (one at a time).
    public static let popoverID = "link.probable"

    /// What the click does for a suggestion.
    public static func isHighConfidence(_ suggestion: LinkSuggestion) -> Bool {
        suggestion.confidence >= highConfidence
    }

    /// The likely file for a broken link, when there is one.
    public static func suggestion(for link: LinkTarget) -> LinkSuggestion? {
        guard link.kind != .image, link.livingReference == .broken else { return nil }
        return link.resolution.probable
    }

    /// The link as written, for the popover heading.
    public static func written(_ link: LinkTarget) -> String {
        link.rawTarget.isEmpty ? (link.resolution.path ?? "") : link.rawTarget
    }

    /// VoiceOver: "Link not found. Probably <path>. Actions available."
    public static func accessibilityLabel(_ suggestion: LinkSuggestion) -> String {
        String(format: ReaderLinkText.string("probable.label"), suggestion.path)
    }
}

/// Why the host is being asked about a probable link.
public enum ReaderProbableRequest: Sendable {
    /// A click or Return on it: a sure guess opens, an unsure one shows the choices.
    case click
    /// The pointer rested on it (as long as a tooltip takes): the choices, never an open.
    case hover
    /// VoiceOver's "Open <path>" action.
    case openProbable
    /// VoiceOver's "Show choices" action.
    case showChoices
}

import Foundation
import PlumbClient

/// What the Today screen's controls do. Plain closures with no-op defaults: the live host fills them from the models,
/// the snapshots leave them empty.
struct TodayScreenActions {
    var focus: (String?) -> Void = { _ in }
    /// The item whose button, swipe or accessibility action fired, and the action.
    var perform: (String, TodayActionKind) -> Void = { _, _ in }
    /// The briefing (b2-47): open an entry on its own, go back, J/K, carry out a plain decision, show the new items.
    var openEntry: (String) -> Void = { _ in }
    var closeEntry: () -> Void = {}
    var step: (Int) -> Void = { _ in }
    var decide: (String, BriefingDecision) -> Void = { _, _ in }
    var showNew: () -> Void = {}
    var toggleChip: (TodayChipKind) -> Void = { _ in }
    /// Nil when the host cannot switch repositories: the filter then only names the current scope.
    var selectRepo: ((String?) -> Void)?
    var reviewNow: (QuietStartBannerData) -> Void = { _ in }
    var dismissBanner: (QuietStartBannerData) -> Void = { _ in }
    var toggleLater: () -> Void = {}
    var toggleResolved: () -> Void = {}
    var acceptOffer: () -> Void = {}
    var dismissOffer: () -> Void = {}
    var undo: () -> Void = {}
    var dismissNotice: () -> Void = {}
    var retry: () -> Void = {}
    /// Try Again on a "checks incomplete" notice: the repository id.
    var retryChecks: (String) -> Void = { _ in }
    var showStaged: () -> Void = {}
    /// Clears the search field (the empty result offers it).
    var clearSearch: () -> Void = {}
    /// A key pressed in the list; true when triage consumed it.
    var keyPress: (TriageKeyPress) -> Bool = { _ in false }
    /// The briefing's AI overview paragraph for the repository shown (nil: no AI reading here, nothing is drawn).
    var narrative: AIReadingModel?
    /// A citation in the overview was chosen: take the person to its source.
    var openSource: (AIEvidenceRef) -> Void = { _ in }
    /// All repositories with AI on: one plain line asking the person to pick a repository for its overview.
    var narrativeNeedsRepo = false
    /// The document and commit an entry's change explanation is about (a changed or new document), else nil.
    var changeOf: (String) -> TodayChangeSubject? = { _ in nil }
}

/// One document in one commit: what "What changed and why" explains on a Today card.
struct TodayChangeSubject: Equatable {
    var repoID: String
    var docUID: String
    var commit: String
}

extension TodayChangeSubject {
    /// The change a card is about: a changed or new document whose evidence names the commit. Findings, proposals and
    /// the rest have no "what changed" to explain.
    static func of(_ item: TodayItem) -> TodayChangeSubject? {
        guard item.kind == .significantChange || item.kind == .newDocument, let doc = item.subject?.docUID else { return nil }
        let lines = [item.strongestEvidence].compactMap { $0 } + item.evidence
        guard let commit = lines.lazy.flatMap(\.evidence).compactMap(\.commit).first(where: { !$0.isEmpty }) else { return nil }
        return TodayChangeSubject(repoID: item.repoID, docUID: doc, commit: commit)
    }
}

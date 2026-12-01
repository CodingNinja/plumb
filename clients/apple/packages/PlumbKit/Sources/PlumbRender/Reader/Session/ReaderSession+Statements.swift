import Foundation

extension ReaderSession {
    /// How many statements on the open page may no longer be true (the list the header's sentence opens). Zero while
    /// the checks are still arriving, so the menu item stays off until there is something to show.
    public var atRiskStatementCount: Int {
        overlaysReady ? ReaderSentenceModel.statements(in: overlays, aiAvailable: aiAvailable).count : 0
    }

    /// Asks the header to open its list of statements that may no longer be true (a menu item or shortcut calls this;
    /// the header answers it once). Does nothing visible when no statement is at risk.
    public func requestStatements() {
        statementsRequest += 1
    }

    /// Shows one at-risk statement in the text: the same scroll, soft tint and find indicator a finding's evidence
    /// gets (`ReaderTextView.showEvidence`), which also respects Reduce Motion and goes when the person moves on. It
    /// reuses the evidence mark instead of drawing a second highlight (pp-10).
    public func showStatementInText(sourceRange: Range<Int>) {
        evidenceRequests += 1
        var focus = EvidenceFocus(
            id: evidenceRequests, target: EvidenceTarget(lineStart: 1), phase: .show, sourceRange: sourceRange, lines: []
        )
        focus.linesRead = true
        evidenceFocus = focus
        updateReadingPosition(sourceOffset: sourceRange.lowerBound)
    }
}

/// One ask to open one finding. `id` makes asking for the same finding twice two requests.
public struct FindingRequest: Hashable, Sendable {
    public var id: Int
    public var findingID: String
}

extension ReaderSession {
    /// Asks the inspector to show one finding: its Findings tab opens with that card chosen, and the lines it points
    /// at are marked in the text (the window opens the inspector; see `ReaderWindowModel.openFinding(id:)`).
    public func requestFinding(_ findingID: String) {
        findingRequestCount += 1
        findingRequest = FindingRequest(id: findingRequestCount, findingID: findingID)
    }

    /// The inspector took the request.
    func takeFindingRequest() -> FindingRequest? {
        defer { findingRequest = nil }
        return findingRequest
    }
}

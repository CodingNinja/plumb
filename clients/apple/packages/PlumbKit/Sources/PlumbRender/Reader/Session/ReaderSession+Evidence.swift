import Foundation
import PlumbClient

/// The span a finding points at, while the reader shows it (decisions/lead-71-evidence-highlight.md). It belongs to
/// the session, not to a view: the Rendered view and the Source view both ask it what to mark, each mapping the
/// source range through its own document.
public struct EvidenceFocus: Equatable, Sendable {
    public enum Phase: Equatable, Sendable {
        /// Waiting for the pages that hold the span (the document arrives page by page).
        case pending
        /// The span is in the document: views mark it.
        case show
        /// The span no longer maps (the text changed): the reader opened at the nearest heading and says so.
        case changed
    }

    /// Increments for every request: a view marks each request once.
    public var id: Int
    public var target: EvidenceTarget
    public var phase: Phase
    /// The target's lines in the raw file, trimmed (UTF-8 offsets); nil when the lines do not exist any more.
    public var sourceRange: Range<Int>?
    /// The raw lines of the target (what the code-block mapping compares the installed text with).
    var lines: [SourceLine]
    /// The raw lines have been read (until then nothing can be decided).
    var linesRead = false

    /// The installed (UTF-16) range of the span in `document`.
    public func renderedRange(in document: RenderDocument) -> Range<Int>? {
        sourceRange.flatMap { EvidenceSpan.renderedRange(for: $0, lines: lines, in: document) }
    }
}

extension ReaderSession {
    /// Opens the reader on a finding's evidence: reads the raw lines it points at, finds them in the document and,
    /// once the document holds them, `evidenceFocus` is `.show` (the view scrolls to the span, tints it and shows the
    /// find indicator). When the lines do not map any more it is `.changed`, and the reading position goes to the
    /// nearest heading before the finding's line (`headingFallback`; a route that names an anchor keeps its anchor).
    /// A read that fails leaves the document as it opened and shows nothing: a failed read says nothing about the text.
    public func focusEvidence(_ target: EvidenceTarget, headingFallback: Bool = true) async {
        evidenceRequests += 1
        let request = evidenceRequests
        evidenceFallsBackToHeading = headingFallback
        evidenceFocus = EvidenceFocus(id: request, target: target, phase: .pending, sourceRange: nil, lines: [])
        guard let loader = panels?.source else { return }
        await loader.load()
        while loader.error == nil, loader.hasMore, Int(loader.items.last?.number ?? 0) < target.lineEnd {
            await loader.loadMore()
        }
        guard request == evidenceRequests, evidenceFocus?.id == request else { return }
        if loader.error != nil {
            evidenceFocus = nil
            return
        }
        let lines = loader.items.filter { Int($0.number) >= target.lineStart && Int($0.number) <= target.lineEnd }
        let current = loader.info.map { $0.contentOid == document?.id.contentOid } ?? true
        let range = current ? EvidenceSpan.sourceRange(for: target, lines: lines) : nil
        evidenceFocus?.lines = lines
        evidenceFocus?.sourceRange = range
        evidenceFocus?.linesRead = true
        if let range {
            updateReadingPosition(sourceOffset: range.lowerBound)
        }
        reconcileEvidence()
    }

    /// The user selected something or scrolled away: the mark goes. A "text changed" note stays until the next request.
    public func clearEvidenceFocus() {
        if evidenceFocus?.phase == .show {
            evidenceFocus = nil
        }
    }

    /// Decides a pending focus against the document as it is now: shown when its text is installed, changed when the
    /// document is complete and still does not hold it. Called whenever the document gains pages.
    func reconcileEvidence() {
        guard var focus = evidenceFocus, focus.phase == .pending, focus.linesRead, let document else { return }
        if focus.renderedRange(in: document) != nil {
            focus.phase = .show
        } else if document.isComplete {
            focus.phase = .changed
            if evidenceFallsBackToHeading, let heading = EvidenceSpan.nearestHeading(toLine: focus.target.lineStart, in: document) {
                updateReadingPosition(sourceOffset: Int(heading.sourceRange.startOffset))
            }
        } else {
            return
        }
        evidenceFocus = focus
    }
}

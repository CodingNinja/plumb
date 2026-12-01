import Foundation
import PlumbClient

/// Where in a document a finding's evidence sits: the lines of the raw file (1-based, inclusive) that caused it, as
/// plumb.v1 gives them (`EvidenceRef.line_start/line_end`, `FindingRow.line`). A document route carries it so the
/// reader can highlight just that span after opening (decisions/lead-71-evidence-highlight.md). The protocol has no
/// column, so the span is whole lines, trimmed of their indentation and trailing blanks when it is drawn.
public struct EvidenceTarget: Codable, Hashable, Sendable {
    /// The finding that asked, for diagnostics and for a later "show the finding" step.
    public var findingID: String?
    /// First line, 1-based.
    public var lineStart: Int
    /// Last line, inclusive; never before `lineStart`.
    public var lineEnd: Int

    public init(findingID: String? = nil, lineStart: Int, lineEnd: Int? = nil) {
        self.findingID = findingID
        let first = max(1, lineStart)
        self.lineStart = first
        self.lineEnd = max(first, lineEnd ?? first)
    }

    /// The evidence of a finding about `subject`: the first chip (strongest line first) that points at lines of the
    /// subject document, else the finding's own `line`. Nil when the protocol names no line in the subject.
    public init?(findingID: String?, subject: DocRef?, line: Int64? = nil, evidence: [EvidenceLine]) {
        let chips = evidence.flatMap(\.evidence)
        let inSubject = chips.first { chip in
            guard let start = chip.lineStart, start >= 1, let subject else { return false }
            return chip.docUID == subject.docUID || chip.path == subject.path
        }
        if let chip = inSubject, let start = chip.lineStart {
            self.init(findingID: findingID, lineStart: Int(start), lineEnd: chip.lineEnd.map(Int.init))
        } else if let line, line >= 1 {
            self.init(findingID: findingID, lineStart: Int(line))
        } else {
            return nil
        }
    }

    /// The evidence of a finding row (its detail's lines too, when read). `subject` is the document the row is shown
    /// for when the row names none (the reader's own Findings tab lists the open document's findings).
    public init?(row: FindingRow, detail: FindingDetail? = nil, subject: DocRef? = nil) {
        let lines = [row.strongestEvidence] + (detail?.evidence ?? [])
        self.init(findingID: row.findingID, subject: row.subject ?? subject, line: row.line, evidence: lines)
    }
}

import Foundation
import PlumbDesign
@testable import PlumbShell
import SwiftUI

/// Hand-built row data and actions for the Today component tests.
enum TodayComponentFixtures {
    static let base = ShellSnapshot.now

    static func document(_ path: String, title: String? = nil, authority: DSAuthority? = nil) -> DocumentData {
        DocumentData(docUID: "d_\(path)", path: path, title: title, authority: authority)
    }

    static func row(
        _ id: String,
        kind: TodayItemKindPresentation = .newDocument,
        title: String,
        repo: String = "orbit-api",
        severity: DSSeverity? = nil,
        evidence: EvidenceLineData? = nil,
        unread: Bool = true,
        resolving: Bool = false,
        thinking: Bool = false,
        role: TodayRowData.Role = .ungrouped,
        age: TimeInterval = 3 * 3600
    ) -> TodayRowData {
        TodayRowData(
            id: id,
            kind: kind,
            role: role,
            repoName: repo,
            title: title,
            subject: nil,
            document: nil,
            severity: severity,
            label: nil,
            strongestEvidence: evidence,
            createdAt: base.addingTimeInterval(-age),
            isUnread: unread,
            isResolving: resolving,
            isThinking: thinking
        )
    }

    static func actions(_ kinds: [TodayActionKind]) -> [TodayActionData] {
        kinds.map { TodayActionData(kind: $0, title: title($0), keycap: $0.keycap) }
    }

    private static func title(_ kind: TodayActionKind) -> LocalizedStringResource {
        switch kind {
        case .confirm: ShellText.triage("triage.action.confirm")
        case .verifiedCorrect: ShellText.triage("triage.action.verified_correct")
        case .historical: ShellText.triage("triage.action.historical")
        case .intentional: ShellText.triage("triage.action.intentional")
        case .dismiss: ShellText.triage("triage.action.dismiss")
        case .suspected: ShellText.triage("triage.action.suspected")
        case .fixPrompt: ShellText.triage("triage.action.fix_prompt")
        case .keep: ShellText.triage("triage.action.keep")
        case .markWorkingNotes: ShellText.triage("triage.action.mark_working_notes")
        case .markSupersededBy: ShellText.triage("triage.action.mark_superseded_by")
        case .archiveCandidate: ShellText.triage("triage.action.archive_candidate")
        case .markSessionReviewed: ShellText.triage("triage.action.mark_session_reviewed")
        case .markDocHistorical: ShellText.triage("triage.action.mark_doc_historical")
        case .findingOnly: ShellText.triage("triage.action.finding_only")
        case .done: ShellText.triage("triage.action.done")
        case .snooze: ShellText.triage("triage.action.snooze")
        }
    }
}

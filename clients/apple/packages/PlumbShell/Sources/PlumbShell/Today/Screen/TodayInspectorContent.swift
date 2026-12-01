import PlumbDesign
import SwiftUI

/// The inspector's content for the focused item (APP_DESIGN 4.2: Today has no prominent action): the subject and its
/// authority, who created it and where, and the finding's state with its evidence count. The window root presents it
/// in the trailing inspector column when it gives Today one (handoffs/m7a2-04.md, Needs).
struct TodayInspectorContent: View {
    let card: TodayCardData?
    let extras: TodayCardExtras
    @AppStorage(ProfileDefaults.key) private var profileRaw = UserProfile.fallback.rawValue

    var body: some View {
        if let card {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                InspectorSection(InspectorSectionKind.authority.title) {
                    InspectorRow(TodayScreenText.string(ShellText.screen("screen.inspector.subject")), card.row.subject ?? card.row.title)
                    if let authority = card.row.document?.authority {
                        InspectorRow(TodayScreenText.string(ShellText.screen("screen.inspector.authority"))) {
                            DSAuthorityBadge(authority)
                        }
                    }
                }
                InspectorSection(InspectorSectionKind.provenance.title) {
                    InspectorRow(TodayScreenText.string(ShellText.screen("screen.inspector.repo")), card.row.repoName)
                    if let actor = extras.actorName {
                        InspectorRow(TodayScreenText.string(ShellText.screen("screen.inspector.actor")), actor)
                    }
                    if let branch = extras.branch {
                        InspectorRow(TodayScreenText.string(ShellText.screen("screen.inspector.branch")), branch)
                    }
                }
                InspectorSection(InspectorSectionKind.findings.title(
                    findingsPageName: PageNames.register(profile: profileRaw) == .plain ? PageNames.string(of: .findings(nil), register: .plain) : nil), count: card.evidence.count) {
                    if let label = card.row.label {
                        InspectorRow(TodayScreenText.string(ShellText.screen("screen.inspector.state")), label)
                    }
                    InspectorRow(
                        TodayScreenText.string(ShellText.screen("screen.inspector.evidence")),
                        TodayScreenText.string(ShellText.screen("screen.inspector.evidence_count \(card.evidence.count)"))
                    )
                }
            }
            .padding(DS.Space.m)
            .frame(maxWidth: .infinity, alignment: .topLeading)
            .accessibilityIdentifier("today.inspector")
        } else {
            Text(ShellText.screen("screen.inspector.empty"))
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelTertiary)
                .padding(DS.Space.m)
        }
    }
}

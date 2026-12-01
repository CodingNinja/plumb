import SwiftUI

/// The M6b composites: document rows (44 and 28) and the knowledge and finding cards.
struct DSCatalogComposites: View {
    @State private var showsDismissed = false

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xl) {
            DSCatalogSection("Rows") { rows }
            DSCatalogSection("Cards") { cards }
        }
    }

    private var rows: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            DSCatalogRow("DocumentRow 44") {
                VStack(spacing: 0) {
                    ForEach(DSPreviewValues.documentRows, id: \.path) { DocumentRow($0, now: DSPreviewValues.now) }
                    DocumentRow(DSPreviewValues.documentRows[0], selection: .active, now: DSPreviewValues.now)
                    DocumentRow(DSPreviewValues.documentRows[0], selection: .inactive, now: DSPreviewValues.now)
                }
            }
            DSCatalogRow("DocumentRow 28 (compact)") {
                VStack(spacing: 0) {
                    ForEach(DSPreviewValues.documentRows, id: \.path) { DocumentRow($0, compact: true, now: DSPreviewValues.now) }
                }
            }
        }
        .frame(maxWidth: 760)
    }

    private var cards: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            DSCatalogRow("KnowledgeCard") {
                HStack(alignment: .top, spacing: DS.Space.l) {
                    KnowledgeCard(DSPreviewValues.knowledgeCard, quickLook: {})
                    KnowledgeCard(KnowledgeCardModel(
                        title: "Release checklist", summary: "The steps for cutting a release.", intentTitle: "Guide", family: .guide, symbol: .guideSetup,
                        freshness: .fresh, validity: .verifiedCurrent, authority: .current, meta: "Updated 2 d"
                    ))
                    KnowledgeCard(KnowledgeCardModel(
                        title: "Release checklist", summary: "The steps for cutting a release.", summaryLines: 0, intentTitle: "Guide", family: .guide,
                        symbol: .guideSetup, freshness: .unknown, meta: "3 wk ago · Claude Code · 1,240 words", compactMeta: "3 wk ago · Claude Code"
                    ), isSelected: true)
                }
            }
            DSCatalogRow("FindingCard: every state") {
                VStack(alignment: .leading, spacing: DS.Space.m) {
                    ForEach(FindingCardState.allCases, id: \.self) { state in
                        FindingCard(
                            DSPreviewValues.finding(state: state), now: DSPreviewValues.now,
                            actions: FindingCardActions(open: {}, copyFixPrompt: {}, markIntentional: {}, dismiss: {})
                        )
                        .fixedSize(horizontal: false, vertical: true)
                    }
                    FindingCard(DSPreviewValues.finding(severity: .medium, hypothesis: DSPreviewValues.hypothesis), now: DSPreviewValues.now)
                    DismissedFindingsToggle(count: 3, isShown: $showsDismissed)
                }
                .frame(maxWidth: 560)
            }
        }
    }
}

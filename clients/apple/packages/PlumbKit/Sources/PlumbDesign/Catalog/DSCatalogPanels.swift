import SwiftUI

/// The M6b panels: the freshness popover (and its indicator), inspector sections and rows, and empty states.
struct DSCatalogPanels: View {
    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xl) {
            DSCatalogSection("Freshness popover") { popovers }
            DSCatalogSection("Inspector") { inspector }
            DSCatalogSection("Empty states") { empties }
        }
    }

    private func framed(_ content: some View) -> some View {
        content
            .clipShape(RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
            .overlay { RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous).stroke(Color.ds.separator, lineWidth: DS.Metric.hairline) }
    }

    private var popovers: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            DSCatalogRow("FreshnessIndicator (opens the popover)") {
                HStack(spacing: DS.Space.l) {
                    FreshnessIndicator(DSPreviewValues.drifting, size: .small, animatesRing: false)
                    FreshnessIndicator(DSPreviewValues.fresh, size: .medium, animatesRing: false)
                    FreshnessIndicator(DSPreviewValues.neverVerified, size: .large, animatesRing: false)
                }
            }
            HStack(alignment: .top, spacing: DS.Space.l) {
                DSCatalogRow("Drifting, with actions and drill-in") {
                    framed(FreshnessPopover(
                        DSPreviewValues.drifting,
                        actions: FreshnessPopoverActions(markHistorical: {}, verify: {}),
                        openContribution: { _ in },
                        animatesRing: false
                    ))
                }
                VStack(alignment: .leading, spacing: DS.Space.l) {
                    DSCatalogRow("Fresh, no actions") { framed(FreshnessPopover(DSPreviewValues.fresh, animatesRing: false)) }
                    DSCatalogRow("Never verified") { framed(FreshnessPopover(DSPreviewValues.neverVerified, animatesRing: false)) }
                }
            }
        }
    }

    private var inspector: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            ForEach(Array(InspectorSectionKind.allCases.prefix(3)), id: \.self) { kind in
                InspectorSection(kind.title, count: kind == .freshness ? nil : 3) {
                    InspectorRow("Source", "docs/architecture/ingestion.md")
                    InspectorRow("Branch", "main")
                    InspectorRow("Modified") { Text(verbatim: "3 weeks ago").foregroundStyle(Color.ds.labelSecondary) }
                }
            }
            InspectorSection("Findings", count: 2, initiallyExpanded: false) { InspectorRow("Open", "2") }
            InspectorSection("AI analysis", initiallyExpanded: true, accessory: {
                Button("Run") {}.controlSize(.small)
            }, content: {
                InspectorRow("Model", "apple-fm-3b")
            })
        }
        .frame(width: 320)
    }

    private var empties: some View {
        HStack(alignment: .top, spacing: DS.Space.l) {
            framed(
                EmptyState(
                    symbol: DS.Symbol.Sidebar.findings, title: "No findings",
                    message: "Nothing needs attention in this repository right now.",
                    action: EmptyStateAction("Run a check", run: {})
                )
                .frame(width: 420, height: 260)
            )
            framed(EmptyState.aiUnavailable(action: EmptyStateAction("Open Settings", run: {})).frame(width: 420, height: 260))
        }
    }
}

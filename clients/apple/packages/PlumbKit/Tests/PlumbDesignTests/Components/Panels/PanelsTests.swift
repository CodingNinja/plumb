import Foundation
@testable import PlumbDesign
import PlumbSnapshotSupport
import SwiftUI
import Testing

private func line(_ kind: FreshnessContributionKind, _ points: Double, _ text: String = "x") -> FreshnessContribution {
    FreshnessContribution(id: "\(kind.rawValue)-\(points)", kind: kind, points: points, text: text)
}

@Suite("Panels: logic")
@MainActor
struct PanelsLogicTests {
    @Test func contributionsVisiblySumToTheRoundedScore() {
        let model = DSPreviewValues.drifting
        // 100 - 22 - 15 - 3 - 2.5 - 0.9 = 56.6 -> 57 (APP_DESIGN 5.7.4)
        #expect(abs(model.exactScore - 56.6) < 1e-9)
        #expect(model.score == 57)
        #expect(model.agreesWithReportedScore)
        // 100 - 22 - 30 - 3 - 2.5 - 0.9 = 41.6 -> 42 (APP_DESIGN 4.1.2)
        let other = FreshnessPopoverModel(
            band: .drifting, explanation: "e", ageText: "a", validity: .drifted, validityText: "v",
            contributions: [line(.drift, -22), line(.missingSymbol, -30), line(.brokenLink, -3), line(.changedSections, -2.5), line(.age, -0.9)]
        )
        #expect(other.score == 42)
    }

    @Test func aiSignalsAreListedButNeverScored() {
        let model = DSPreviewValues.drifting
        #expect(model.aiSignals.count == 1)
        #expect(model.scoredContributions.count == 5)
        let forced = FreshnessContribution(id: "ai", kind: .aiSignal, points: -40, text: "model suspects")
        #expect(forced.points == 0 && forced.pointsText == "0.0")
        let withAI = FreshnessPopoverModel(
            band: .fresh, explanation: "e", ageText: "a", validity: .unknown, validityText: "v", contributions: [forced, line(.age, -1)]
        )
        #expect(withAI.score == 99)
        #expect(forced.spokenLabel.hasSuffix("not scored"))
    }

    @Test func scoreIsClampedAndRoundedHalfUp() {
        func score(_ points: [Double]) -> Int {
            FreshnessPopoverModel(
                band: .stale, explanation: "e", ageText: "a", validity: .unknown, validityText: "v",
                contributions: points.map { line(.drift, $0) }
            ).score
        }
        #expect(score([-150]) == 0)
        #expect(score([5]) == 100)
        #expect(score([-43.5]) == 57)
        #expect(score([-43.4]) == 57)
        #expect(score([]) == 100)
    }

    @Test func disagreeingEngineScoreIsReportedNotDisplayed() {
        var model = DSPreviewValues.drifting
        model.reportedScore = 60
        #expect(!model.agreesWithReportedScore)
        #expect(model.score == 57)
    }

    @Test func ageIsAlwaysListedInTheMocks() {
        #expect(DSPreviewValues.drifting.listsAge && DSPreviewValues.fresh.listsAge && DSPreviewValues.neverVerified.listsAge)
        let without = FreshnessPopoverModel(
            band: .fresh,
            explanation: "e",
            ageText: "a",
            validity: .unknown,
            validityText: "v",
            contributions: [line(.drift, -1)]
        )
        #expect(!without.listsAge)
    }

    @Test func mockObeysTheValidityRule() {
        // 10.6: a missing direct dependency makes validity evidence_broken even with a verification on record.
        let model = DSPreviewValues.drifting
        #expect(model.contributions.contains { $0.kind == .missingSymbol })
        #expect(model.validity == .evidenceBroken)
        #expect(DSFreshnessBand(score: model.score) == model.band)
    }

    @Test func signedPointsUseATrueMinusAndOneDecimal() {
        #expect(PanelText.signed(-22) == "\u{2212}22.0")
        #expect(PanelText.signed(-0.9) == "\u{2212}0.9")
        #expect(PanelText.signed(1.5) == "+1.5")
        #expect(PanelText.signed(0) == "0.0")
        #expect(PanelText.signed(-0.04) == "0.0")
    }

    @Test func popoverMetricsAndSummary() {
        #expect(FreshnessPopover.width == 340)
        #expect(DSPreviewValues.drifting.spokenSummary.hasPrefix("May be out of date. Score 57 of 100."))
        #expect(!FreshnessPopoverActions().hasAny)
        #expect(DSPreviewValues.drifting.showsScore && !DSPreviewValues.neverVerified.showsScore)
        #expect(!DSPreviewValues.neverVerified.spokenSummary.contains("Score"))
    }

    @Test func inspectorMetricsAndFixedOrder() {
        #expect(InspectorSection<EmptyView, EmptyView>.headerHeight == 28)
        #expect(InspectorRow<EmptyView>.keyColumn == 92)
        #expect(InspectorSectionKind.allCases.map(\.title) == [
            "Health", "Authority", "Claims", "Findings", "References", "Implementation", "History", "Provenance", "Branches", "AI analysis",
        ])
        #expect(InspectorSection<EmptyView, EmptyView>.chevronDegrees(expanded: true) == 90)
        #expect(InspectorSection<EmptyView, EmptyView>.chevronDegrees(expanded: false) == 0)
    }

    @Test func emptyStateMetricsAndTone() {
        #expect(EmptyState.symbolSize == 48 && EmptyState.maxBodyWidth == 360)
        #expect(EmptyState.aiUnavailable().message.hasPrefix("Plumb works fully without it."))
        #expect(!EmptyState.aiUnavailable().title.localizedCaseInsensitiveContains("error"))
        #expect(!EmptyState.aiUnavailable().message.localizedCaseInsensitiveContains("error"))
    }
}

@Suite("Panels: snapshots")
@MainActor
struct PanelsSnapshotTests {
    private func board(@ViewBuilder _ content: () -> some View) -> some View {
        content().padding(DS.Space.xl).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading).background(Color.ds.bgContent)
    }

    @Test func freshnessPopoverDrifting() {
        let view = board {
            FreshnessPopover(
                DSPreviewValues.drifting,
                actions: FreshnessPopoverActions(markHistorical: {}, verify: {}),
                openContribution: { _ in },
                animatesRing: false
            )
        }
        assertDSSnapshot(of: view, named: "popover-drifting", size: CGSize(width: 400, height: 560))
    }

    @Test func freshnessPopoverFreshAndUnknown() {
        let view = board {
            HStack(alignment: .top, spacing: DS.Space.xl) {
                FreshnessPopover(DSPreviewValues.fresh, actions: FreshnessPopoverActions(verify: {}), animatesRing: false)
                FreshnessPopover(DSPreviewValues.neverVerified, animatesRing: false)
            }
        }
        assertDSSnapshot(of: view, named: "popover-fresh-unknown", size: CGSize(width: 780, height: 380))
    }

    @Test func inspectorSections() {
        let view = board {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                InspectorSection("Freshness") {
                    InspectorRow("Band", "Drifting")
                    InspectorRow("Modified") { Text(verbatim: "3 weeks ago") }
                }
                InspectorSection("Findings", count: 2) {
                    InspectorRow("Open", "2")
                    InspectorRow("Worst", "High")
                }
                InspectorSection("References", count: 11, initiallyExpanded: false) { InspectorRow("Inbound", "7") }
                InspectorSection("AI analysis", accessory: { DSPill("Off", variant: .outline, compact: true) }, content: {
                    InspectorRow("Model", "Not available on this Mac")
                })
            }
            .frame(width: 320)
        }
        assertDSSnapshot(of: view, named: "inspector-sections", size: CGSize(width: 400, height: 360))
    }

    @Test func emptyStates() {
        let view = board {
            HStack(alignment: .top, spacing: DS.Space.xl) {
                EmptyState(
                    symbol: DS.Symbol.Sidebar.findings, title: "No findings",
                    message: "Nothing needs attention in this repository right now.",
                    action: EmptyStateAction("Run a check", run: {})
                )
                .frame(width: 420, height: 280)
                EmptyState.aiUnavailable().frame(width: 420, height: 280)
            }
        }
        assertDSSnapshot(of: view, named: "empty-states", size: CGSize(width: 920, height: 340))
    }
}

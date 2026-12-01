import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// Each claim state on the card, without and with an AI read, and on the popover, in the four modes.
@MainActor
@Suite("Evidence card snapshots", .serialized)
struct EvidenceCardSnapshotTests {
    private func model(_ status: ClaimStatus, ai: Bool = false, hedge: String? = nil, label: EpistemicLabel? = nil) -> EvidenceCardModel {
        EvidenceCardModel(EvidenceFixtures.claim(status, ai: ai, hedge: hedge, label: label), formatting: EvidenceFixtures.formatting)
    }

    private func sheet(_ views: [AnyView], width: CGFloat) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            ForEach(Array(views.enumerated()), id: \.offset) { $0.element }
        }
        .padding(DS.Space.l)
        .frame(width: width, alignment: .topLeading)
        .background(Color.ds.bgReader)
    }

    @Test(arguments: ClaimStatus.allKnown)
    func theCardInEachState(status: ClaimStatus) {
        let view = sheet([
            AnyView(EvidenceCardView(model(status), voiceOverRunning: { false })),
            AnyView(EvidenceCardView(model(status, ai: true), voiceOverRunning: { false })),
        ], width: 640)
        assertDSSnapshot(of: view, named: "card-\(status.rawValue)", size: CGSize(width: 640, height: 620))
    }

    @Test(arguments: ClaimStatus.allKnown)
    func thePopoverInEachState(status: ClaimStatus) {
        let label = EpistemicLabel(repoLabel: "INFERRED", mapsTo: .hedged)
        let hedged = status == .supported || status == .evidenceChanged
        let view = ClaimPopoverView(model(status, ai: status == .evidenceChanged, hedge: hedged ? "nearest relative" : nil, label: hedged ? label : nil))
            .padding(DS.Space.l).background(Color.ds.bgReader)
        assertDSSnapshot(of: view, named: "popover-\(status.rawValue)", size: CGSize(width: 400, height: 460))
    }

    @Test func theFocusedCardDrawsTheRing() {
        let view = EvidenceCardView(model(.evidenceChanged, ai: true), voiceOverRunning: { false }).forcing(focus: true)
            .padding(DS.Space.l).background(Color.ds.bgReader)
        assertDSSnapshot(of: view, named: "card-focused", size: CGSize(width: 640, height: 340))
    }
}

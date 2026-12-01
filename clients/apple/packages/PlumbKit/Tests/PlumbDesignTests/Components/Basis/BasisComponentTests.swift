import Foundation
@testable import PlumbDesign
import PlumbSnapshotSupport
import SwiftUI
import Testing

@Suite("Basis atoms")
@MainActor
struct BasisComponentTests {
    private let date = Date(timeIntervalSince1970: 1_792_746_000)

    @Test func hypothesisHelpUsesTypedArguments() {
        // DS-03: a formatted date and no prompt version in the tooltip.
        #expect(BasisText.hypothesisHelp(model: "m-1", promptVersion: 3, date: date)
            == "Suggested by m-1 on \(date.formatted(date: .abbreviated, time: .omitted)). Not a checked fact.")
        #expect(BasisText.hypothesisAccessibility(model: "m-1") == "Suggested by AI (m-1, on this Mac), not checked yet")
    }

    @Test func everyBasisAndAuthorityHasResolvedText() {
        for basis in DSBasis.allCases {
            #expect(!BasisText.label(basis).hasPrefix("basis."))
            #expect(!BasisText.explanation(basis).hasPrefix("basis."))
        }
        for authority in DSAuthority.allCases { #expect(!BasisText.label(authority).hasPrefix("authority.")) }
        #expect(BasisText.label(.judged) == "Judged by you")
        #expect(BasisText.label(DSAuthority.sourceOfTruth) == "Source of truth")
    }

    @Test func strokeStylesComeFromTheGrammar() {
        #expect(DSOutlineKind.solid.style(increaseContrast: false).dash.isEmpty)
        #expect(DSOutlineKind.dashed.style(increaseContrast: false).dash == [3, 2])
        #expect(DSOutlineKind.dotted.style(increaseContrast: false).dash == [1, 2.5])
        #expect(DSOutlineKind.dashed.style(increaseContrast: true).lineWidth == 1.5)
        #expect(DSOutlineKind.dashed.style(increaseContrast: false).lineWidth == 1)
    }

    @Test func glyphTileMetrics() {
        let regular = DSGlyphTile(family: .plan, symbol: .plan)
        let large = DSGlyphTile(family: .plan, symbol: .plan, size: .large)
        #expect((regular.side, regular.radius, regular.glyphSize) == (20, 5, 11))
        #expect((large.side, large.radius, large.glyphSize) == (32, 8, 16))
    }

    @Test func basisMarksInFourModes() {
        assertDSSnapshot(of: BasisSheet(date: date), named: "basis-marks", size: CGSize(width: 420, height: 330))
    }

    @Test func pillVariantsInFourModes() {
        assertDSSnapshot(of: PillSheet(), named: "pills", size: CGSize(width: 420, height: 150))
    }

    @Test func authorityBadgesInFourModes() {
        assertDSSnapshot(of: AuthoritySheet(), named: "authority", size: CGSize(width: 420, height: 330))
    }

    @Test func intentLabelsInFourModes() {
        assertDSSnapshot(of: IntentSheet(), named: "intent", size: CGSize(width: 420, height: 260))
    }
}

private struct BasisSheet: View {
    let date: Date
    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            ForEach(DSBasis.allCases, id: \.self) { basis in
                HStack(spacing: DS.Space.m) {
                    DSBasisMark(basis, showsLabel: true).frame(width: 130, alignment: .leading)
                    DSBasisMark(basis)
                    Text(verbatim: "Row text").font(Font.ds.body).padding(DS.Space.xs).frame(width: 90).dsBasisBorder(basis)
                }
            }
            DSHypothesisMark(model: "on-device", promptVersion: 3, date: date)
        }
        .padding(DS.Space.m).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading).background(Color.ds.bgContent)
    }
}

private struct PillSheet: View {
    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            ForEach([false, true], id: \.self) { compact in
                HStack(spacing: DS.Space.s) {
                    ForEach(DSPillVariant.allCases, id: \.self) { variant in
                        DSPill("Label", symbol: DS.Symbol.Authority.proposal, variant: variant, tint: Color.ds.labelPrimary, compact: compact)
                    }
                }
            }
        }
        .padding(DS.Space.m).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading).background(Color.ds.bgContent)
    }
}

private struct AuthoritySheet: View {
    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            DSAuthorityBadge(.sourceOfTruth)
            DSAuthorityBadge(.sourceOfTruth, inferred: true)
            DSAuthorityBadge(.current)
            DSAuthorityBadge(.proposal)
            DSAuthorityBadge(.workingNotes)
            DSAuthorityBadge(.historical)
            DSAuthorityBadge(.superseded, successor: "ADR-7", openSuccessor: {})
            DSAuthorityBadge(.contested)
        }
        .padding(DS.Space.m).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading).background(Color.ds.bgContent)
    }
}

private struct IntentSheet: View {
    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(spacing: DS.Space.s) {
                DSGlyphTile(family: .reference, symbol: .architecture)
                DSGlyphTile(family: .guide, symbol: .readme)
                DSGlyphTile(family: .decision, symbol: .decision)
                DSGlyphTile(family: .exploration, symbol: .research)
                DSGlyphTile(family: .plan, symbol: .plan)
                DSGlyphTile(family: .record, symbol: .changelog)
                DSGlyphTile(family: .agent, symbol: .agentInstructions)
                DSGlyphTile(family: .other, symbol: .other)
            }
            HStack(spacing: DS.Space.s) {
                DSGlyphTile(family: .reference, symbol: .architecture, size: .large)
                DSGlyphTile(family: .decision, symbol: .decision, size: .large)
            }
            DSIntentLabel(family: .decision, symbol: .decision, title: "Decision")
            DSIntentLabel(family: .exploration, symbol: .research, title: "Research", hypothesisOnly: true)
        }
        .padding(DS.Space.m).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading).background(Color.ds.bgContent)
    }
}

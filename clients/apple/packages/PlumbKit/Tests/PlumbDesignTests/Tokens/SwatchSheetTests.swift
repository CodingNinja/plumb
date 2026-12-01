@testable import PlumbDesign
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// Every colour token on the surfaces it is used on, in light, dark, Increase Contrast and Reduce Transparency.
@Suite("Swatch sheet")
@MainActor
struct SwatchSheetTests {
    @Test func swatchSheetInFourModes() {
        assertDSSnapshot(of: SwatchSheet(), named: "swatch-sheet", size: CGSize(width: 520, height: 420))
    }
}

private struct SwatchSheet: View {
    @Environment(\.dsAppearance) private var appearance

    private let surfaces: [(String, Color)] = [
        ("content", Color.ds.bgContent), ("reader", Color.ds.bgReader), ("archival", Color.ds.bgReaderArchival),
        ("raised", Color.ds.bgRaised), ("sunken", Color.ds.bgSunken),
    ]
    private let signals: [(String, Color)] = [
        ("ok", Color.ds.signalOk), ("watch", Color.ds.signalWatch), ("act", Color.ds.signalAct), ("urgent", Color.ds.signalUrgent),
        ("low", Color.ds.signalLow), ("verified", Color.ds.validityVerified), ("historical", Color.ds.temporalHistorical), ("iris", Color.ds.hypothesis),
    ]
    private let syntax: [(String, Color)] = [
        ("keyword", Color.ds.syntaxKeyword), ("string", Color.ds.syntaxString), ("number", Color.ds.syntaxNumber),
        ("comment", Color.ds.syntaxComment), ("type", Color.ds.syntaxType), ("function", Color.ds.syntaxFunction), ("property", Color.ds.syntaxProperty),
    ]
    private let intents: [(String, Color)] = [
        ("ref", Color.ds.intentReference), ("guide", Color.ds.intentGuide), ("decision", Color.ds.intentDecision),
        ("explore", Color.ds.intentExploration), ("plan", Color.ds.intentPlan), ("record", Color.ds.intentRecord), ("agent", Color.ds.intentAgent),
    ]

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(verbatim: appearance.increaseContrast ? "Increase Contrast" : appearance.reduceTransparency ? "Reduce Transparency" : "Standard")
                .font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary)
            ForEach(surfaces, id: \.0) { name, surface in
                HStack(spacing: DS.Space.s) {
                    Text(verbatim: name).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary).frame(width: 64, alignment: .leading)
                    ForEach(signals, id: \.0) { _, color in Circle().fill(color).frame(width: 16, height: 16) }
                    Text(verbatim: "meta").font(Font.ds.body).foregroundStyle(Color.ds.labelTertiary)
                }
                .padding(DS.Space.xs)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(surface)
            }
            HStack(spacing: DS.Space.xs) {
                ForEach(syntax, id: \.0) { _, color in Text(verbatim: "Aa").font(Font.ds.body).foregroundStyle(color) }
            }
            .padding(DS.Space.xs).frame(maxWidth: .infinity, alignment: .leading).background(Color.ds.bgSunken)
            HStack(spacing: DS.Space.xs) {
                ForEach(intents, id: \.0) { _, color in RoundedRectangle(cornerRadius: DS.Radius.xs).fill(color).frame(width: 24, height: 16) }
            }
            HStack(spacing: DS.Space.s) {
                ForEach(DSBasis.allCases, id: \.self) { basis in
                    RoundedRectangle(cornerRadius: DS.Radius.s).fill(Color.clear).frame(width: 56, height: 24).dsBasisStroke(basis, in: RoundedRectangle(cornerRadius: DS.Radius.s))
                }
            }
        }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Color.ds.bgWindow)
    }
}

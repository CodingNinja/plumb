import SwiftUI

/// Glyph tile plus the intent's name. When the classification is only an AI hypothesis the tile gets a dashed iris
/// outline (the hypothesis grammar), so the uncertainty shows without colour.
public struct DSIntentLabel: View {
    private let family: DSIntentFamily
    private let symbol: DS.Symbol.Intent
    private let title: String
    private let hypothesisOnly: Bool

    public init(family: DSIntentFamily, symbol: DS.Symbol.Intent, title: String, hypothesisOnly: Bool = false) {
        self.family = family
        self.symbol = symbol
        self.title = title
        self.hypothesisOnly = hypothesisOnly
    }

    public var body: some View {
        HStack(spacing: DS.Space.xsPlus) {
            DSGlyphTile(family: family, symbol: symbol)
                .overlay { if hypothesisOnly { DSBasisStroke(.hypothesis, cornerRadius: 5) } }
            Text(verbatim: title).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
        }
        .dsA11yGlyph(String(format: BasisText.string(hypothesisOnly ? "intent.hypothesisOnly.a11y" : "intent.a11y"), title), role: .text)
    }
}

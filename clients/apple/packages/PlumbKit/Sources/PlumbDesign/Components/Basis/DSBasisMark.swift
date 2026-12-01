import SwiftUI

/// The glyph of one basis (APP_DESIGN §4.1.1): observed solid dot, inferred half dot, hypothesis ring with iris
/// sparkles, judged seal, attested terminal outline. Shape carries the meaning; colour only reinforces, so it reads
/// in grayscale and with Differentiate Without Color (which also adds the text label).
public struct DSBasisMark: View {
    @Environment(\.dsAppearance) private var appearance
    private let basis: DSBasis
    private let showsLabel: Bool

    public init(_ basis: DSBasis, showsLabel: Bool = false) {
        self.basis = basis
        self.showsLabel = showsLabel
    }

    public var body: some View {
        let label = BasisText.label(basis)
        HStack(spacing: DS.Space.xs) {
            glyph.frame(width: 12, height: 12)
            if showsLabel || appearance.differentiateWithoutColor {
                Text(verbatim: label).font(Font.ds.badge).foregroundStyle(.dsSecondary)
            }
        }
        .dsA11yGlyph(BasisText.explanation(basis), role: showsLabel || appearance.differentiateWithoutColor ? .text : .image)
        .help(BasisText.explanation(basis))
        .accessibilityInputLabels([label])
    }

    @ViewBuilder private var glyph: some View {
        switch basis {
        case .observed:
            DS.Symbol.Freshness.fresh.image.font(.system(size: 9)).foregroundStyle(DS.Stroke.color(for: .observed))
        case .inferred:
            DS.Symbol.Freshness.drifting.image.font(.system(size: 9)).foregroundStyle(DS.Stroke.color(for: .inferred))
        case .hypothesis:
            ZStack {
                DS.Symbol.Freshness.stale.image.font(.system(size: 11)).foregroundStyle(.dsSecondary)
                DS.Symbol.Provenance.aiHypothesis.image.font(.system(size: 6)).foregroundStyle(Color.ds.hypothesis)
            }
        case .judged:
            DS.Symbol.Validity.verified.image.font(.system(size: 11)).foregroundStyle(DS.Stroke.color(for: .judged))
        case .attested:
            DS.Symbol.Provenance.agent.image.font(.system(size: 10)).foregroundStyle(DS.Stroke.color(for: .attested))
        }
    }
}

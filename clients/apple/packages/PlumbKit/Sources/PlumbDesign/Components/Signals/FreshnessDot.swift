import SwiftUI

/// The 10pt freshness glyph (APP_DESIGN §5.4.3) in a 20x20 hit area (44x44 on iOS). Fill level is the ordinal: full disc,
/// half disc, empty ring; unknown is dashed and exempt is the history glyph.
public struct FreshnessDot: View {
    public let band: DSFreshnessBand
    public let reason: String?
    public let score: Int?

    public init(_ band: DSFreshnessBand, reason: String? = nil, score: Int? = nil) {
        self.band = band
        self.reason = reason
        self.score = score
    }

    static var hitSide: CGFloat {
        #if os(iOS)
        44
        #else
        DS.Metric.hitArea
        #endif
    }

    public var body: some View {
        glyph
            .foregroundStyle(band.tone.color)
            .frame(width: DS.Metric.freshnessDot, height: DS.Metric.freshnessDot)
            .frame(width: Self.hitSide, height: Self.hitSide)
            .contentShape(Rectangle())
            .accessibilityElement()
            .accessibilityLabel(band.spokenLabel(reason: reason, score: score))
            .help(SignalText.spoken(band.word, reason: reason) + ". " + band.help)
    }

    @ViewBuilder
    private var glyph: some View {
        switch band {
        case .fresh:
            Circle()
        case .stale:
            Circle().strokeBorder(band.tone.color, lineWidth: DS.Stroke.increasedWidth)
        case .drifting, .unknown, .exempt:
            Image(systemName: band.symbol.name).font(.system(size: DS.Metric.freshnessDot))
        }
    }
}

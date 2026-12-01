import SwiftUI

public extension DSIntentFamily {
    /// The family's muted taxonomy hue (APP_DESIGN §5.4.7); Other uses label.tertiary.
    var tint: Color {
        switch self {
        case .reference: Color.ds.intentReference
        case .guide: Color.ds.intentGuide
        case .decision: Color.ds.intentDecision
        case .exploration: Color.ds.intentExploration
        case .plan: Color.ds.intentPlan
        case .record: Color.ds.intentRecord
        case .agent: Color.ds.intentAgent
        case .other: Color.ds.labelTertiary
        }
    }
}

/// An intent glyph on a 12% (dark 18%) tile of its family hue. Regular 20x20 radius 5 glyph 11pt Medium; large 32x32
/// radius 8 glyph 16pt. Decorative on its own: the surrounding label names the intent.
public struct DSGlyphTile: View {
    public enum Size: Sendable { case regular, large }

    @Environment(\.colorScheme) private var colorScheme
    private let family: DSIntentFamily
    private let symbol: DS.Symbol.Intent
    private let size: Size

    public init(family: DSIntentFamily, symbol: DS.Symbol.Intent, size: Size = .regular) {
        self.family = family
        self.symbol = symbol
        self.size = size
    }

    var side: CGFloat { size == .regular ? 20 : 32 }
    var radius: CGFloat { size == .regular ? 5 : 8 }
    var glyphSize: CGFloat { size == .regular ? 11 : 16 }

    public var body: some View {
        RoundedRectangle(cornerRadius: radius)
            .fill(family.tint.opacity(colorScheme == .dark ? 0.18 : 0.12))
            .frame(width: side, height: side)
            .overlay {
                symbol.image.font(.system(size: glyphSize, weight: .medium)).foregroundStyle(family.tint)
            }
            .accessibilityHidden(true)
    }
}

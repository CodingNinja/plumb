import SwiftUI

public enum DSPillVariant: Sendable, CaseIterable {
    /// Solid fill in the tint, text in `onTint`.
    case filled
    /// 1pt solid outline.
    case outline
    /// 1pt dashed outline (dash 3/2): believed, not declared.
    case dashed
    /// 1pt dotted outline.
    case dotted
    /// Text only.
    case text
}

/// A capsule badge: height 18 (compact 16), 6pt horizontal padding, `Font.ds.badge`.
public struct DSPill<Trailing: View>: View {
    @Environment(\.dsAppearance) private var appearance
    private let title: String
    private let symbol: (any DSSymbolName)?
    private let variant: DSPillVariant
    private let tint: Color
    private let onTint: Color
    private let compact: Bool
    private let trailing: Trailing

    public init(
        _ title: String,
        symbol: (any DSSymbolName)? = nil,
        variant: DSPillVariant = .outline,
        tint: Color = Color.ds.labelSecondary,
        onTint: Color = Color.ds.bgWindow,
        compact: Bool = false,
        @ViewBuilder trailing: () -> Trailing
    ) {
        self.title = title
        self.symbol = symbol
        self.variant = variant
        self.tint = tint
        self.onTint = onTint
        self.compact = compact
        self.trailing = trailing()
    }

    private var foreground: Color { variant == .filled ? onTint : tint }

    /// The pill's height grows with the text size (DS-06): 18 pt (16 compact) at the default size.
    @ScaledMetric(relativeTo: .subheadline) private var regularHeight: CGFloat = 18
    @ScaledMetric(relativeTo: .subheadline) private var compactHeight: CGFloat = 16
    private var height: CGFloat { compact ? compactHeight : regularHeight }

    public var body: some View {
        HStack(spacing: DS.Space.xxs) {
            if let symbol { symbol.image.imageScale(.small) }
            Text(verbatim: title)
            trailing
        }
        .font(Font.ds.badge)
        .foregroundStyle(foreground)
        .lineLimit(1)
        .padding(.horizontal, DS.Space.xsPlus)
        .frame(minHeight: height)
        .background { if variant == .filled { Capsule().fill(tint) } }
        .overlay { outline }
    }

    @ViewBuilder private var outline: some View {
        switch variant {
        case .filled, .text: EmptyView()
        case .outline: stroke(.solid)
        case .dashed: stroke(.dashed)
        case .dotted: stroke(.dotted)
        }
    }

    /// Near-capsule outline: a half-height radius exactly leaves flat notches on the solid stroke when rasterised
    /// (seen in the snapshots), so the radius is half a point short.
    private var pillShape: RoundedRectangle { RoundedRectangle(cornerRadius: height / 2 - 0.5, style: .continuous) }

    @ViewBuilder private func stroke(_ kind: DSOutlineKind) -> some View {
        let style = kind.style(increaseContrast: appearance.increaseContrast)
        if kind == .solid {
            pillShape.strokeBorder(tint, lineWidth: style.lineWidth)
        } else {
            pillShape.strokeBorder(tint, style: style)
        }
    }
}

public extension DSPill where Trailing == EmptyView {
    init(
        _ title: String,
        symbol: (any DSSymbolName)? = nil,
        variant: DSPillVariant = .outline,
        tint: Color = Color.ds.labelSecondary,
        onTint: Color = Color.ds.bgWindow,
        compact: Bool = false
    ) {
        self.init(title, symbol: symbol, variant: variant, tint: tint, onTint: onTint, compact: compact) { EmptyView() }
    }
}

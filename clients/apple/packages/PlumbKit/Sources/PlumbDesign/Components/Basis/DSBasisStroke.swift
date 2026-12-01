import SwiftUI

/// A rounded outline in the basis grammar: solid, dotted or dashed from `DS.Stroke`, thickened under Increase Contrast.
/// No call site chooses a dash; this is the component form of `dsBasisStroke`.
public struct DSBasisStroke: View {
    private let basis: DSBasis
    private let cornerRadius: CGFloat

    public init(_ basis: DSBasis, cornerRadius: CGFloat = DS.Radius.s) {
        self.basis = basis
        self.cornerRadius = cornerRadius
    }

    public var body: some View {
        Color.clear.dsBasisStroke(basis, in: RoundedRectangle(cornerRadius: cornerRadius))
    }
}

public extension View {
    /// Draws a basis border around the view (see `DSBasisStroke`).
    func dsBasisBorder(_ basis: DSBasis, cornerRadius: CGFloat = DS.Radius.s) -> some View {
        dsBasisStroke(basis, in: RoundedRectangle(cornerRadius: cornerRadius))
    }
}

/// How a custom-coloured outline is drawn: the stroke style always comes from `DS.Stroke`.
enum DSOutlineKind {
    case solid, dotted, dashed

    func style(increaseContrast: Bool) -> StrokeStyle {
        switch self {
        case .solid: DS.Stroke.style(for: .observed, increaseContrast: increaseContrast)
        case .dotted: DS.Stroke.style(for: .inferred, increaseContrast: increaseContrast)
        case .dashed: DS.Stroke.style(for: .hypothesis, increaseContrast: increaseContrast)
        }
    }
}

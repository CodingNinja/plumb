import SwiftUI

public extension DS {
    /// Strokes of the certainty grammar (APP_DESIGN §4.1.1, §5.2). This is the only place `StrokeStyle(dash:)` may
    /// appear; call sites draw through `dsBasisStroke`, they never choose solid or dashed themselves.
    enum Stroke {
        public static let width: CGFloat = 1
        /// Increase Contrast thickens every basis stroke from 1pt to 1.5pt.
        public static let increasedWidth: CGFloat = 1.5

        public static func width(increaseContrast: Bool) -> CGFloat {
            increaseContrast ? increasedWidth : width
        }

        /// observed and judged and attested: solid; inferred: dotted (dash 1/2.5, round caps); hypothesis: dashed (3/2).
        public static func style(for basis: DSBasis, increaseContrast: Bool = false) -> StrokeStyle {
            let lineWidth = width(increaseContrast: increaseContrast)
            switch basis {
            case .observed, .judged, .attested:
                return StrokeStyle(lineWidth: lineWidth)
            case .inferred:
                return StrokeStyle(lineWidth: lineWidth, lineCap: .round, dash: [1, 2.5])
            case .hypothesis:
                return StrokeStyle(lineWidth: lineWidth, dash: [3, 2])
            }
        }

        /// Dotted and dashed strokes (the "believed, not proven" half of the grammar).
        public static func isBroken(_ basis: DSBasis) -> Bool {
            basis == .inferred || basis == .hypothesis
        }

        /// Stroke colour: inferred is neutral, hypothesis is the iris (only sparkles and dashed strokes use it),
        /// judged is the verification blue, attested is the quiet outline of "Agent says".
        public static func color(for basis: DSBasis) -> Color {
            switch basis {
            case .observed: Color.ds.labelSecondary
            case .inferred: Color.ds.labelTertiary
            case .hypothesis: Color.ds.hypothesis
            case .judged: Color.ds.validityVerified
            case .attested: Color.ds.attested
            }
        }
    }
}

public extension View {
    /// Outlines `shape` in the basis grammar, thickened under Increase Contrast.
    func dsBasisStroke(_ basis: DSBasis, in shape: some Shape) -> some View {
        modifier(DSBasisStrokeModifier(basis: basis, shape: AnyShape(shape)))
    }
}

private struct DSBasisStrokeModifier: ViewModifier {
    @Environment(\.dsOverrides) private var overrides
    @Environment(\.colorSchemeContrast) private var contrast
    let basis: DSBasis
    let shape: AnyShape

    func body(content: Content) -> some View {
        let increased = overrides.increaseContrast ?? (contrast == .increased)
        content.overlay {
            shape.stroke(DS.Stroke.color(for: basis), style: DS.Stroke.style(for: basis, increaseContrast: increased))
        }
    }
}

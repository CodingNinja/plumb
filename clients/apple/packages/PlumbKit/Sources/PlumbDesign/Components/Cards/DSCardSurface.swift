import SwiftUI

/// The one card surface (design/product-pages.md section 3, "one card language"): 16 pt padding, a 14 pt continuous
/// corner radius, the raised background, an optional 2 pt rule in the family colour along the top, e0 at rest and e1
/// when pointed at, a 2 pt accent ring when selected, and a 0.12 s ease for the hover lift that Reduce Motion switches
/// off. `KnowledgeCard` (documents, in every view) wears it; any other card in the app should too, so a document, a
/// system and a decision look and behave as one family.
public extension View {
    func dsCardSurface(topRule: Color? = nil, isSelected: Bool = false, isHovering: Bool) -> some View {
        modifier(DSCardSurface(topRule: topRule, isSelected: isSelected, isHovering: isHovering))
    }
}

struct DSCardSurface: ViewModifier {
    static let topRuleHeight: CGFloat = 2

    let topRule: Color?
    let isSelected: Bool
    let isHovering: Bool
    @Environment(\.motionPolicy) private var motion

    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous) }

    func body(content: Content) -> some View {
        content
            .padding(DS.Space.l)
            .frame(minHeight: DS.Metric.cardMinHeight, alignment: .topLeading)
            .fixedSize(horizontal: false, vertical: true)
            .background(Color.ds.bgRaised)
            .overlay(alignment: .top) {
                if let topRule { Rectangle().fill(topRule).frame(height: Self.topRuleHeight) }
            }
            .clipShape(shape)
            .dsElevation(isHovering ? .e1 : .e0, in: shape)
            .overlay {
                if isSelected { shape.strokeBorder(Color.ds.accent, lineWidth: 2).allowsHitTesting(false) }
            }
            .contentShape(shape)
            .animation(motion.animation(.easeOut(duration: 0.12)), value: isHovering)
    }
}

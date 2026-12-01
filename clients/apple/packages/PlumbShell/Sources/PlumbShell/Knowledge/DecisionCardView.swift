import PlumbDesign
import SwiftUI

/// One decision as a card in the full-width overview (the shared card anatomy, as Systems and Documents): the status as a
/// symbol and a word, the decision itself in the serif, the first sentence of what was decided, the system and when, and
/// one health line. Every mark has words beside it, a tooltip and the same words for VoiceOver (in `card.spoken`).
///
/// A card with a `flightKey` is a source of the drill-in: its surface, symbol and title fly to the page and to the
/// narrow column's row (design/ideas.drill-in-navigation.md section 2). A card without one (a second card of a decision
/// that two documents state) sits still.
struct DecisionCardView: View {
    @Environment(\.wordRegister) private var register
    @Environment(\.motionPolicy) private var motionPolicy
    let card: DecisionCardContent
    let isSelected: Bool
    var flightKey: String?

    @State private var hovering = false

    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous) }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(spacing: DS.Space.s) {
                Image(systemName: card.symbol)
                    .foregroundStyle(Color.ds.labelSecondary).frame(width: DrillMetrics.iconSize).accessibilityHidden(true)
                    .modifier(FlightIcon(key: flightKey))
                KnowledgeStatusPill(title: card.statusTitle, help: card.statusHelp, tint: KnowledgeTint.decision(card.status))
                DSBasisMark(card.basis, showsLabel: register == .technical)
                Spacer(minLength: 0)
            }
            Text(verbatim: card.title)
                .font(Font.ds.cardTitleSerif).foregroundStyle(Color.ds.labelPrimary)
                .lineLimit(3).fixedSize(horizontal: false, vertical: true)
                .modifier(FlightTitle(key: flightKey))
            if let summary = card.summary {
                Text(verbatim: summary)
                    .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    .lineLimit(3).fixedSize(horizontal: false, vertical: true)
            }
            if !card.facts.isEmpty {
                Text(verbatim: card.facts).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).lineLimit(1)
            }
            Spacer(minLength: 0)
            DecisionHealthLabel(line: card.health)
            if let source = card.source {
                Text(verbatim: source).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).lineLimit(1)
            }
        }
        .padding(DS.Space.l)
        .frame(minHeight: DS.Metric.cardMinHeight, alignment: .topLeading)
        .fixedSize(horizontal: false, vertical: true)
        .background { Color.ds.bgRaised }
        .clipShape(shape)
        .dsElevation(hovering ? .e1 : .e0, in: shape)
        .overlay {
            if isSelected { shape.strokeBorder(Color.accentColor, lineWidth: 2).allowsHitTesting(false) }
        }
        .modifier(FlightSurface(key: flightKey))
        .contentShape(shape)
        .onHover { hovering = $0 }
        .animation(motionPolicy.reduces ? nil : .easeOut(duration: 0.12), value: hovering)
        .dsFocusRing(cornerRadius: DS.Radius.l)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: card.spoken))
        .accessibilityHint(Text(verbatim: KnowledgeText.w("decision.card.hint", "Opens this decision's page.")))
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("decisions.card")
    }
}

private struct FlightSurface: ViewModifier {
    let key: String?
    @ViewBuilder func body(content: Content) -> some View {
        if let key { content.drillSource(key) } else { content }
    }
}

private struct FlightIcon: ViewModifier {
    let key: String?
    @ViewBuilder func body(content: Content) -> some View {
        if let key { content.drillSourceIcon(key) } else { content }
    }
}

private struct FlightTitle: ViewModifier {
    let key: String?
    @ViewBuilder func body(content: Content) -> some View {
        if let key { content.drillSourceTitle(key) } else { content }
    }
}

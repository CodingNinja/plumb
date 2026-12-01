import PlumbDesign
import SwiftUI

/// One system as a card, in the manner of Photos' albums and the App Store: its name, one plain line about it, a health
/// line in words with a mark beside it, and how many documents and decisions it has. Every mark has words beside it, a
/// tooltip and the same words for VoiceOver. Takes plain values (`SystemCardContent`), so the folder Overview and the file page can show it too. All text is worked out in `SystemCardContent`, so drawing does no work.
struct SystemCard: View {
    @Environment(\.wordRegister) private var register
    let card: SystemCardContent
    let isSelected: Bool
    /// The system's icon, set on the Systems gallery (nil on the folder and file pages, which draw the card without one).
    /// It also marks the card as a source of the drill-in: its surface, icon and name fly to the page and the narrow
    /// column (design/ideas.drill-in-navigation.md section 2).
    var icon: String?

    @State private var hovering = false
    @Environment(\.motionPolicy) private var motionPolicy

    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous) }

    private var toneColor: Color {
        switch card.tone {
        case .good: Color.ds.signalOk
        case .watch: Color.ds.signalWatch
        case .quiet: Color.ds.labelTertiary
        }
    }

    /// A shared health phrase draws as `HealthLabel` (same words, shape, tooltip and VoiceOver as every page); the lines that
    /// are not health claims draw their own words.
    @ViewBuilder private var healthLine: some View {
        if let phrase = card.phrase {
            HealthLabel(phrase)
                .font(Font.ds.caption).foregroundStyle(Color.ds.labelPrimary)
        } else {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.xsPlus) {
                Image(systemName: card.healthSymbol).foregroundStyle(toneColor).accessibilityHidden(true)
                Text(verbatim: card.healthText).foregroundStyle(Color.ds.labelPrimary).lineLimit(2)
            }
            .font(Font.ds.caption)
            .help(card.healthHelp)
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                if let icon {
                    SystemIconImage(icon).font(Font.ds.callout).frame(width: DrillMetrics.iconSize).drillSourceIcon(card.key)
                }
                Text(verbatim: card.title)
                    .font(Font.ds.cardTitleSerif).foregroundStyle(Color.ds.labelPrimary)
                    .lineLimit(2).fixedSize(horizontal: false, vertical: true)
                    .modifier(DrillTitleSource(key: icon == nil ? nil : card.key))
            }
            Text(verbatim: card.summary)
                .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                .lineLimit(2).fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
            healthLine
            Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline)
            HStack(spacing: DS.Space.m) {
                Text(verbatim: card.documentsText)
                if let decisions = card.decisionsText { Text(verbatim: decisions) }
                Spacer(minLength: 0)
            }
            .font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).lineLimit(1)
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
        .contentShape(shape)
        .onHover { hovering = $0 }
        .animation(motionPolicy.reduces ? nil : .easeOut(duration: 0.12), value: hovering)
        .dsFocusRing(cornerRadius: DS.Radius.l)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: card.spoken))
        .accessibilityHint(Text(SystemsGalleryText.resource(register == .plain ? "systems.plain.card.hint" : "systems.card.hint")))
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("systems.card")
        .modifier(DrillCardSource(key: icon == nil ? nil : card.key))
    }
}

/// Marks the card's surface as a source of the drill-in flight (only on the Systems gallery).
private struct DrillCardSource: ViewModifier {
    let key: String?
    func body(content: Content) -> some View {
        if let key { content.drillSource(key) } else { content }
    }
}

private struct DrillTitleSource: ViewModifier {
    let key: String?
    func body(content: Content) -> some View {
        if let key { content.drillSourceTitle(key) } else { content }
    }
}

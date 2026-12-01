import PlumbDesign
import SwiftUI

/// One item in the narrow column: icon, name, health word, on one line. Built from `DrillRowContent`, which the page
/// worked out when its list changed, so drawing does no work. The icon is a parameter: the page decides what it is (a
/// chosen symbol for a system, a fixed kind or status symbol elsewhere).
///
/// - The icon is monochrome and hidden from VoiceOver, because the name says it.
/// - The health word is always text, with a glyph whose shape differs by tone, and it never truncates: the name gives
///   way first, and the full name is in the tooltip.
/// - The tooltip says what the word means and what to do; VoiceOver reads the same words.
struct DrillRow<Row: DrillRowContent, Icon: View>: View {
    let row: Row
    let collection: DrillCollection
    let isSelected: Bool
    let height: CGFloat
    @ViewBuilder let icon: () -> Icon

    @Environment(\.backgroundProminence) private var prominence

    /// On the selection's accent fill the tone colour would not read, so the words fall back to the system's own styles.
    private var onSelection: Bool { prominence == .increased }

    var body: some View {
        HStack(spacing: DrillMetrics.iconGap) {
            icon()
                .foregroundStyle(onSelection ? AnyShapeStyle(.primary) : AnyShapeStyle(Color.ds.labelSecondary))
                .frame(width: DrillMetrics.iconSize)
                .accessibilityHidden(true)
            Text(verbatim: row.title)
                .font(Font.ds.callout).lineLimit(1).truncationMode(.tail)
                .frame(maxWidth: .infinity, alignment: .leading)
            HStack(spacing: DS.Space.xxs) {
                Image(systemName: row.healthSymbol).imageScale(.small).accessibilityHidden(true)
                Text(verbatim: row.healthText).lineLimit(1)
            }
            .font(Font.ds.caption)
            .foregroundStyle(onSelection ? AnyShapeStyle(.secondary) : AnyShapeStyle(row.tone.color))
            .fixedSize()
            .layoutPriority(1)
        }
        .frame(height: height)
        .contentShape(Rectangle())
        .help(Text(DrillText.rowHelp(title: row.title, health: row.healthText, help: row.healthHelp)))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(DrillText.rowSpoken(title: row.title, health: row.healthText)))
        .accessibilityHint(Text(DrillText.rowHint(collection)))
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
    }
}

extension DrillRow where Icon == Image {
    /// The row with its symbol drawn as an SF Symbol.
    init(row: Row, collection: DrillCollection, isSelected: Bool, height: CGFloat) {
        self.init(row: row, collection: collection, isSelected: isSelected, height: height) {
            Image(systemName: row.symbol)
        }
    }
}

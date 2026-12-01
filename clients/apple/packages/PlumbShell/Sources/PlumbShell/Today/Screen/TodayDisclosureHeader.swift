import PlumbDesign
import SwiftUI

/// A section header that opens or closes its rows: "LATER 12 held by attention budget ›".
struct TodayDisclosureHeader: View {
    let title: LocalizedStringResource
    let caption: LocalizedStringResource
    let hint: LocalizedStringResource
    let isExpanded: Bool
    let toggle: () -> Void

    var body: some View {
        Button(action: toggle) {
            HStack(spacing: DS.Space.s) {
                Text(title).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
                Text(caption).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).monospacedDigit()
                Spacer(minLength: DS.Space.s)
                Image(systemName: isExpanded ? "chevron.down" : "chevron.right")
                    .font(Font.ds.badge).foregroundStyle(Color.ds.labelTertiary)
            }
            .padding(.horizontal, DS.Space.m)
            .padding(.vertical, DS.Space.xs)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .dsFocusRing(cornerRadius: DS.Radius.xs)
        // "Later, 12 held back for now, hidden": the name, what is in it and whether it is open, in words.
        .accessibilityLabel(Text("\(Text(title)), \(Text(caption))"))
        .accessibilityHint(Text(hint))
        .accessibilityValue(Text(ShellText.briefing(isExpanded ? "item.why.expanded" : "item.why.collapsed")))
        .accessibilityAddTraits(.isHeader)
    }
}

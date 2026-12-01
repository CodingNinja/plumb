import PlumbDesign
import SwiftUI

/// Wraps its children onto new lines at the proposed width.
struct TodayFlow: Layout {
    var spacing: CGFloat = DS.Space.s

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache _: inout ()) -> CGSize {
        arrange(width: proposal.width ?? .infinity, subviews: subviews).size
    }

    func placeSubviews(in bounds: CGRect, proposal _: ProposedViewSize, subviews: Subviews, cache _: inout ()) {
        let result = arrange(width: bounds.width, subviews: subviews)
        for (index, origin) in result.origins.enumerated() {
            subviews[index].place(at: CGPoint(x: bounds.minX + origin.x, y: bounds.minY + origin.y), proposal: .unspecified)
        }
    }

    private func arrange(width: CGFloat, subviews: Subviews) -> (size: CGSize, origins: [CGPoint]) {
        var origins: [CGPoint] = []
        var x: CGFloat = 0
        var y: CGFloat = 0
        var rowHeight: CGFloat = 0
        var maxX: CGFloat = 0
        for subview in subviews {
            let size = subview.sizeThatFits(.unspecified)
            if x > 0, x + size.width > width {
                x = 0
                y += rowHeight + spacing
                rowHeight = 0
            }
            origins.append(CGPoint(x: x, y: y))
            x += size.width + spacing
            rowHeight = max(rowHeight, size.height)
            maxX = max(maxX, x - spacing)
        }
        return (CGSize(width: maxX, height: y + rowHeight), origins)
    }
}

/// A labelled hairline that opens a layer.
struct TodayLayerHeading: View {
    let title: String

    var body: some View {
        HStack(spacing: DS.Space.s) {
            Text(verbatim: title).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelTertiary)
            Rectangle().fill(Color.ds.separator).frame(height: 1)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(title)
        .accessibilityAddTraits(.isHeader)
    }
}

/// A rounded well on `bg.sunken` (solid, never glass).
extension View {
    func todayWell() -> some View {
        padding(DS.Space.s)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
    }
}

/// One side of the layer-3 comparison: a labelled excerpt with its line numbers and the cited span tinted 15%.
struct TodayPeekWell: View {
    let peek: PeekData
    let tint: Color

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: peek.label).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary).lineLimit(1)
            if let path = peek.path {
                Text(verbatim: path).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelTertiary).lineLimit(1).truncationMode(.middle)
            }
            VStack(alignment: .leading, spacing: 2) {
                ForEach(peek.lines.indices, id: \.self) { index in
                    let number = peek.startLine + index
                    let isCited = peek.highlight?.contains(number) ?? false
                    HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                        Text(verbatim: "\(number)").font(Font.ds.captionMono).foregroundStyle(Color.ds.labelQuaternary)
                            .frame(minWidth: 18, alignment: .trailing)
                        Text(verbatim: peek.lines[index]).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelPrimary)
                            .lineLimit(1).truncationMode(.tail)
                        Spacer(minLength: 0)
                    }
                    .background(isCited ? tint.opacity(0.15) : Color.clear)
                }
            }
        }
        .todayWell()
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(TodayCardText.format("card.peek.a11y", peek.label, peek.startLine) + ". " + peek.lines.joined(separator: " "))
    }
}

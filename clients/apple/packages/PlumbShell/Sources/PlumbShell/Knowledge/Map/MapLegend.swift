import PlumbDesign
import SwiftUI

/// The key under the map: a solid line is a link between documents, a dashed line is code that uses other code.
/// Same words for the eye, the tooltip and VoiceOver. (m89-10; its own file so the map's screens can be rewritten around it.)
struct MapLegend: View {
    var body: some View {
        HStack(spacing: DS.Space.l) {
            entry(dashed: false, text: "knowledge.map.legend.docs", help: "knowledge.map.legend.docs.help")
            entry(dashed: true, text: "knowledge.map.legend.code", help: "knowledge.map.legend.code.help")
            Spacer(minLength: 0)
        }
        .padding(.horizontal, DS.Space.l)
        .padding(.top, DS.Space.s)
        .background(Color.ds.bgContent)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(ShellText.knowledge("knowledge.map.legend.a11y")))
    }

    private func entry(dashed: Bool, text: String.LocalizationValue, help: String.LocalizationValue) -> some View {
        HStack(spacing: DS.Space.xs) {
            Path { $0.move(to: CGPoint(x: 0, y: 1)); $0.addLine(to: CGPoint(x: 26, y: 1)) }
                .stroke(Color.ds.labelSecondary, style: StrokeStyle(lineWidth: 2, lineCap: .round, dash: dashed ? [5, 4] : []))
                .frame(width: 26, height: 2)
                .accessibilityHidden(true)
            Text(ShellText.knowledge(text)).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
        }
        .help(Text(ShellText.knowledge(help)))
        .accessibilityElement(children: .combine)
        .accessibilityHint(Text(ShellText.knowledge(help)))
    }
}

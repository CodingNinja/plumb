import PlumbDesign
import SwiftUI

/// The quiet line under the map: what the lines are made from, how many weaker ones are left out, and the zoom buttons.
/// The same sentence sits under every state of the map (not ready, no connections), so nobody takes the picture for more
/// than it is.
struct SystemsMapBar: View {
    @Environment(\.wordRegister) private var register
    var moreEdges = 0
    var zoomIn: (() -> Void)?
    var zoomOut: (() -> Void)?
    var fit: (() -> Void)?

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(ShellText.knowledge("knowledge.map.basis"))
                if moreEdges > 0 {
                    Text(SystemsMapText.resource("systems.map.more \(moreEdges)")).monospacedDigit()
                }
            }
            .font(Font.ds.caption)
            .foregroundStyle(Color.ds.labelSecondary)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            if let zoomIn, let zoomOut, let fit {
                HStack(spacing: DS.Space.xxs) {
                    button("systems.map.zoomOut", help: "systems.map.zoomOut.help", symbol: "minus.magnifyingglass", action: zoomOut)
                    button("systems.map.fit", help: register == .plain ? "systems.plain.map.fit.help" : "systems.map.fit.help", symbol: "arrow.up.left.and.down.right.magnifyingglass", action: fit)
                    button("systems.map.zoomIn", help: "systems.map.zoomIn.help", symbol: "plus.magnifyingglass", action: zoomIn)
                }
                .accessibilityElement(children: .contain)
            }
        }
        .padding(.horizontal, DS.Space.l)
        .padding(.vertical, DS.Space.s)
        .background(Color.ds.bgContent)
    }

    private func button(_ title: String.LocalizationValue, help: String.LocalizationValue, symbol: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Label { Text(SystemsMapText.resource(title)) } icon: { Image(systemName: symbol) }
                .labelStyle(.iconOnly)
        }
        .buttonStyle(.borderless)
        .controlSize(.regular)
        .help(Text(SystemsMapText.resource(help)))
    }
}

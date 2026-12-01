import PlumbDesign
import SwiftUI

/// A code peek: current lines in SF Mono with their numbers; with a mini-diff, added lines carry a plus and a green
/// wash, removed lines a minus and a red wash and a strike. The marks carry the meaning; the washes only reinforce
/// it, so it reads in grayscale (APP_DESIGN 4.1.1). Lines never wrap: a long line truncates in the middle of nothing,
/// at its end.
struct ThreadCodeView: View {
    let lines: ThreadPeekLines

    private static let numberWidth: CGFloat = 30
    private static let markWidth: CGFloat = 12

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if lines.hiddenBefore > 0 {
                more(lines.hiddenBefore)
            }
            ForEach(lines.lines) { line in
                row(line)
            }
            if lines.hiddenAfter > 0 {
                more(lines.hiddenAfter)
            }
        }
        .padding(.vertical, DS.Space.xs)
        .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: DS.Radius.s, style: .continuous))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Self.spoken(lines))
    }

    private func row(_ line: ThreadPeekLine) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
            Text(verbatim: line.number.map(String.init) ?? "")
                .font(Font.ds.codeUI)
                .foregroundStyle(Color.ds.labelTertiary)
                .frame(width: Self.numberWidth, alignment: .trailing)
            Text(verbatim: Self.mark(line.kind))
                .font(Font.ds.codeUI)
                .foregroundStyle(Self.tint(line.kind) ?? Color.ds.labelTertiary)
                .frame(width: Self.markWidth)
            Text(verbatim: line.text.isEmpty ? " " : line.text)
                .font(Font.ds.codeUI)
                .foregroundStyle(line.kind == .removed ? Color.ds.labelSecondary : Color.ds.labelPrimary)
                .strikethrough(line.kind == .removed)
                .lineLimit(1)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, DS.Space.xs)
        .background((Self.tint(line.kind) ?? .clear).opacity(0.16))
    }

    private func more(_ count: Int) -> some View {
        Text(verbatim: ThreadText.format("code.more", "\u{2026} %d more", count))
            .font(Font.ds.caption)
            .foregroundStyle(Color.ds.labelTertiary)
            .padding(.horizontal, DS.Space.s)
    }

    static func mark(_ kind: ThreadPeekLine.Kind) -> String {
        switch kind {
        case .context: ""
        case .added: "+"
        case .removed: "\u{2212}"
        }
    }

    static func tint(_ kind: ThreadPeekLine.Kind) -> Color? {
        switch kind {
        case .context: nil
        case .added: Color.ds.signalOk
        case .removed: Color.ds.signalAct
        }
    }

    /// "3 lines, 1 added, 1 removed since verified".
    static func spoken(_ lines: ThreadPeekLines) -> String {
        let added = lines.lines.filter { $0.kind == .added }.count
        let removed = lines.lines.filter { $0.kind == .removed }.count
        var parts = [ThreadText.format("code.a11y.lines", "Lines shown: %d", lines.lines.count)]
        if added > 0 {
            parts.append(ThreadText.format("code.a11y.added", "Added since verified: %d", added))
        }
        if removed > 0 {
            parts.append(ThreadText.format("code.a11y.removed", "Removed since verified: %d", removed))
        }
        return parts.joined(separator: ", ")
    }
}

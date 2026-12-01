import PlumbDesign
import SwiftUI

/// One line of a unified diff as the review shows it.
struct ProposalDiffLine: Identifiable, Equatable, Sendable {
    enum Kind: Equatable, Sendable { case added, removed, context, hunk }

    let id: Int
    let kind: Kind
    let text: String

    /// The lines of `patch` without the `---`/`+++` file headers (the card names the file already).
    static func lines(of patch: String) -> [ProposalDiffLine] {
        var out: [ProposalDiffLine] = []
        // "\r\n" is one Character in Swift: split on any newline so CRLF files read line by line.
        for raw in patch.split(omittingEmptySubsequences: false, whereSeparator: \.isNewline) {
            var line = String(raw)
            if line.hasSuffix("\r") { line.removeLast() }
            if line.hasPrefix("--- ") || line.hasPrefix("+++ ") || line.hasPrefix("diff ") || line.hasPrefix("index ") { continue }
            if line.hasPrefix("\\") { continue } // "\ No newline at end of file"
            let kind: Kind
            var text = line
            switch line.first {
            case "+": kind = .added; text.removeFirst()
            case "-": kind = .removed; text.removeFirst()
            case "@": kind = .hunk
            case " ": kind = .context; text.removeFirst()
            default:
                if line.isEmpty && out.isEmpty { continue }
                kind = .context
            }
            out.append(ProposalDiffLine(id: out.count, kind: kind, text: text))
        }
        while let last = out.last, last.kind == .context, last.text.isEmpty { out.removeLast() }
        return out
    }
}

/// The change as removed and added lines (APP_DESIGN 4.5.20): monospaced, with − and + in the gutter as well as the
/// tint (so it reads in grayscale and with Differentiate Without Color), and each line spoken as "Added: …".
struct ProposalDiffView: View {
    static let maxLines = 2_000

    let lines: [ProposalDiffLine]

    init(patch: String) {
        lines = ProposalDiffLine.lines(of: patch)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            LazyVStack(alignment: .leading, spacing: 0) {
                ForEach(lines.prefix(Self.maxLines)) { line in
                    row(line)
                }
            }
            if lines.count > Self.maxLines {
                Text(verbatim: ProposalText.diffTruncated(Self.maxLines))
                    .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    .padding(DS.Space.s)
            }
        }
        .padding(.vertical, DS.Space.xs)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.ds.bgSunken)
        .clipShape(RoundedRectangle(cornerRadius: DS.Radius.s, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: DS.Radius.s, style: .continuous).strokeBorder(Color.ds.separator))
        .textSelection(.enabled)
    }

    @ViewBuilder private func row(_ line: ProposalDiffLine) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Text(verbatim: gutter(line.kind))
                .foregroundStyle(tint(line.kind))
                .frame(width: 12, alignment: .center)
                .accessibilityHidden(true)
            Text(verbatim: line.text.isEmpty ? " " : line.text)
                .foregroundStyle(line.kind == .hunk ? Color.ds.labelTertiary : Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        .font(Font.ds.codeUI)
        .padding(.horizontal, DS.Space.s)
        .padding(.vertical, 1)
        .background(background(line.kind))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: spoken(line)))
        .accessibilityHidden(line.kind == .hunk)
    }

    private func gutter(_ kind: ProposalDiffLine.Kind) -> String {
        switch kind {
        case .added: "+"
        case .removed: "−"
        case .context, .hunk: " "
        }
    }

    private func tint(_ kind: ProposalDiffLine.Kind) -> Color {
        switch kind {
        case .added: Color.ds.signalOk
        case .removed: Color.ds.signalUrgent
        case .context, .hunk: Color.ds.labelTertiary
        }
    }

    private func background(_ kind: ProposalDiffLine.Kind) -> Color {
        switch kind {
        case .added: Color.ds.signalOk.opacity(0.12)
        case .removed: Color.ds.signalUrgent.opacity(0.12)
        case .context, .hunk: Color.clear
        }
    }

    private func spoken(_ line: ProposalDiffLine) -> String {
        let text = line.text.trimmingCharacters(in: .whitespaces).isEmpty ? ProposalText.diffBlank : line.text
        switch line.kind {
        case .added: return ProposalText.diffAdded(text)
        case .removed: return ProposalText.diffRemoved(text)
        case .context, .hunk: return ProposalText.diffUnchanged(text)
        }
    }
}

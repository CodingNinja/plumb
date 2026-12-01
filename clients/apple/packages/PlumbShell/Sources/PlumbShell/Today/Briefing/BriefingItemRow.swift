import AppKit
import PlumbDesign
import SwiftUI

/// One line of Later or Resolved this week in the briefing. The claim has a line of its own (two lines at most, the tail
/// cut, never the subject), where it is and how old sits below it, and nothing is dimmed: older things read in the
/// secondary text style, so the contrast stays whatever the system sets (Increase Contrast included).
/// Right-click or ⌘C copies it; the full claim is the tooltip.
struct BriefingItemRow: View, Equatable {
    let row: TodayRowData
    let now: Date
    /// Resolved this week reads quieter than Later: the same row in the secondary style.
    var isQuiet = false

    nonisolated static func == (lhs: BriefingItemRow, rhs: BriefingItemRow) -> Bool {
        lhs.row == rhs.row && lhs.isQuiet == rhs.isQuiet
            && TodayAge(from: lhs.row.createdAt, to: lhs.now) == TodayAge(from: rhs.row.createdAt, to: rhs.now)
    }

    /// What Copy puts on the clipboard.
    var copyText: String {
        [row.title, row.subject, row.repoName].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: "\n")
    }

    var body: some View {
        HStack(alignment: .top, spacing: DS.Space.s) {
            TodayKindTile(kind: row.kind).help(Text(verbatim: row.kind.word))
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: row.title)
                    .font(Font.ds.bodyEmph)
                    .foregroundStyle(isQuiet ? Color.ds.labelSecondary : Color.ds.labelPrimary)
                    .strikethrough(row.isResolving)
                    .lineLimit(2)
                    .truncationMode(.tail)
                HStack(spacing: DS.Space.xsPlus) {
                    Text(verbatim: row.kind.word).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    DSPill(row.repoName, compact: true)
                    Text(verbatim: TodayAge(from: row.createdAt, to: now).compact)
                        .font(Font.ds.caption.monospacedDigit())
                        .foregroundStyle(Color.ds.labelSecondary)
                }
                if let line = row.strongestEvidence {
                    HStack(spacing: DS.Space.xsPlus) {
                        DSBasisMark(line.basis)
                        Text(verbatim: line.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                            .lineLimit(1).truncationMode(.tail)
                    }
                }
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
        .frame(maxWidth: .infinity, alignment: .leading)
        .opacity(row.isResolving ? 0.5 : 1)
        .contentShape(Rectangle())
        .help(Text(verbatim: row.title))
        .contextMenu {
            Button {
                let board = NSPasteboard.general
                board.clearContents()
                board.setString(copyText, forType: .string)
            } label: { Text(ShellText.today("today.card.copy")) }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: TodayItemSpeech.sentence(row: row, actor: nil, suggestion: nil, now: now)))
    }
}

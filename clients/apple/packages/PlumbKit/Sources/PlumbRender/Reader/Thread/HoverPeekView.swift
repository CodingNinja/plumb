import PlumbDesign
import SwiftUI

/// The inside of a hover peek (the popover's content): static, no buttons, readable at a glance. Code gets the Thread's
/// code view with its mini-diff, a document link its knowledge card, a footnote its text.
struct HoverPeekView: View {
    let content: HoverPeekContent

    static let width: CGFloat = 340

    var body: some View {
        Group {
            switch content {
            case let .code(peek): code(peek)
            case let .document(card): KnowledgeCard(card).frame(width: KnowledgeCard.maxWidth)
            case let .footnote(text): footnote(text)
            case let .notice(text): notice(text)
            }
        }
        .padding(DS.Space.m)
        .frame(width: Self.width, alignment: .topLeading)
        .background(Color.ds.bgRaised)
        .fixedSize(horizontal: false, vertical: true)
    }

    private func code(_ peek: HoverCodePeek) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: peek.title)
                    .font(Font.ds.codeUI)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .lineLimit(1)
                if let subtitle = peek.subtitle {
                    Text(verbatim: subtitle)
                        .font(Font.ds.caption)
                        .foregroundStyle(Color.ds.labelTertiary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                if peek.changedSinceVerified {
                    Text(verbatim: ThreadText.string("row.changed", "Changed since verified"))
                        .font(Font.ds.caption)
                        .foregroundStyle(Color.ds.signalWatch)
                }
            }
            if peek.lines.isEmpty {
                notice(ThreadText.string("peek.noLines", "There are no lines to show."))
            } else {
                ThreadCodeView(lines: peek.lines)
            }
        }
    }

    private func footnote(_ text: String) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: ThreadText.string("footnote.title", "Footnote"))
                .font(Font.ds.sectionLabel)
                .foregroundStyle(Color.ds.labelSecondary)
            Text(verbatim: text)
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .accessibilityElement(children: .combine)
    }

    private func notice(_ text: String) -> some View {
        Text(verbatim: text)
            .font(Font.ds.callout)
            .foregroundStyle(Color.ds.labelSecondary)
            .fixedSize(horizontal: false, vertical: true)
    }
}

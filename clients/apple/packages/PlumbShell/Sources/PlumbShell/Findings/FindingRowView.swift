import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI

/// One finding in a list: how urgent, what is wrong, where, and where it stands. VoiceOver reads it as one sentence with
/// how it is known as the value.
struct FindingRowView: View {
    let row: FindingRow

    private var isPossible: Bool { FindingCardState(row.state) == .suspected }

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            SeverityGlyph(DSSeverity(row.severity)).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: row.title).font(Font.ds.body).lineLimit(2).fixedSize(horizontal: false, vertical: true)
                let place = FindingsWords.place(of: row)
                if !place.isEmpty {
                    Text(verbatim: place).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary)
                        .lineLimit(1).truncationMode(.middle)
                }
            }
            Spacer(minLength: DS.Space.s)
            DSBasisMark(DSBasis(row.basis)).help(FindingsWords.basis(row.basis))
            DSPill(
                FindingsWords.state(row.state), variant: isPossible ? .dashed : .outline,
                tint: isPossible ? Color.ds.hypothesis : Color.ds.labelSecondary, compact: true
            )
            .help(FindingsWords.stateHelp(row.state))
        }
        .padding(.vertical, DS.Space.xxs)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(FindingsWords.spokenRow(row))
        .accessibilityValue(FindingsWords.basis(row.basis))
    }
}

/// A section heading: the group's name and how many rows it holds, with the group's one-line note when it has one.
struct FindingSectionHeader: View {
    let section: FindingSection
    var selectAll: (() -> Void)?

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            HStack(spacing: DS.Space.s) {
                Text(verbatim: section.title).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
                Text(section.rows.count, format: .number).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelTertiary).monospacedDigit()
                Spacer(minLength: 0)
                if let selectAll {
                    Button { selectAll() } label: { Text(ShellText.findings("findings.selectGroup")) }
                        .buttonStyle(.link).font(Font.ds.caption)
                        .help(Text(ShellText.findings("findings.selectGroup.help")))
                }
            }
            if let note = section.note {
                Text(verbatim: note).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).textCase(nil)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
    }
}

import PlumbClient
import PlumbDesign
import SwiftUI

/// The ways a decision could go, one row each, with the key that picks it. Under them, "Something else" for a person's
/// own words. Picking records the decision at once and the review moves on, as Mail does when a message is filed.
struct DecisionOptionsView: View {
    let options: [ProposalOption]
    let canChoose: Bool
    let pick: (String) -> Void
    let ownWords: (String) -> Void

    @State private var words = ""

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: DecisionText.choicesHeading).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                .help(Text(verbatim: DecisionText.choicesHelp))
                .accessibilityAddTraits(.isHeader)
                .accessibilityHint(Text(verbatim: DecisionText.choicesHelp))
            ForEach(Array(options.enumerated()), id: \.element.id) { index, option in
                row(index: index, option: option)
            }
            if canChoose { ownWordsField }
        }
        .accessibilityIdentifier("decision.options")
    }

    private func row(index: Int, option: ProposalOption) -> some View {
        HStack(alignment: .top, spacing: DS.Space.s) {
            Text(verbatim: "\(index + 1)").font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary)
                .frame(width: 18, height: 18)
                .background(Color.ds.bgContent, in: RoundedRectangle(cornerRadius: DS.Radius.xs, style: .continuous))
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                HStack(spacing: DS.Space.xs) {
                    Text(verbatim: option.label).font(Font.ds.headline).foregroundStyle(Color.ds.labelPrimary)
                        .fixedSize(horizontal: false, vertical: true)
                    if option.recommended {
                        Text(verbatim: DecisionText.recommended).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                            .help(Text(verbatim: DecisionText.recommendedHelp))
                    }
                    if let outcome = option.outcome, !outcome.isEmpty {
                        Text(verbatim: outcome == "chosen" ? DecisionText.chosen : DecisionText.considered)
                            .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    }
                }
                if let summary = option.summary, !summary.isEmpty {
                    Text(verbatim: summary).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                if let why = option.why, !why.isEmpty {
                    HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                        DSBasisMark(.attested, showsLabel: true)
                        Text(verbatim: why).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            Spacer(minLength: DS.Space.s)
            Button(DecisionText.choose) { pick(option.id) }
                .disabled(!canChoose)
                .help(Text(verbatim: DecisionText.chooseHelp(index + 1)))
        }
        .padding(DS.Space.s)
        .background(Color.ds.bgContent, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
        .accessibilityElement(children: .contain)
    }

    private var ownWordsField: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: DecisionText.ownWordsHeading).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                .padding(.top, DS.Space.xs)
            HStack(alignment: .top, spacing: DS.Space.s) {
                TextField(DecisionText.ownWordsPrompt, text: $words, axis: .vertical)
                    .lineLimit(1...4)
                    .textFieldStyle(.roundedBorder)
                    .onSubmit(send)
                    .accessibilityLabel(Text(verbatim: DecisionText.ownWordsPrompt))
                Button(DecisionText.ownWordsButton, action: send)
                    .disabled(words.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    .help(Text(verbatim: DecisionText.ownWordsHelp))
            }
        }
    }

    private func send() {
        let text = words.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }
        words = ""
        ownWords(text)
    }
}

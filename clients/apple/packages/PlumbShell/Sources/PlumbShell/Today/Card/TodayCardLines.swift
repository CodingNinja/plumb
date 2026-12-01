import PlumbDesign
import SwiftUI

extension HypothesisData {
    /// "adjudicate@3" is prompt version 3; a string without a number is version 0.
    var promptNumber: Int {
        let digits = promptVersion.reversed().prefix(while: \.isNumber).reversed()
        return Int(String(digits)) ?? 0
    }
}

/// One evidence line: its BasisMark, the sentence, and (when asked) the chips of the references it names. Hover or
/// ⌥-click shows the derivation (the Why? popover).
struct TodayEvidenceLine: View {
    let line: EvidenceLineData
    let showsChips: Bool
    let openEvidence: ((FindingEvidence) -> Void)?

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                DSBasisMark(line.basis)
                Text(verbatim: line.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .dsWhy { TodayWhyContent(basis: line.basis, text: line.text) }
            if showsChips {
                let chips = TodayCardEvidence.chips(in: line.text)
                if !chips.isEmpty {
                    TodayFlow(spacing: DS.Space.xs) {
                        ForEach(chips) { chip in
                            EvidenceChip(chip.kind, text: chip.text) { openEvidence?(chip) }
                        }
                    }
                    .padding(.leading, DS.Space.l)
                }
            }
        }
    }
}

/// The derivation shown by the Why? popover of a line.
struct TodayWhyContent: View {
    @Environment(\.wordRegister) private var register
    let basis: DSBasis
    let text: String

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            DSBasisMark(basis, showsLabel: true)
            Text(verbatim: derivation).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            Text(verbatim: text).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: 320, alignment: .leading)
    }

    private var derivation: String {
        switch basis {
        case .observed: TodayCardText.string("card.why.observed")
        case .inferred: TodayCardText.string("card.why.inferred")
        case .hypothesis: TodayCardText.string("card.why.hypothesis")
        case .judged: TodayCardText.string("card.why.judged")
        case .attested: TodayCardText.string(register == .plain ? "card.plain.why.attested" : "card.why.attested")
        }
    }
}

/// The AI line: HypothesisMark, the sentence, and where it came from ("on-device · prompt v3 · 03:52").
struct TodayHypothesisLine: View {
    let hypothesis: HypothesisData

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            DSHypothesisMark(model: hypothesis.model, promptVersion: hypothesis.promptNumber, date: hypothesis.generatedAt)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: hypothesis.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
                HStack(spacing: 0) {
                    Text(verbatim: "(" + TodayCardText.format("card.hypothesis.prefix", hypothesis.model, String(hypothesis.promptNumber)))
                    Text(hypothesis.generatedAt, format: .dateTime.hour(.twoDigits(amPM: .omitted)).minute())
                    Text(verbatim: ")")
                }
                .font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .dsWhy { TodayWhyContent(basis: .hypothesis, text: hypothesis.text) }
    }
}

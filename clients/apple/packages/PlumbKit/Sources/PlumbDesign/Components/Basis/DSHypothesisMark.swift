import SwiftUI

/// `sparkles` (small, sized from the badge text) in iris plus "Hypothesis"; the tooltip names the model, prompt version and date.
public struct DSHypothesisMark: View {
    private let model: String
    private let promptVersion: Int
    private let date: Date

    public init(model: String, promptVersion: Int, date: Date) {
        self.model = model
        self.promptVersion = promptVersion
        self.date = date
    }

    public var body: some View {
        let label = BasisText.label(.hypothesis)
        HStack(spacing: DS.Space.xxs) {
            DS.Symbol.Provenance.aiHypothesis.image.font(Font.ds.badge).imageScale(.small).foregroundStyle(Color.ds.hypothesis)
            Text(verbatim: label).font(Font.ds.badge).foregroundStyle(.dsSecondary)
        }
        .help(BasisText.hypothesisHelp(model: model, promptVersion: promptVersion, date: date))
        .dsA11yGlyph(
            BasisText.hypothesisAccessibility(model: model),
            role: .text,
            hint: BasisText.hypothesisHelp(model: model, promptVersion: promptVersion, date: date)
        )
        .accessibilityInputLabels([label])
    }
}

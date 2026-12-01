import SwiftUI

/// The verification seal (APP_DESIGN §5.4.5): filled check seal when verified, outline when drifted, crossed when the
/// evidence is broken, a dashed outline with sparkles when an AI flagged the text, and the words "Never verified" when
/// there was no verification. State swaps replace the symbol (`.symbolEffect(.replace)`), the one allowed symbol effect.
public struct ValidityMark: View {
    public let state: DSValidity
    public let signalIsAI: Bool
    public let reason: String?

    @Environment(\.dsAppearance) private var appearance

    public init(_ state: DSValidity, signalIsAI: Bool = false, reason: String? = nil) {
        self.state = state
        self.signalIsAI = signalIsAI
        self.reason = reason
    }

    public var body: some View {
        content
            .dsAnimation(DS.Motion.quick, value: state)
            .accessibilityElement()
            .accessibilityLabel(state.spokenLabel(reason: reason))
            .help(SignalText.spoken(state.word, reason: reason) + ". " + state.help)
            // A role: an element with a label and no trait is "Other", which the accessibility audit flags.
            .accessibilityAddTraits(state.symbol == nil ? .isStaticText : .isImage)
    }

    @ViewBuilder
    private var content: some View {
        if let symbol = state.symbol {
            Image(systemName: symbol.name)
                .font(.system(size: 14))
                .foregroundStyle(state.tone.color)
                .contentTransition(.symbolEffect(.replace))
                .overlay { aiMarks }
        } else {
            Text(verbatim: state.word)
                .font(Font.ds.caption)
                .foregroundStyle(Color.ds.labelTertiary)
        }
    }

    /// A dashed ring around the seal and a sparkle when the suspicion comes from an AI check.
    @ViewBuilder
    private var aiMarks: some View {
        if state == .suspectedInaccurate, signalIsAI {
            Color.clear.dsBasisStroke(.hypothesis, in: Circle())
                .padding(-DS.Space.xxs)
            Image(systemName: DS.Symbol.Provenance.aiHypothesis.name)
                .font(.system(size: 9))
                .foregroundStyle(Color.ds.hypothesis)
                .offset(x: DS.Space.s, y: -DS.Space.s)
        }
    }
}

import SwiftUI

/// A reference to evidence (APP_DESIGN §5.7.1): the kind's glyph and the target in mono, a watch dot when the evidence
/// changed since the claim was verified. Activating it runs `action` (open the source line).
public struct EvidenceChip: View {
    public let kind: EvidenceKind
    public let text: String
    public let changedSinceVerification: Bool
    public let action: () -> Void

    public init(_ kind: EvidenceKind, text: String, changedSinceVerification: Bool = false, action: @escaping () -> Void) {
        self.kind = kind
        self.text = text
        self.changedSinceVerification = changedSinceVerification
        self.action = action
    }

    public static func spokenLabel(kind: EvidenceKind, text: String, changedSinceVerification: Bool) -> String {
        let evidence = SignalText.sig("evidence.prefix", "Evidence") + ": " + kind.word + " " + text
        return SignalText.spoken(evidence, reason: changedSinceVerification ? SignalText.sig("evidence.changed", "Changed since verified") : nil)
    }

    public var body: some View {
        Button(action: action) {
            HStack(spacing: DS.Space.xs) {
                Image(systemName: kind.symbolName)
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                Text(verbatim: text)
                    .font(Font.ds.captionMono)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                if changedSinceVerification {
                    Circle().fill(Color.ds.signalWatch)
                        .frame(width: 6, height: 6)
                }
            }
            .padding(.horizontal, DS.Space.s)
            .frame(height: DS.Metric.evidenceChipHeight)
            .background(Color.ds.bgSunken, in: RoundedRectangle(cornerRadius: DS.Radius.s))
            .contentShape(RoundedRectangle(cornerRadius: DS.Radius.s))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Self.spokenLabel(kind: kind, text: text, changedSinceVerification: changedSinceVerification))
        .help(SignalText.sig("evidence.help", "Evidence this document cites. Click to open it at the exact line.") + (changedSinceVerification ? " " + SignalText.sig("evidence.changed.help", "It has changed since the document was last checked.") : ""))
        .accessibilityHint(SignalText.sig("evidence.hint", "Opens the source line"))
    }
}

import SwiftUI
#if canImport(AppKit)
import AppKit
#endif

/// The 8pt gutter marker of a claim (APP_DESIGN §5.7.6): supported disc, evidence-changed half disc, contradicted ring
/// with a notch, unsupported dashed ring, not-checked-yet question-mark ring, certainty arrow, refuted outline cross.
public struct ClaimMarker: View {
    public let state: DSClaimState
    public let reason: String?
    @Environment(\.dsAppearance) private var appearance

    public init(_ state: DSClaimState, reason: String? = nil) {
        self.state = state
        self.reason = reason
    }

    public var body: some View {
        SignalShapesView(shapes: SignalArt.shapes(for: state, increaseContrast: appearance.increaseContrast))
            .accessibilityElement()
            .accessibilityLabel(state.spokenLabel(reason: reason))
            .help(SignalText.spoken(state.word, reason: reason) + ". " + state.help)
    }
}

#if canImport(AppKit)
public extension ClaimMarker {
    /// The marker as an image for a TextKit layout fragment, resolved for `appearance`.
    @MainActor
    static func image(_ state: DSClaimState, appearance: NSAppearance, increaseContrast: Bool = false, reason: String? = nil) -> NSImage {
        SignalArt.image(SignalArt.shapes(for: state, increaseContrast: increaseContrast), appearance: appearance, description: state.spokenLabel(reason: reason))
    }
}
#endif

/// Up to three markers on one sentence, then "+n" (APP_DESIGN §5.7.6).
public struct ClaimMarkerStack: View {
    public static let limit = 3

    public let states: [DSClaimState]
    public let reason: String?

    public init(_ states: [DSClaimState], reason: String? = nil) {
        self.states = states
        self.reason = reason
    }

    /// How many markers are drawn and how many collapse into "+n".
    public static func split(count: Int) -> (shown: Int, more: Int) {
        (min(count, limit), max(count - limit, 0))
    }

    public static func spokenLabel(_ states: [DSClaimState], reason: String? = nil) -> String {
        let count = states.count
        let heading = String(format: SignalText.sig("claim.stack.count", "%lld claims"), count)
        let list = states.map(\.word).joined(separator: ", ")
        return SignalText.spoken(heading, number: list, reason: reason)
    }

    public var body: some View {
        let parts = Self.split(count: states.count)
        HStack(spacing: DS.Space.xxs) {
            ForEach(Array(states.prefix(parts.shown).enumerated()), id: \.offset) { _, state in
                ClaimMarker(state)
            }
            if parts.more > 0 {
                Text(verbatim: SignalText.more(parts.more))
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Self.spokenLabel(states, reason: reason))
    }
}

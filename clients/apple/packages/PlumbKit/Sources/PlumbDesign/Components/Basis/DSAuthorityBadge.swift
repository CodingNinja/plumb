import SwiftUI

/// The authority badge (APP_DESIGN §4.1.3, §5.4.6): six labels plus Contested. Current renders nothing (restraint).
/// `reason` is the explanation shown in a hover popover and read by VoiceOver ("declared in frontmatter ...").
public struct DSAuthorityBadge: View {
    private let authority: DSAuthority
    private let inferred: Bool
    private let successor: String?
    private let openSuccessor: (() -> Void)?
    private let reason: String?
    private let compact: Bool

    public init(
        _ authority: DSAuthority,
        inferred: Bool = false,
        successor: String? = nil,
        openSuccessor: (() -> Void)? = nil,
        reason: String? = nil,
        compact: Bool = false
    ) {
        self.authority = authority
        self.inferred = inferred
        self.successor = successor
        self.openSuccessor = openSuccessor
        self.reason = reason
        self.compact = compact
    }

    public var body: some View {
        if authority != .current {
            badge
                .dsWhy(isEnabled: reason != nil) { Text(verbatim: reason ?? "").font(Font.ds.callout).frame(maxWidth: 280, alignment: .leading) }
                .accessibilityElement(children: authority == .superseded && openSuccessor != nil ? .contain : .ignore)
                .accessibilityLabel(accessibilityText)
                .accessibilityAddTraits(.isStaticText)
                .help(accessibilityText)
        }
    }

    @ViewBuilder private var badge: some View {
        let title = BasisText.label(authority)
        switch authority {
        case .sourceOfTruth:
            DSPill(
                title,
                symbol: DS.Symbol.Authority.sourceOfTruth,
                variant: inferred ? .dashed : .filled,
                tint: Color.ds.labelPrimary,
                onTint: Color.ds.bgWindow,
                compact: compact
            )
        case .current:
            EmptyView()
        case .proposal:
            DSPill(title, symbol: DS.Symbol.Authority.proposal, variant: .dashed, compact: compact)
        case .workingNotes:
            DSPill(title, symbol: DS.Symbol.Authority.workingNotes, variant: .text, compact: compact)
        case .historical:
            DSPill(title, symbol: DS.Symbol.Authority.historical, variant: .outline, tint: Color.ds.temporalHistorical, compact: compact)
        case .superseded:
            DSPill(title, symbol: DS.Symbol.Authority.superseded, variant: .text, tint: Color.ds.labelTertiary, compact: compact) { successorView }
        case .contested:
            DSPill(title, symbol: DS.Symbol.Authority.contested, variant: .outline, tint: Color.ds.signalAct, compact: compact)
        }
    }

    @ViewBuilder private var successorView: some View {
        if let successor {
            Text(verbatim: BasisText.string("authority.superseded.arrow"))
            if let openSuccessor {
                Button(action: openSuccessor) { Text(verbatim: successor).fontWeight(.bold).underline() }
                    .buttonStyle(.plain)
                    .accessibilityHint(String(format: BasisText.string("authority.successor.open"), successor))
                    .accessibilityInputLabels([successor])
            } else {
                Text(verbatim: successor).fontWeight(.bold)
            }
        }
    }

    private var accessibilityText: String {
        let state: String = switch authority {
        case .sourceOfTruth: BasisText.string(inferred ? "authority.sourceOfTruth.inferred.a11y" : "authority.sourceOfTruth.declared.a11y")
        case .superseded: successor.map { String(format: BasisText.string("authority.superseded.a11y"), $0) } ?? BasisText.string("authority.superseded.noSuccessor.a11y")
        case .contested: BasisText.string("authority.contested.a11y")
        case .current, .proposal, .workingNotes, .historical: BasisText.label(authority)
        }
        guard let reason else { return state }
        return String(format: BasisText.string("authority.reason.a11y"), state, reason)
    }
}

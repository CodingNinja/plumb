import SwiftUI

/// Semantic aliases: the spec's `A -> B` rows (APP_DESIGN §5.4.2 to §5.4.8). Each is a member pointing at a base
/// token, so there are no new hexes and the high-contrast variants come along.
public extension DSColors {
    // Freshness bands (§5.4.3).
    var freshnessFresh: Color { signalOk }
    var freshnessDrifting: Color { signalWatch }
    var freshnessStale: Color { signalAct }
    var freshnessUnknown: Color { labelTertiary }

    // Severity (§5.4.4).
    var severityCritical: Color { signalUrgent }
    var severityHigh: Color { signalAct }
    var severityMedium: Color { signalWatch }
    var severityLow: Color { signalLow }
    var severityInfo: Color { labelTertiary }

    // Validity (§5.4.5); `validity.verified` is its own token.
    var validityDrifted: Color { signalWatch }
    var validityEvidenceBroken: Color { signalAct }
    var validitySuspected: Color { signalWatch }

    /// Info / unknown (§5.4.2).
    var signalNeutral: Color { labelTertiary }
    /// "Agent says" outline glyph (§5.4.8).
    var attested: Color { labelSecondary }
}

public extension DSPlatformColors {
    var freshnessFresh: DSPlatformColor { signalOk }
    var freshnessDrifting: DSPlatformColor { signalWatch }
    var freshnessStale: DSPlatformColor { signalAct }
    var freshnessUnknown: DSPlatformColor { labelTertiary }
    var severityCritical: DSPlatformColor { signalUrgent }
    var severityHigh: DSPlatformColor { signalAct }
    var severityMedium: DSPlatformColor { signalWatch }
    var severityLow: DSPlatformColor { signalLow }
    var severityInfo: DSPlatformColor { labelTertiary }
    var validityDrifted: DSPlatformColor { signalWatch }
    var validityEvidenceBroken: DSPlatformColor { signalAct }
    var validitySuspected: DSPlatformColor { signalWatch }
    var signalNeutral: DSPlatformColor { labelTertiary }
    var attested: DSPlatformColor { labelSecondary }
}

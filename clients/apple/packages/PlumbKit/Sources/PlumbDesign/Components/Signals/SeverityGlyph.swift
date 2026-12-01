import SwiftUI

/// The inline severity glyph (APP_DESIGN §5.4.4): octagon, triangle, diamond, small circle, info. Shape carries the
/// severity, colour confirms it.
public struct SeverityGlyph: View {
    public let severity: DSSeverity
    public let reason: String?

    public init(_ severity: DSSeverity, reason: String? = nil) {
        self.severity = severity
        self.reason = reason
    }

    public var body: some View {
        Image(systemName: severity.symbol.name)
            .font(.system(size: severity == .low ? 11 : 14))
            .foregroundStyle(severity.tone.color)
            .accessibilityElement()
            .accessibilityLabel(severity.spokenLabel(reason: reason))
            .help(severity.help)
    }
}

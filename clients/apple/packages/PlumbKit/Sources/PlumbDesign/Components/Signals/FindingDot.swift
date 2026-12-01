import SwiftUI
#if canImport(AppKit)
import AppKit
#endif

/// The 8pt severity shape for the reader gutter (APP_DESIGN §5.7.1): shape is severity, so it reads without colour.
public struct FindingDot: View {
    public let severity: DSSeverity
    public let reason: String?
    @Environment(\.dsAppearance) private var appearance
    private let reading = DSWordingReading()

    public init(_ severity: DSSeverity, reason: String? = nil) {
        self.severity = severity
        self.reason = reason
    }

    public var body: some View {
        SignalShapesView(shapes: SignalArt.shapes(for: severity, increaseContrast: appearance.increaseContrast))
            .accessibilityElement()
            .accessibilityLabel(Self.spokenLabel(severity, reason: reason, wording: reading.wording))
            .help(severity.help(wording: reading.wording))
    }

    public static func spokenLabel(_ severity: DSSeverity, reason: String? = nil, wording: DSWording = .current()) -> String {
        let prefix = wording == .plain ? SignalText.sig("finding.prefix.plain", "Thing to check") : SignalText.sig("finding.prefix", "Finding")
        return SignalText.spoken(prefix + ": " + severity.word, reason: reason)
    }
}

#if canImport(AppKit)
public extension FindingDot {
    /// The dot as an image for a TextKit layout fragment, resolved for `appearance`.
    @MainActor
    static func image(_ severity: DSSeverity, appearance: NSAppearance, increaseContrast: Bool = false, reason: String? = nil) -> NSImage {
        SignalArt.image(SignalArt.shapes(for: severity, increaseContrast: increaseContrast), appearance: appearance, description: spokenLabel(severity, reason: reason))
    }
}
#endif

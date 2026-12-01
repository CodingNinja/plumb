import Foundation
#if canImport(AppKit)
import AppKit
#else
import UIKit
#endif
import PlumbDesign
import SwiftUI

/// The Claims lens (APP_DESIGN §4.5.9, ⇧⌘K; §5.7.6): every claim's span gets a 6-10% tint in its state's colour and
/// an underline 3pt below the baseline, 1.5pt thick, dashed for unsupported and AI-extracted claims. Both are
/// TextKit 2 rendering attributes (§10.3), so turning the lens on or off never re-renders or re-installs the text.
///
/// Rendering attributes cannot set an underline's offset or thickness, so the underline is a Plumb rendering
/// attribute (`underlineKey`, value: the claim state's raw value) that the gutter decoration draws at the spec's
/// geometry (decisions/m6b-10-lens-underline.md). The tint is the system `.backgroundColor` rendering attribute.
/// Every other overlay keeps the base style's attributes.
public struct ClaimsLensStyle: ReaderOverlayStyling {
    /// The Plumb rendering attribute that marks a lens underline; its value is a `DSClaimState` raw value.
    public static let underlineKey = NSAttributedString.Key("plumb.claimsLens.underline")
    /// Tint strength (§5.7.6: 6-10%).
    public static let tintAlpha: CGFloat = 0.08
    /// Underline geometry (§5.7.6).
    public static let underlineOffset: CGFloat = 3
    public static let underlineThickness: CGFloat = 1.5

    public let base: any ReaderOverlayStyling

    public init(base: any ReaderOverlayStyling = ReaderOverlayStyle.standard) {
        self.base = base
    }

    @MainActor public func renderingAttributes(for overlay: RenderOverlay) -> [NSAttributedString.Key: Any]? {
        guard case let .claim(state) = overlay.state else {
            return base.renderingAttributes(for: overlay)
        }
        return [
            .backgroundColor: Self.tint(state),
            Self.underlineKey: state.rawValue,
        ]
    }

    /// The state's lens tint: its signal colour at `tintAlpha`, resolved for the appearance it is DRAWN in. A plain
    /// `withAlphaComponent` on an asset colour resolves once, against the system appearance at call time, so a window
    /// whose appearance differs from the system's (or a system that switched to Dark at sunset) got the wrong tint.
    public static func tint(_ state: DSClaimState) -> DSPlatformColor {
        let signal = color(state)
        #if canImport(AppKit) && !targetEnvironment(macCatalyst)
        return DSPlatformColor(name: nil) { appearance in
            var resolved = signal
            appearance.performAsCurrentDrawingAppearance {
                resolved = (signal.usingColorSpace(.sRGB) ?? signal).withAlphaComponent(tintAlpha)
            }
            return resolved
        }
        #else
        return DSPlatformColor { traits in signal.resolvedColor(with: traits).withAlphaComponent(tintAlpha) }
        #endif
    }

    /// The state's signal colour (the marker's colour, §5.7.6).
    public static func color(_ state: DSClaimState) -> DSPlatformColor {
        switch state {
        case .supported: DSPlatformColor.ds.signalOk
        case .evidenceChanged, .certaintyEscalation: DSPlatformColor.ds.signalWatch
        case .contradicted, .refuted: DSPlatformColor.ds.signalAct
        case .unsupported: DSPlatformColor.ds.labelTertiary
        case .aiUnchecked: DSPlatformColor.ds.labelTertiary
        }
    }

    /// Unsupported and not-checked-yet claims are "believed, not proven": their underline is dashed.
    public static func isDashed(_ state: DSClaimState) -> Bool {
        state == .unsupported || state == .aiUnchecked
    }

    /// The dash pattern of a dashed underline: the hypothesis stroke of the certainty grammar (§5.2).
    public static var dashPattern: [CGFloat] {
        DS.Stroke.style(for: .hypothesis).dash
    }
}

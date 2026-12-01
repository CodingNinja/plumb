import SwiftUI

public extension View {
    /// The only sanctioned way to apply `.glassProminent` (APP_DESIGN §5.12): at most one per screen. It carries the
    /// `ds.prominent` accessibility identifier so the design gate can count them.
    func dsProminent() -> some View {
        buttonStyle(.glassProminent)
            .accessibilityIdentifier(DS.prominentIdentifier)
    }
}

public extension DS {
    /// Accessibility identifier of the one prominent action on a screen.
    static let prominentIdentifier = "ds.prominent"
}

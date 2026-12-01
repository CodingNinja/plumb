import SwiftUI

/// The menu bar label: the template plumb bob for the model's state. Template means the system tints it for the
/// light and dark menu bar. No animation, ever (APP_DESIGN 4.10): state changes swap the symbol at once.
public struct MenuBarGlyph: View {
    private let model: MenuBarModel

    public init(model: MenuBarModel) {
        self.model = model
    }

    public var body: some View {
        Image(model.glyph.symbolName, bundle: .module)
            .renderingMode(.template)
            .transaction { $0.animation = nil }
            .accessibilityLabel(Text(model.glyphLabel))
    }
}

extension MenuBarGlyphState {
    /// The compiled symbol image, for tests and for hosts that need an `NSImage`.
    static func image(_ state: MenuBarGlyphState) -> NSImage? {
        Bundle.module.image(forResource: NSImage.Name(state.symbolName))
    }
}

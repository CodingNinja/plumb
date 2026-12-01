import QuickLook
import SwiftUI

/// Space is Quick Look on every list, as in Finder (spec §4.7). This is the one modifier for a list that has no preview
/// state of its own: Space opens `url` (the selected document's file) in the Quick Look panel; with no file it is ignored.
private struct QuickLookable: ViewModifier {
    let url: URL?
    @State private var preview: URL?

    func body(content: Content) -> some View {
        content.quickLooks($preview) { url }
    }
}

extension View {
    /// Space previews `url` in Quick Look (nothing when it is nil, so Space keeps its usual job).
    func quickLookable(url: URL?) -> some View {
        modifier(QuickLookable(url: url))
    }
}

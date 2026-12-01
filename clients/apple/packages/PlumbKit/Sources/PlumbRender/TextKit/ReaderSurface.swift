import Foundation
import PlumbDesign
import Synchronization

/// What layout fragments and attachments read while TextKit lays out and draws: the column geometry, the render
/// context, the installed decorations and the current overlays by block. The reader view (main actor) writes it;
/// TextKit objects that are not main-actor isolated read a copy. A Mutex keeps it Sendable without an unchecked
/// conformance (the TextKit bridge is the only one, APP_DESIGN §8.5).
final class ReaderSurface: Sendable {
    /// One overlay with its installed (UTF-16) range, nil when no installed text lies inside its source span.
    struct PlacedOverlay: Sendable, Hashable {
        var overlay: RenderOverlay
        var renderedRange: Range<Int>?
    }

    struct State: Sendable {
        var layout = ReaderColumnLayout(width: 0)
        var context = RenderContext.standard
        var decorations: [any FragmentDecoration] = []
        var overlaysByBlock: [String: [PlacedOverlay]] = [:]
        var appearance = DSAppearance()
    }

    private let state = Mutex(State())

    var snapshot: State { state.withLock { $0 } }

    var layout: ReaderColumnLayout { state.withLock { $0.layout } }

    func update(_ body: (inout State) -> Void) {
        state.withLock { body(&$0) }
    }

    /// The overlays a fragment of `blockID` covering `range` draws: the block's overlays that intersect the range,
    /// and those with no installed range (block-level markers) on the block's first fragment only.
    static func overlays(in state: State, blockID: String?, range: Range<Int>, firstOfBlock: Bool) -> [RenderOverlay] {
        guard let blockID, let placed = state.overlaysByBlock[blockID] else {
            return []
        }
        return placed.compactMap { item in
            if let rendered = item.renderedRange {
                return rendered.overlaps(range) || (rendered.isEmpty && range.contains(rendered.lowerBound)) ? item.overlay : nil
            }
            return firstOfBlock ? item.overlay : nil
        }
    }
}

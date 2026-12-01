import Foundation
import PlumbClient

/// The paragraphs that discuss the selected file or symbol, as search-hit overlays the reader draws and a position to
/// step through (APP_DESIGN 4.5.9: selecting a symbol scrolls the text to every paragraph discussing it). The hits
/// are block-level overlays on the blocks the daemon named, in the order the text reads. Blocks of a page that is not
/// installed yet are counted in `unloaded` and join when the page arrives (the next selection).
struct ThreadHighlight: Equatable, Sendable {
    struct Hit: Equatable, Sendable {
        var blockID: String
        /// UTF-8 offsets into the raw file.
        var source: Range<Int>
    }

    var rowID: String
    var hits: [Hit]
    var current: Int
    var unloaded: Int

    init?(row: ThreadRowModel, document: RenderDocument?) {
        guard let document else { return nil }
        let wanted = Set(row.blockIDs)
        let found = document.blocks.filter { wanted.contains($0.id) }
        guard !found.isEmpty else { return nil }
        rowID = row.id
        hits = found.map {
            Hit(blockID: $0.id, source: Int($0.sourceRange.startOffset) ..< max(Int($0.sourceRange.startOffset), Int($0.sourceRange.endOffset)))
        }
        current = 0
        unloaded = wanted.count - found.count
    }

    var count: Int { hits.count }
    var currentHit: Hit { hits[current] }
    var sourceOffset: Int { currentHit.source.lowerBound }

    /// "2 of 5".
    var positionText: String {
        ThreadText.format("highlight.position", "%d of %d", current + 1, count)
    }

    /// Moves to the next (or previous) paragraph, wrapping around the ends.
    mutating func step(_ delta: Int) {
        current = ((current + delta) % count + count) % count
    }

    var overlays: [RenderOverlay] {
        hits.enumerated().map { index, hit in
            RenderOverlay(
                id: "thread.hit.\(index)",
                state: .searchHit(current: index == current),
                sourceRange: hit.source,
                blockID: hit.blockID,
                basis: .observed
            )
        }
    }
}

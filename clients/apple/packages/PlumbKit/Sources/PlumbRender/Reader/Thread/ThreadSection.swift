import Foundation
import PlumbClient

/// The section the reader is in: the nearest heading at or above the reading position (APP_DESIGN 4.5.9). Nil
/// anchor, block and title mean the text above the first heading (the pane's first group).
struct ThreadSection: Equatable, Sendable {
    var anchor: String?
    var title: String?
    /// The heading block, which names the section's group in the pane.
    var blockID: String?

    static let wholeDocument = ThreadSection(anchor: nil, title: nil, blockID: nil)

    /// The heading block at or before `sourceOffset` (UTF-8 offset into the raw file), with its anchor slug.
    static func current(in document: RenderDocument?, sourceOffset: Int) -> ThreadSection {
        guard let document else { return .wholeDocument }
        var heading: RenderDocument.Block?
        for block in document.blocks where block.kind == .heading {
            guard Int(block.sourceRange.startOffset) <= sourceOffset else { break }
            heading = block
        }
        guard let heading else { return .wholeDocument }
        let slug = document.anchors.anchors.first { $0.blockID == heading.id }?.slug
        let title = String(heading.text.characters).trimmingCharacters(in: .whitespacesAndNewlines)
        return ThreadSection(anchor: slug, title: title.isEmpty ? nil : title, blockID: heading.id)
    }
}

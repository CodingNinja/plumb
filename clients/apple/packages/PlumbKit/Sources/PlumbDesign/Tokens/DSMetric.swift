import SwiftUI

public extension DS.Metric {
    /// Markdown list indent (APP_DESIGN §5.5).
    static let listIndent: CGFloat = 22
    /// Code block padding, vertical and horizontal.
    static let codeBlockPaddingV: CGFloat = 14
    static let codeBlockPaddingH: CGFloat = 16
    /// Inline code padding, horizontal and vertical.
    static let inlineCodePaddingH: CGFloat = 4
    static let inlineCodePaddingV: CGFloat = 2
    /// Glyph tile behind an intent glyph: compact (rows) and large (cards).
    static let glyphTileSmall: CGFloat = 20
    static let glyphTileLarge: CGFloat = 32
    /// Pill heights: regular and compact.
    static let pillHeight: CGFloat = 18
    static let pillHeightCompact: CGFloat = 16
    static let evidenceChipHeight: CGFloat = 22
    /// Popover widths: narrow (Why?) and wide (evidence).
    static let popoverWidthNarrow: CGFloat = 340
    static let popoverWidthWide: CGFloat = 360
    /// Inspector key column width.
    static let inspectorKeyColumn: CGFloat = 92
    static let gutterMarker: CGFloat = 8
    static let freshnessDot: CGFloat = 10
    /// Smallest comfortable pointer target for an inline control.
    static let hitArea: CGFloat = 20
    /// iPad reader side padding.
    static let ipadSidePadding: CGFloat = 40
}

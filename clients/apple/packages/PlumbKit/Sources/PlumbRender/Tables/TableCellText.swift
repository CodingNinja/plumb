#if os(macOS)
    import AppKit
    import Foundation
    import PlumbClient
    import PlumbDesign

    /// Cell text for both table bodies: the inline runs styled by the same inline renderer as the core reader (links,
    /// emphasis, code, strike, living-reference underlines). The SwiftUI grid draws it as an AttributedString; the
    /// drawn body of a big table (`TableRowsView`) draws the NSAttributedString itself.
    @MainActor
    struct TableCellStyler {
        let sheet: RenderStyleSheet
        let blockID: String

        init(context: RenderContext, blockID: String) {
            sheet = RenderStyleSheet(context: context)
            self.blockID = blockID
        }

        /// The cell line height of the type spec (18 at base 15): SwiftUI draws the font's own, so rows are given this
        /// as their minimum and wrapped lines get the difference as spacing.
        var lineHeight: CGFloat { sheet.spec(.tableCell).lineHeight }
        var lineSpacing: CGFloat { TableCellText.lineSpacing(sheet: sheet) }

        /// The cell for SwiftUI. Each link run also carries a `plumb-table-link:` URL naming its cell and its place in it,
        /// so a click reaches `TableCellText.link(for:in:)` and then the reader's link router (audit ENG-09).
        func text(_ cell: TableModel.Cell, header: Bool, numeric: Bool, row: Int = -1, column: Int = 0) -> AttributedString {
            let platform = TableCellText.attributed(cell, header: header, numeric: numeric, sheet: sheet, blockID: blockID)
            var index = 0
            platform.enumerateAttribute(TableCellText.linkKey, in: NSRange(location: 0, length: platform.length)) { value, range, _ in
                guard value is LinkTarget, let url = TableCellText.url(row: row, column: column, index: index) else { return }
                platform.addAttribute(.link, value: url, range: range)
                index += 1
            }
            return (try? AttributedString(platform, including: \.appKit)) ?? AttributedString(cell.plain)
        }
    }

    /// The styling of one cell, usable off the main actor (the build measures big tables there).
    enum TableCellText {
        /// The attribute the inline renderer puts on link runs (`PlumbAttributes.LinkTargetAttribute`).
        static let linkKey = NSAttributedString.Key("plumb.linkTarget")
        static let linkScheme = "plumb-table-link"

        static func lineSpacing(sheet: RenderStyleSheet) -> CGFloat {
            let font = sheet.font(.tableCell)
            return max(0, sheet.spec(.tableCell).lineHeight - (font.ascender - font.descender + font.leading))
        }

        /// The cell's runs as platform attributes, without a paragraph style (SwiftUI sets the line height; the
        /// fixed one of the reader's paragraph style would clip wrapped cells). Numeric cells get tabular digits.
        static func attributed(_ cell: TableModel.Cell, header: Bool, numeric: Bool, sheet: RenderStyleSheet, blockID: String) -> NSMutableAttributedString {
            let element: DSReaderElement = header ? .tableHeader : .tableCell
            let style = RunStyle(element: element, paragraph: sheet.paragraphStyle(element, indent: 0), blockID: blockID, blockKind: .table)
            let runs = InlineRenderer(sheet: sheet).render(cell.inlines, style: style)
            guard let bridged = try? NSAttributedString(runs, including: \.plumb) else {
                return NSMutableAttributedString(string: cell.plain)
            }
            let platform = NSMutableAttributedString(attributedString: bridged)
            let whole = NSRange(location: 0, length: platform.length)
            platform.removeAttribute(.paragraphStyle, range: whole)
            if numeric {
                platform.enumerateAttribute(.font, in: whole) { value, range, _ in
                    if let font = value as? NSFont {
                        platform.addAttribute(.font, value: tabular(font), range: range)
                    }
                }
            }
            return platform
        }

        /// The font with monospaced (tabular) digits, so numbers line up down a column.
        static func tabular(_ font: NSFont) -> NSFont {
            let descriptor = font.fontDescriptor.addingAttributes([
                .featureSettings: [[
                    NSFontDescriptor.FeatureKey.typeIdentifier: kNumberSpacingType,
                    NSFontDescriptor.FeatureKey.selectorIdentifier: kMonospacedNumbersSelector,
                ]],
            ])
            return NSFont(descriptor: descriptor, size: font.pointSize) ?? font
        }

        /// The link runs of a styled cell, in order.
        static func links(in text: NSAttributedString) -> [(range: NSRange, target: LinkTarget)] {
            var found: [(NSRange, LinkTarget)] = []
            text.enumerateAttribute(linkKey, in: NSRange(location: 0, length: text.length)) { value, range, _ in
                if let target = value as? LinkTarget { found.append((range, target)) }
            }
            return found
        }

        /// `plumb-table-link:<row>/<column>/<index>`; row -1 is the header.
        static func url(row: Int, column: Int, index: Int) -> URL? {
            URL(string: "\(linkScheme):\(row)/\(column)/\(index)")
        }

        /// The cell and link a `plumb-table-link:` URL names; nil for any other URL.
        static func parse(_ url: URL) -> (row: Int, column: Int, index: Int)? {
            guard url.scheme == linkScheme else { return nil }
            let parts = url.absoluteString.dropFirst(linkScheme.count + 1).split(separator: "/").compactMap { Int($0) }
            guard parts.count == 3 else { return nil }
            return (parts[0], parts[1], parts[2])
        }
    }
#endif

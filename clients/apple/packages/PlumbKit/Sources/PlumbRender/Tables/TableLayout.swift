#if os(macOS)
    import AppKit
    import CoreText
    import Foundation
    import PlumbClient
    import PlumbDesign
    import os

    /// The geometry of a big table's drawn body (`TableRowsView`), measured once with the same text the view draws
    /// (audit ENG-02). The build measures it off the main actor, so the reader lays the table out at its real size
    /// at once: nothing below it moves when it appears, and a 5,000-row table never stalls the main thread.
    ///
    /// Same rules as the SwiftUI grid of smaller tables: a cell is as wide as its text up to `maxCellWidth`, then
    /// wraps; a column is as wide as its widest cell; 8/12 padding; a 1pt rule under the header, hairlines between
    /// rows.
    struct TableLayout: @unchecked Sendable {
        /// Tables with more body rows than this get the drawn body; smaller ones keep the SwiftUI grid (selectable
        /// text). Numbers and Notes both switch to a virtualised body for long tables.
        static let drawnRowThreshold = 200

        /// Left edge of each column and its width (padding included).
        let columnX: [CGFloat]
        let columnWidths: [CGFloat]
        /// Top of each row (0 is the header) and its height (padding included, separators not).
        let rowY: [CGFloat]
        let rowHeights: [CGFloat]
        let size: CGSize
        /// The styled cells, header first (row 0), so drawing never restyles. NSAttributedString is immutable once
        /// built and only read after, hence `@unchecked Sendable`.
        let cells: [[NSAttributedString]]
        let alignments: [TableModel.ColumnAlignment]
        let lineSpacing: CGFloat

        static func needsDrawnBody(rows: Int) -> Bool { rows > drawnRowThreshold }

        init(model: TableModel, context: RenderContext, blockID: String) {
            let signpost = OSSignposter(subsystem: "app.plumb.render", category: "Tables")
            let state = signpost.beginInterval("measure big table", "\(model.rows.count) rows")
            defer { signpost.endInterval("measure big table", state) }
            let sheet = RenderStyleSheet(context: context)
            let spacing = TableCellText.lineSpacing(sheet: sheet)
            let minLine = sheet.spec(.tableCell).lineHeight
            let columns = model.columnCount
            alignments = (0 ..< columns).map { model.alignment(column: $0) }
            lineSpacing = spacing
            let numeric = (0 ..< columns).map { model.isNumeric(column: $0) }
            var styled: [[NSAttributedString]] = []
            styled.reserveCapacity(model.rows.count + 1)
            // Most cells of a big table are one plain text run: those take the attributes the inline renderer gives
            // a sample of the same kind (header or body, numeric or not, per column) instead of a full render each.
            var plainAttributes: [Int: [NSAttributedString.Key: Any]] = [:]
            for (index, row) in ([model.header] + model.rows).enumerated() {
                styled.append(row.enumerated().map { column, cell in
                    let header = index == 0, isNumeric = !header && numeric[column]
                    if let plain = Self.plainText(of: cell) {
                        let key = column * 4 + (header ? 2 : 0) + (isNumeric ? 1 : 0)
                        if let attributes = plainAttributes[key] {
                            return NSAttributedString(string: plain, attributes: attributes)
                        }
                        if plain.isEmpty { return NSAttributedString() }
                        // The first plain cell of its kind is rendered in full and lends its attributes to the rest.
                        let text = TableCellText.attributed(cell, header: header, numeric: isNumeric, sheet: sheet, blockID: blockID)
                        Self.applyParagraph(to: text, alignment: model.alignment(column: column), spacing: spacing)
                        if text.length > 0 { plainAttributes[key] = text.attributes(at: 0, effectiveRange: nil) }
                        return text
                    }
                    let text = TableCellText.attributed(cell, header: header, numeric: isNumeric, sheet: sheet, blockID: blockID)
                    Self.applyParagraph(to: text, alignment: model.alignment(column: column), spacing: spacing)
                    return text
                })
            }
            cells = styled
            let options: NSString.DrawingOptions = [.usesLineFragmentOrigin, .usesFontLeading]
            let unbounded = CGSize(width: CGFloat.greatestFiniteMagnitude, height: .greatestFiniteMagnitude)
            // Pass 1: every cell's text width (capped), so the column widths are known.
            var textWidths = [CGFloat](repeating: 0, count: columns)
            var cellWidths: [[CGFloat]] = []
            cellWidths.reserveCapacity(styled.count)
            for row in styled {
                var widths: [CGFloat] = []
                widths.reserveCapacity(columns)
                for (column, text) in row.enumerated() {
                    // One line's typographic width (Core Text) is several times cheaper than a full text layout.
                    let natural = text.length == 0 ? 0
                        : text.string.contains("\n") ? text.boundingRect(with: unbounded, options: options).width
                        : CGFloat(CTLineGetTypographicBounds(CTLineCreateWithAttributedString(text), nil, nil, nil))
                    let width = min(ceil(natural), TableMetrics.maxCellWidth)
                    widths.append(width)
                    textWidths[column] = max(textWidths[column], width)
                }
                cellWidths.append(widths)
            }
            // Pass 2: row heights; only a cell that hit the cap wraps, so only those are measured again.
            var heights: [CGFloat] = []
            heights.reserveCapacity(styled.count)
            let singleLine = ceil(max(minLine, sheet.font(.tableCell).ascender - sheet.font(.tableCell).descender + sheet.font(.tableCell).leading))
            for (rowIndex, row) in styled.enumerated() {
                var tallest = minLine
                for (column, text) in row.enumerated() where cellWidths[rowIndex][column] >= TableMetrics.maxCellWidth || text.string.contains("\n") {
                    let bounds = text.boundingRect(with: CGSize(width: TableMetrics.maxCellWidth, height: .greatestFiniteMagnitude), options: options)
                    tallest = max(tallest, ceil(bounds.height))
                }
                heights.append(max(tallest, singleLine) + 2 * TableMetrics.verticalPadding)
            }
            columnWidths = textWidths.map { $0 + 2 * TableMetrics.horizontalPadding }
            var x: CGFloat = 0
            columnX = columnWidths.map { width in
                defer { x += width }
                return x
            }
            var y: CGFloat = 0
            rowY = heights.enumerated().map { index, height in
                defer { y += height + (index == 0 ? TableMetrics.headerRule : DS.Metric.hairline) }
                return y
            }
            rowHeights = heights
            let lastBottom = (rowY.last ?? 0) + (heights.last ?? 0)
            size = CGSize(width: ceil(x), height: ceil(lastBottom))
        }

        /// The text of a cell that is one plain text run (or empty), nil otherwise.
        private static func plainText(of cell: TableModel.Cell) -> String? {
            if cell.inlines.isEmpty { return "" }
            guard cell.inlines.count == 1, case let .text(text) = cell.inlines[0].data else { return nil }
            return text.text
        }

        private static func applyParagraph(to text: NSMutableAttributedString, alignment: TableModel.ColumnAlignment, spacing: CGFloat) {
            let paragraph = NSMutableParagraphStyle()
            paragraph.lineSpacing = spacing
            paragraph.alignment = switch alignment {
            case .leading: .natural
            case .center: .center
            case .trailing: .right
            }
            text.addAttribute(.paragraphStyle, value: paragraph, range: NSRange(location: 0, length: text.length))
        }

        /// The rows (0 is the header) that touch the vertical span `minY..<maxY`.
        func rows(from minY: CGFloat, to maxY: CGFloat) -> Range<Int> {
            guard !rowY.isEmpty, maxY > minY else { return 0 ..< 0 }
            func firstRow(endingAfter y: CGFloat) -> Int {
                var low = 0, high = rowY.count
                while low < high {
                    let mid = (low + high) / 2
                    if rowY[mid] + rowHeights[mid] <= y { low = mid + 1 } else { high = mid }
                }
                return low
            }
            func firstRow(startingAtOrAfter y: CGFloat) -> Int {
                var low = 0, high = rowY.count
                while low < high {
                    let mid = (low + high) / 2
                    if rowY[mid] < y { low = mid + 1 } else { high = mid }
                }
                return low
            }
            let start = firstRow(endingAfter: minY)
            let end = max(start, firstRow(startingAtOrAfter: maxY))
            return start ..< end
        }

        /// The row and column at a point of the body, or nil between rows or outside.
        func cell(at point: CGPoint) -> (row: Int, column: Int)? {
            let row = rows(from: point.y, to: point.y + 0.01).first
            guard let row, point.y >= rowY[row], point.y < rowY[row] + rowHeights[row] else { return nil }
            guard let column = columnX.lastIndex(where: { $0 <= point.x }), point.x < columnX[column] + columnWidths[column] else { return nil }
            return (row, column)
        }

        /// Where a cell's text is drawn.
        func textRect(row: Int, column: Int) -> CGRect {
            CGRect(
                x: columnX[column] + TableMetrics.horizontalPadding,
                y: rowY[row] + TableMetrics.verticalPadding,
                width: columnWidths[column] - 2 * TableMetrics.horizontalPadding,
                height: rowHeights[row] - 2 * TableMetrics.verticalPadding
            )
        }
    }

    /// Big-table layouts the build measured, for the provider to pick up on the main actor. Keyed by block id and
    /// context; the table itself confirms the entry (equal arrays that share storage compare at once).
    final class TableLayoutStore: @unchecked Sendable {
        static let shared = TableLayoutStore()
        private struct Key: Hashable {
            let blockID: String
            let context: RenderContext
        }

        private struct Entry {
            let table: RenderTable
            let layout: TableLayout
        }

        private let lock = OSAllocatedUnfairLock(initialState: [Key: Entry]())
        private let order = OSAllocatedUnfairLock(initialState: [Key]())
        private static let limit = 32

        func put(_ layout: TableLayout, table: RenderTable, blockID: String, context: RenderContext) {
            let key = Key(blockID: blockID, context: context)
            lock.withLock { $0[key] = Entry(table: table, layout: layout) }
            let evicted: [Key] = order.withLock { keys in
                keys.removeAll { $0 == key }
                keys.append(key)
                guard keys.count > Self.limit else { return [] }
                let drop = Array(keys.prefix(keys.count - Self.limit))
                keys.removeFirst(drop.count)
                return drop
            }
            if !evicted.isEmpty { lock.withLock { store in evicted.forEach { store[$0] = nil } } }
        }

        func layout(for table: RenderTable, blockID: String, context: RenderContext) -> TableLayout? {
            let key = Key(blockID: blockID, context: context)
            return lock.withLock { store in
                guard let entry = store[key], entry.table == table else { return nil }
                return entry.layout
            }
        }
    }
#endif

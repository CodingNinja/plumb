#if os(macOS)
    import AppKit

    /// The table as VoiceOver's table (audit ENG-19): an AXTable of rows of cells, the header row's cells as column
    /// headers, so VoiceOver can move by row and column (VO-arrows) and reads a cell with its column's name, as in
    /// Numbers. Rows and cells are made only when VoiceOver asks, so a 5,000-row table costs nothing until then.
    /// Frames come from the table's layout (the same rules the grid draws with).
    @MainActor
    final class TableAccessibility {
        private let model: TableModel
        private let layoutProvider: () -> TableLayout
        private lazy var layout = layoutProvider()
        private var rowElements: [Int: NSAccessibilityElement] = [:]
        private var cellElements: [Int: [NSAccessibilityElement]] = [:]
        private weak var parent: NSView?
        private weak var body: NSView?

        /// `parent` is the table's element (its scroll view); `body` the view the layout's coordinates are in.
        init(model: TableModel, parent: NSView, body: NSView, layout: @escaping () -> TableLayout) {
            self.model = model
            self.parent = parent
            self.body = body
            layoutProvider = layout
        }

        var rowCount: Int { model.rows.count + 1 }
        var columnCount: Int { model.columnCount }

        /// Row 0 is the header.
        func row(_ index: Int) -> NSAccessibilityElement {
            if let known = rowElements[index] { return known }
            let element = NSAccessibilityElement()
            element.setAccessibilityRole(.row)
            element.setAccessibilityParent(parent)
            element.setAccessibilityIndex(index)
            element.setAccessibilityFrameInParentSpace(rowFrame(index))
            element.setAccessibilityChildren(cells(ofRow: index))
            rowElements[index] = element
            return element
        }

        func rows(in range: Range<Int>) -> [NSAccessibilityElement] {
            range.clamped(to: 0 ..< rowCount).map { row($0) }
        }

        var headerCells: [NSAccessibilityElement] { cells(ofRow: 0) }

        func cells(ofRow index: Int) -> [NSAccessibilityElement] {
            if let known = cellElements[index] { return known }
            let cells = (0 ..< columnCount).map { column -> NSAccessibilityElement in
                let cell = NSAccessibilityElement()
                cell.setAccessibilityRole(.cell)
                cell.setAccessibilityParent(parent)
                cell.setAccessibilityLabel(index == 0 ? model.accessibilityHeaderLabel(column: column) : model.accessibilityLabel(row: index - 1, column: column))
                cell.setAccessibilityRowIndexRange(NSRange(location: index, length: 1))
                cell.setAccessibilityColumnIndexRange(NSRange(location: column, length: 1))
                cell.setAccessibilityFrameInParentSpace(cellFrame(row: index, column: column))
                return cell
            }
            cellElements[index] = cells
            return cells
        }

        /// The rows touching the parent's visible part (VoiceOver's visible rows).
        /// `rect` is in the body's coordinates.
        func visibleRows(in rect: CGRect) -> [NSAccessibilityElement] {
            let shown = layout.rows(from: rect.minY, to: rect.maxY)
            return rows(in: shown.isEmpty ? 0 ..< min(rowCount, 50) : shown)
        }

        private func rowFrame(_ index: Int) -> CGRect {
            guard index < layout.rowY.count else { return .zero }
            return flip(CGRect(x: 0, y: layout.rowY[index], width: layout.size.width, height: layout.rowHeights[index]))
        }

        private func cellFrame(row: Int, column: Int) -> CGRect {
            guard row < layout.rowY.count, column < layout.columnX.count else { return .zero }
            return flip(CGRect(x: layout.columnX[column], y: layout.rowY[row], width: layout.columnWidths[column], height: layout.rowHeights[row]))
        }

        /// Layout rects are in the body's (top-down) coordinates; an element's frame is in its parent's.
        private func flip(_ rect: CGRect) -> CGRect {
            guard let parent, let body else { return rect }
            return body.convert(rect, to: parent)
        }
    }
#endif

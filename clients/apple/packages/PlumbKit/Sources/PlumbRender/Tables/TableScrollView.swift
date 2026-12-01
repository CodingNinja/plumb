#if os(macOS)
    import AppKit
    import SwiftUI

    /// The table's horizontal scroller. An AppKit `NSScrollView` rather than SwiftUI's `ScrollView`, which took every
    /// scroll event that reached it and so stopped the page the moment the pointer crossed a table (audit ENG-01).
    ///
    /// It never decides for itself: every event goes up to the reader's text view, which applies the one rule for all
    /// sideways blocks (`ScrollGestureRouter`): vertical and diagonal gestures, and momentum that began on the page,
    /// move the page; a clearly horizontal gesture on a table that overflows moves the table. Only then does the event
    /// come back to `scrollSideways`, so AppKit's own tracking, momentum and edge bounce do the moving.
    final class TableScrollView: NSScrollView {
        /// Top-left origin, like the grid's own hosting view, so a short slot never shifts the grid down.
        private final class FlippedClipView: NSClipView {
            override var isFlipped: Bool { true }
        }

        private let host: NSView
        /// Used when the table is shown outside the reader (the snapshot rigs): the same rule, the page being the
        /// next responder.
        private let standalone = SidewaysScrollCoordinator()

        convenience init(content: TableContent, summary: String, naturalSize: CGSize? = nil) {
            self.init(body: NSHostingView(rootView: content), summary: summary, naturalSize: naturalSize)
        }

        /// `body` is the SwiftUI grid of a small table or the drawn rows of a big one (`TableRowsView`).
        init(body: NSView, summary: String, naturalSize: CGSize? = nil) {
            host = body
            super.init(frame: .zero)
            contentView = FlippedClipView()
            host.frame = CGRect(origin: .zero, size: naturalSize ?? host.fittingSize)
            documentView = host
            drawsBackground = false
            borderType = .noBorder
            hasHorizontalScroller = true
            hasVerticalScroller = false
            autohidesScrollers = true
            // The slot TextKit gives the table is exactly the grid's height, so the scroller floats over it (as in
            // Notes) rather than taking room from it, whatever the system's "Show scroll bars" setting.
            scrollerStyle = .overlay
            automaticallyAdjustsContentInsets = false
            contentInsets = NSEdgeInsetsZero
            horizontalScrollElasticity = .automatic
            verticalScrollElasticity = .none
            setAccessibilityLabel(summary)
        }

        @available(*, unavailable)
        required init?(coder _: NSCoder) {
            nil
        }

        /// The grid is wider than the visible part, so there is something to scroll.
        var overflows: Bool {
            guard let documentView else { return false }
            return documentView.frame.width > contentView.bounds.width + 0.5
        }

        override func scrollWheel(with event: NSEvent) {
            let target = SidewaysScrollTarget(overflows: overflows) { [weak self] event in self?.scrollSideways(event) }
            var view = superview
            while let current = view {
                if let reader = current as? ReaderNSTextView {
                    reader.routeScroll(event, candidate: target)
                    return
                }
                view = current.superview
            }
            standalone.handle(event, candidate: target) { [weak self] event in self?.nextResponder?.scrollWheel(with: event) }
        }

        // MARK: Accessibility (audit ENG-19)

        /// The table VoiceOver navigates by row and column; nil keeps the grid's own elements.
        private(set) var table: TableAccessibility?

        func exposeAsTable(_ model: TableModel, layout: @escaping () -> TableLayout) {
            table = TableAccessibility(model: model, parent: self, body: host, layout: layout)
            // The SwiftUI grid's own cell elements would repeat every cell outside the table structure.
            host.setAccessibilityElement(false)
        }

        override func accessibilityRole() -> NSAccessibility.Role? { table == nil ? super.accessibilityRole() : .table }
        override func accessibilityRowCount() -> Int { table?.rowCount ?? super.accessibilityRowCount() }
        override func accessibilityColumnCount() -> Int { table?.columnCount ?? super.accessibilityColumnCount() }
        override func accessibilityRows() -> [Any]? {
            guard let table else { return super.accessibilityRows() }
            return table.rows(in: 0 ..< table.rowCount)
        }

        override func accessibilityVisibleRows() -> [Any]? {
            guard let table else { return super.accessibilityVisibleRows() }
            return table.visibleRows(in: host.visibleRect)
        }

        override func accessibilityColumnHeaderUIElements() -> [Any]? {
            table?.headerCells ?? super.accessibilityColumnHeaderUIElements()
        }

        override func accessibilityChildren() -> [Any]? {
            guard let table else { return super.accessibilityChildren() }
            return table.visibleRows(in: host.visibleRect)
        }

        override func accessibilityCell(forColumn column: Int, row: Int) -> Any? {
            guard let table else { return super.accessibilityCell(forColumn: column, row: row) }
            guard row >= 0, row < table.rowCount else { return nil }
            let cells = table.cells(ofRow: row)
            return cells.indices.contains(column) ? cells[column] : nil
        }

        /// The reader this table sits in, if any.
        var reader: ReaderTextView? {
            var view = superview
            while let current = view {
                if let text = current as? ReaderNSTextView { return text.reader }
                view = current.superview
            }
            return nil
        }

        /// The router chose this table for the event.
        func scrollSideways(_ event: NSEvent) {
            super.scrollWheel(with: event)
        }
    }
#endif

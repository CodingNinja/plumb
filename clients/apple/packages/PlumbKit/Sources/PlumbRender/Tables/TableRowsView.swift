#if os(macOS)
    import AppKit
    import PlumbDesign

    /// The drawn body of a big table (more than `TableLayout.drawnRowThreshold` rows; audit ENG-02). It draws only the
    /// rows in the rect AppKit asks for, from a layout measured once off the main actor, so a 5,000-row table scrolls
    /// like a short one: Numbers and Notes virtualise long tables the same way.
    ///
    /// It looks like the SwiftUI grid (same text, padding, header rule and hairlines). Links in cells follow on click
    /// through the reader's link router, with the pointing hand over them; the context menu copies the table. The
    /// table VoiceOver reads is the enclosing scroll view's (`TableAccessibility`).
    final class TableRowsView: NSView {
        let layout: TableLayout
        private let model: TableModel
        private let onCopy: (TableCopyKind) -> Void
        private let onLink: (LinkTarget) -> Void

        init(layout: TableLayout, model: TableModel, onCopy: @escaping (TableCopyKind) -> Void, onLink: @escaping (LinkTarget) -> Void) {
            self.layout = layout
            self.model = model
            self.onCopy = onCopy
            self.onLink = onLink
            super.init(frame: CGRect(origin: .zero, size: layout.size))
        }

        @available(*, unavailable)
        required init?(coder _: NSCoder) {
            nil
        }

        override var isFlipped: Bool { true }
        override var isOpaque: Bool { false }

        override func draw(_ dirtyRect: NSRect) {
            let rows = layout.rows(from: dirtyRect.minY, to: dirtyRect.maxY)
            let width = layout.size.width
            for row in rows {
                for column in 0 ..< layout.columnWidths.count where column < layout.cells[row].count {
                    let rect = layout.textRect(row: row, column: column)
                    guard rect.maxX >= dirtyRect.minX, rect.minX <= dirtyRect.maxX else { continue }
                    layout.cells[row][column].draw(with: rect, options: [.usesLineFragmentOrigin, .usesFontLeading])
                }
                let bottom = layout.rowY[row] + layout.rowHeights[row]
                if row == 0 {
                    NSColor.ds.separatorStrong.setFill()
                    CGRect(x: 0, y: bottom, width: width, height: TableMetrics.headerRule).fill()
                } else if row < layout.rowY.count - 1 {
                    NSColor.ds.separator.setFill()
                    CGRect(x: 0, y: bottom, width: width, height: DS.Metric.hairline).fill()
                }
            }
        }

        // MARK: Links

        /// The link under a point, from the cell's own text layout (made only for the clicked cell).
        func link(at point: CGPoint) -> (target: LinkTarget, rect: CGRect)? {
            guard let (row, column) = layout.cell(at: point) else { return nil }
            let text = layout.cells[row][column]
            let links = TableCellText.links(in: text)
            guard !links.isEmpty else { return nil }
            let rect = layout.textRect(row: row, column: column)
            let (manager, container, storage) = Self.textLayout(text, width: rect.width)
            defer { withExtendedLifetime(storage) {} }
            let local = CGPoint(x: point.x - rect.minX, y: point.y - rect.minY)
            let glyph = manager.glyphIndex(for: local, in: container)
            guard manager.boundingRect(forGlyphRange: NSRange(location: glyph, length: 1), in: container).contains(local) else { return nil }
            let character = manager.characterIndexForGlyph(at: glyph)
            guard let hit = links.first(where: { NSLocationInRange(character, $0.range) }) else { return nil }
            let glyphs = manager.glyphRange(forCharacterRange: hit.range, actualCharacterRange: nil)
            return (hit.target, manager.boundingRect(forGlyphRange: glyphs, in: container).offsetBy(dx: rect.minX, dy: rect.minY))
        }

        /// The storage comes back too: a layout manager does not keep its storage alive.
        private static func textLayout(_ text: NSAttributedString, width: CGFloat) -> (NSLayoutManager, NSTextContainer, NSTextStorage) {
            let storage = NSTextStorage(attributedString: text)
            let manager = NSLayoutManager()
            let container = NSTextContainer(size: CGSize(width: width, height: .greatestFiniteMagnitude))
            container.lineFragmentPadding = 0
            manager.addTextContainer(container)
            storage.addLayoutManager(manager)
            manager.ensureLayout(for: container)
            return (manager, container, storage)
        }

        override func mouseDown(with event: NSEvent) {
            let point = convert(event.locationInWindow, from: nil)
            guard event.clickCount == 1, let hit = link(at: point) else {
                super.mouseDown(with: event)
                return
            }
            onLink(hit.target)
        }

        /// The pointing hand over the links of the visible rows.
        override func resetCursorRects() {
            let visible = visibleRect
            for row in layout.rows(from: visible.minY, to: visible.maxY) {
                for column in layout.cells[row].indices {
                    let text = layout.cells[row][column]
                    let links = TableCellText.links(in: text)
                    guard !links.isEmpty else { continue }
                    let rect = layout.textRect(row: row, column: column)
                    let (manager, container, storage) = Self.textLayout(text, width: rect.width)
                    defer { withExtendedLifetime(storage) {} }
                    for link in links {
                        let glyphs = manager.glyphRange(forCharacterRange: link.range, actualCharacterRange: nil)
                        manager.enumerateEnclosingRects(forGlyphRange: glyphs, withinSelectedGlyphRange: NSRange(location: NSNotFound, length: 0), in: container) { box, _ in
                            self.addCursorRect(box.offsetBy(dx: rect.minX, dy: rect.minY), cursor: .pointingHand)
                        }
                    }
                }
            }
        }

        // MARK: Menu

        override func menu(for _: NSEvent) -> NSMenu? {
            let menu = NSMenu()
            for (key, kind) in [("table.copyMarkdown", TableCopyKind.markdown), ("table.copyTSV", .tsv)] {
                let item = NSMenuItem(title: String(localized: String.LocalizationValue(key), table: "Tables", bundle: .module), action: #selector(copyItem(_:)), keyEquivalent: "")
                item.target = self
                item.representedObject = kind == .markdown ? "markdown" : "tsv"
                menu.addItem(item)
            }
            return menu
        }

        @objc private func copyItem(_ sender: NSMenuItem) {
            onCopy((sender.representedObject as? String) == "markdown" ? .markdown : .tsv)
        }

        // MARK: Accessibility

        /// The enclosing `TableScrollView` is the table VoiceOver sees (TableAccessibility).
        override func isAccessibilityElement() -> Bool { false }
    }
#endif

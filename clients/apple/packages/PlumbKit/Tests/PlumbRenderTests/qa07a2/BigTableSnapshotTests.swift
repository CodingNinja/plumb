import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// qa-07a2: the drawn body of big tables must look like the SwiftUI grid of small ones. Same fixture, both bodies,
/// four appearance modes; compare with Tables/__Snapshots__/TableSnapshotTests/numericColumnsInFourModes.
@MainActor
@Suite("Big table snapshots (qa-07a2)")
struct BigTableSnapshotTests {
    static func drawn(_ fixture: (header: [String], rows: [[String]]), numeric: Set<Int>, width: CGFloat) -> NSView {
        var tree = SyntheticTree()
        let block = tree.table(header: fixture.header, rows: fixture.rows, numericColumns: numeric)
        guard case let .table(table) = block.data else { return NSView() }
        let model = TableModel(table)
        let layout = TableLayout(model: model, context: .standard, blockID: block.id)
        let rows = TableRowsView(layout: layout, model: model, onCopy: { _ in }, onLink: { _ in })
        let scroll = TableScrollView(body: rows, summary: model.accessibilitySummary, naturalSize: layout.size)
        scroll.frame = CGRect(x: 16, y: 16, width: min(layout.size.width, width), height: layout.size.height)
        let host = Background(frame: CGRect(x: 0, y: 0, width: width + 32, height: layout.size.height + 32))
        host.addSubview(scroll)
        return host
    }

    @Test func theDrawnBodyMatchesTheGridInFourModes() {
        assertDSSnapshot(of: { _ in Self.drawn(TableFixtures.numeric, numeric: [1, 2, 3], width: 560) }, named: "table-numeric-drawn", size: CGSize(width: 592, height: 160))
    }
}

private final class Background: NSView {
    override var isFlipped: Bool { true }
    override func draw(_ dirtyRect: NSRect) {
        NSColor.ds.bgReader.setFill()
        dirtyRect.fill()
    }
}

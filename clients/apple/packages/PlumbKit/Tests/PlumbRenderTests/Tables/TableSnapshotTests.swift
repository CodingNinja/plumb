import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// The provider's view on its own (the installed-in-reader snapshot is m6b-26's), in the four appearance modes.
@MainActor
@Suite("Table snapshots")
struct TableSnapshotTests {
    static func view(_ fixture: (header: [String], rows: [[String]]), numeric: Set<Int> = [], alignments: [TableAlignment]? = nil, width: CGFloat) -> NSView {
        var tree = SyntheticTree()
        let source = tree.table(header: fixture.header, rows: fixture.rows, alignments: alignments, numericColumns: numeric)
        let descriptor = AttachmentDescriptor(kind: .table, id: source.id, placement: .block, source: .block(source))
        let provider = TableAttachmentProvider(copy: { _, _ in })
        let size = provider.size(for: descriptor, width: width, context: .standard)
        let table = provider.makeView(for: descriptor, context: .standard)
        table.frame = CGRect(origin: .zero, size: size)
        let host = ReaderBackground(frame: CGRect(x: 0, y: 0, width: width + 32, height: size.height + 32))
        table.frame.origin = CGPoint(x: 16, y: 16)
        host.addSubview(table)
        return host
    }

    @Test func simpleTableInFourModes() {
        assertDSSnapshot(of: { _ in Self.view(TableFixtures.simple, width: 560) }, named: "table-simple", size: CGSize(width: 592, height: 160))
    }

    @Test func numericColumnsInFourModes() {
        assertDSSnapshot(of: { _ in Self.view(TableFixtures.numeric, numeric: [1, 2, 3], width: 560) }, named: "table-numeric", size: CGSize(width: 592, height: 160))
    }

    @Test func wideTableScrollsInFourModes() {
        assertDSSnapshot(of: { _ in Self.view(TableFixtures.wide(), width: 560) }, named: "table-wide", size: CGSize(width: 592, height: 160))
    }
}

/// bg.reader, resolved in the appearance the view is drawn with (a layer colour set at creation would stay light).
private final class ReaderBackground: NSView {
    override var wantsUpdateLayer: Bool { true }

    override func updateLayer() {
        effectiveAppearance.performAsCurrentDrawingAppearance {
            layer?.backgroundColor = NSColor.ds.bgReader.cgColor
        }
    }
}

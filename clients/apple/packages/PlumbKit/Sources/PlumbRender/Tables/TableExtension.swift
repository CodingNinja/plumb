import CoreGraphics
import Foundation
import PlumbClient
import PlumbDesign

/// Builds a table block as one attachment line: the object replacement character carrying the attachment
/// descriptor, then the block's paragraph separator (APP_DESIGN §10.3: tables are attachment views hosting a
/// SwiftUI Grid, never NSTextTable). The cells travel in the descriptor's render-tree node, and
/// `TableAttachmentProvider` draws them.
public struct TableExtension: RenderExtension {
    public enum BuildError: Error, Sendable, Equatable {
        /// The block handed over is not a table block.
        case notTable(kind: String)
    }

    public init() {}

    public var blockKinds: Set<RenderBlockKind> { [.table] }

    public func build(_ block: RenderBlock, context: RenderContext, inlines _: any InlineBuilding) throws -> RenderDocument.Block {
        guard case let .table(table) = block.data else { throw BuildError.notTable(kind: block.kind.rawValue) }
        let sheet = RenderStyleSheet(context: context)
        let lineHeight = sheet.spec(.tableCell).lineHeight
        // Before the grid is measured: one header line and one line per row, plus the cell padding.
        let rowHeight = lineHeight + 2 * TableMetrics.verticalPadding
        var hint = CGSize(width: sheet.typography.wideMeasure, height: rowHeight * CGFloat(table.rows.count + 1))
        #if os(macOS)
            // A big table is measured here, off the main actor, so the reader lays it out at its real size at once:
            // no stall while it appears and no jump below it afterwards (audit ENG-02).
            if TableLayout.needsDrawnBody(rows: table.rows.count) {
                let layout = TableLayout(model: TableModel(table), context: context, blockID: block.id)
                TableLayoutStore.shared.put(layout, table: table, blockID: block.id, context: context)
                hint = layout.size
            }
        #endif
        let descriptor = AttachmentDescriptor(
            kind: .table,
            id: block.id,
            placement: .block,
            source: .block(block),
            sizeHint: hint
        )
        let style = RunStyle(element: .body, paragraph: sheet.paragraphStyle(.body, indent: 0), blockID: block.id, blockKind: .table)
        var attributes = style.attributes(sheet: sheet, sourceRange: block.range)
        attributes[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] = descriptor
        // The U+FFFC run is not the source text, so the SourceMap maps the whole span to it (overlays, search).
        let text = AttributedString(TaskMarkerAttachmentProvider.attachmentCharacter, attributes: attributes)
            + AttributedString("\n", attributes: style.separatorAttributes(sheet: sheet))
        return RenderDocument.Block(id: block.id, kind: .table, sourceRange: block.range, sectionPath: block.sectionPath, text: text, attachment: descriptor)
    }
}

extension AttachmentDescriptor {
    /// The table of a `.table` attachment; nil for other kinds.
    var tableModel: TableModel? {
        guard case let .block(block) = source, case let .table(table) = block.data else { return nil }
        return TableModel(table)
    }
}

/// The geometry of a table (APP_DESIGN §5.3.2): cell padding 8 vertical, 12 horizontal.
enum TableMetrics {
    static let verticalPadding: CGFloat = 8
    static let horizontalPadding: CGFloat = 12
    /// A cell wraps past this width, so one long cell cannot make the table a single line of a thousand points.
    static let maxCellWidth: CGFloat = 360
    static let headerRule: CGFloat = 1
}

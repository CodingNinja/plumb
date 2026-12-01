import CoreGraphics
import Foundation
import PlumbClient
import PlumbDesign
#if os(macOS)
    import AppKit
    import SwiftUI
#else
    import UIKit
#endif

/// Draws `.table` attachments: a SwiftUI Grid in a hosting view inside an AppKit horizontal scroll view (APP_DESIGN §10.3). The view is as wide as the grid
/// up to the width TextKit offers (the 840 wide measure), then scrolls horizontally. One provider per reader; it
/// remembers the grid's natural size of each table.
@MainActor
public final class TableAttachmentProvider: RenderAttachmentProvider {
    public nonisolated let kind = AttachmentKind.table

    /// Told what to put on the pasteboard, and in which form. The default writes to the general pasteboard.
    private let copy: @MainActor (String, TableCopyKind) -> Void
    /// Per attachment: the table it was made from, its model, its big-table layout and its measured sizes. TextKit
    /// asks for the size on every layout pass, so the model is built once, not per pass (audit ENG-02).
    private var entries: [String: Entry] = [:]

    private struct Entry {
        let table: RenderTable
        let model: TableModel
        var layout: TableLayout?
        var measured: [RenderContext: CGSize] = [:]
    }

    public init(copy: @escaping @MainActor (String, TableCopyKind) -> Void = TableAttachmentProvider.writeToPasteboard) {
        self.copy = copy
    }

    /// The attachment's model, built once per table (equal tables that share storage compare at once).
    func model(for attachment: AttachmentDescriptor) -> TableModel? {
        entry(for: attachment)?.model
    }

    private func entry(for attachment: AttachmentDescriptor) -> Entry? {
        guard case let .block(block) = attachment.source, case let .table(table) = block.data else { return nil }
        if let known = entries[attachment.id], known.table == table { return known }
        let entry = Entry(table: table, model: TableModel(table))
        entries[attachment.id] = entry
        return entry
    }

    #if os(macOS)
        /// A big table's layout: the one the build measured off the main actor, or measured now (only when the
        /// document was built on the main actor, as in tests).
        func layout(for attachment: AttachmentDescriptor, context: RenderContext) -> TableLayout? {
            guard var entry = entry(for: attachment), TableLayout.needsDrawnBody(rows: entry.model.rows.count) else { return nil }
            if let layout = entry.layout { return layout }
            let layout = TableLayoutStore.shared.layout(for: entry.table, blockID: attachment.id, context: context)
                ?? TableLayout(model: entry.model, context: context, blockID: attachment.id)
            entry.layout = layout
            entries[attachment.id] = entry
            return layout
        }
    #endif

    public func size(for attachment: AttachmentDescriptor, width: CGFloat, context: RenderContext) -> CGSize {
        #if os(macOS)
            guard var entry = entry(for: attachment) else { return CGSize(width: width, height: attachment.sizeHint?.height ?? 0) }
            if let layout = layout(for: attachment, context: context) {
                return CGSize(width: min(layout.size.width, width), height: layout.size.height)
            }
            let natural: CGSize
            if let known = entry.measured[context] {
                natural = known
            } else {
                let grid = NSHostingView(rootView: TableGrid(model: entry.model, styler: TableCellStyler(context: context, blockID: attachment.id)))
                natural = grid.fittingSize
                entry.measured[context] = natural
                entries[attachment.id] = entry
            }
            return CGSize(width: min(natural.width, width), height: natural.height)
        #else
            return CGSize(width: width, height: attachment.sizeHint?.height ?? 0)
        #endif
    }

    #if os(macOS)
        public func makeView(for attachment: AttachmentDescriptor, context: RenderContext) -> NSView {
            guard let entry = entry(for: attachment) else { return NSView() }
            let model = entry.model
            let attachmentID = attachment.id
            weak var scroll: TableScrollView?
            if let layout = layout(for: attachment, context: context) {
                let rows = TableRowsView(layout: layout, model: model, onCopy: copyAction(for: model)) { target in
                    Self.follow(target, from: scroll, attachmentID: attachmentID)
                }
                let view = TableScrollView(body: rows, summary: model.accessibilitySummary, naturalSize: layout.size)
                view.exposeAsTable(model) { layout }
                scroll = view
                return view
            }
            let styler = TableCellStyler(context: context, blockID: attachment.id)
            var content = TableContent(model: model, styler: styler, onCopy: copyAction(for: model))
            content.onLink = { row, column, index in
                let cell = row < 0 ? model.header[column] : model.rows[row][column]
                let numeric = row >= 0 && model.isNumeric(column: column)
                let text = TableCellText.attributed(cell, header: row < 0, numeric: numeric, sheet: styler.sheet, blockID: attachmentID)
                let links = TableCellText.links(in: text)
                guard links.indices.contains(index) else { return }
                Self.follow(links[index].target, from: scroll, attachmentID: attachmentID)
            }
            let view = TableScrollView(content: content, summary: model.accessibilitySummary, naturalSize: entry.measured[context])
            // The grid's frames, for VoiceOver, from the same layout rules; measured only when VoiceOver asks.
            view.exposeAsTable(model) { TableLayout(model: model, context: context, blockID: attachmentID) }
            scroll = view
            return view
        }

        /// A link in a cell goes where the same link in a paragraph goes: the reader's router, anchored on the table.
        static func follow(_ target: LinkTarget, from view: TableScrollView?, attachmentID: String) {
            guard let reader = view?.reader else { return }
            let modifiers = NSApp.currentEvent?.modifierFlags.intersection(.deviceIndependentFlagsMask) ?? []
            let range = reader.document?.block(id: attachmentID)?.renderedRange
            let click = ReaderLinkClick(
                link: target, action: ReaderLinkAction.resolve(target, currentDocUID: reader.document?.id.docUID), modifiers: modifiers, range: range
            )
            reader.activate(click, over: range)
        }

        /// What the context menu does for `model`: hands the text of the chosen form to the copy closure.
        func copyAction(for model: TableModel) -> (TableCopyKind) -> Void {
            let copy = copy
            return { kind in
                switch kind {
                case .markdown: copy(model.markdownSource, .markdown)
                case .tsv: copy(model.tsv, .tsv)
                }
            }
        }

        public static func writeToPasteboard(_ text: String, _ kind: TableCopyKind) {
            let pasteboard = NSPasteboard.general
            pasteboard.clearContents()
            pasteboard.setString(text, forType: .string)
            if kind == .tsv {
                pasteboard.setString(text, forType: NSPasteboard.PasteboardType("public.utf8-tab-separated-values-text"))
            }
        }
    #else
        /// The iOS reader is M10; the default copy still works there (the plain text form).
        public static func writeToPasteboard(_ text: String, _: TableCopyKind) {
            UIPasteboard.general.string = text
        }
    #endif
}

/// The form a table was copied in.
public enum TableCopyKind: Sendable, Hashable {
    case markdown
    case tsv
}

import AppKit

/// The general pasteboard's contents, put back after a test that copies, so running tests does not eat the clipboard.
@MainActor
struct SavedPasteboard {
    private let board: NSPasteboard
    private let items: [[(type: NSPasteboard.PasteboardType, data: Data)]]

    init(_ board: NSPasteboard) {
        self.board = board
        items = (board.pasteboardItems ?? []).map { item in
            item.types.compactMap { type in item.data(forType: type).map { (type, $0) } }
        }
    }

    func restore() {
        board.clearContents()
        let restored = items.map { saved -> NSPasteboardItem in
            let item = NSPasteboardItem()
            for entry in saved { item.setData(entry.data, forType: entry.type) }
            return item
        }
        if !restored.isEmpty { board.writeObjects(restored) }
    }
}

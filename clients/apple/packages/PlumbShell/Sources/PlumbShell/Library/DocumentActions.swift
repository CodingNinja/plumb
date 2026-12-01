import AppKit
import PlumbClient
import SwiftUI

/// What the Documents screen can do with a document, shared by the cards and the table so both offer the same
/// commands (APP_DESIGN quick open, b2-14's "Open links in"). `open` gets nil for "as the preference says, with the
/// keys held now". Show in Finder and Quick Look exist only when the repository has a local checkout the client may
/// read (`local_root`, S48): they are absent otherwise, never disabled.
struct DocumentActions {
    var open: (Set<String>, DocumentOpening.Placement?) -> Void
    /// Nil without a local checkout.
    var reveal: ((String) -> Void)?
    var copyPath: (String) -> Void
    /// Nil without a local checkout.
    var quickLook: ((String) -> Void)?
    /// True when the host can open documents at all (a reader window exists).
    var canOpen: Bool
    /// The `plumb://` link of a document (Copy Link, and ⌘C on the selection).
    var link: (String) -> PlumbLink? = { _ in nil }
    /// Copies what an assistant needs to find the document.
    var copyForAI: ((String) -> Void)?
    /// The document's file on this Mac, for dragging it out; nil without a local checkout.
    var fileURL: (String) -> URL? = { _ in nil }
    /// The profile's wording of "Copy for an AI Assistant".
    var copyForAITitle = ""
}

/// The context menu of a document or a selection: Open, Open in New Tab, Open in New Window, then Quick Look, Show in
/// Finder and Copy Path (Finder's order).
struct DocumentContextMenu: View {
    let ids: Set<String>
    let actions: DocumentActions

    var body: some View {
        if !ids.isEmpty {
            if actions.canOpen {
                Button { actions.open(ids, nil) } label: { Text(ShellText.window("window.open.open")) }
                Button { actions.open(ids, .init(.newTab)) } label: { Text(ShellText.window("window.open.newTab")) }
                Button { actions.open(ids, .init(.newWindow)) } label: { Text(ShellText.window("window.open.newWindow")) }
                Divider()
            }
            if ids.count == 1, let id = ids.first {
                if let quickLook = actions.quickLook {
                    Button { quickLook(id) } label: { Text(ShellText.library("library.documents.menu.quickLook")) }
                }
                if let reveal = actions.reveal {
                    Button { reveal(id) } label: { Text(ShellText.library("library.documents.menu.showInFinder")) }
                }
                Button { actions.copyPath(id) } label: { Text(ShellText.library("library.documents.menu.copyPath")) }
                CopyLinkMenuItem(link: actions.link(id))
                if let copyForAI = actions.copyForAI {
                    Divider()
                    Button { copyForAI(id) } label: { Text(verbatim: actions.copyForAITitle) }
                }
            }
        }
    }
}

/// Return, ⌘↩ and ⌥↩ on a selection (the table's own primary action covers a plain Return and a double-click there).
struct DocumentOpenKeys: ViewModifier {
    let selection: Set<String>
    let actions: DocumentActions
    /// True when a plain Return is also handled here (the cards have no primary action of their own).
    var handlesPlainReturn = false

    func body(content: Content) -> some View {
        content.onKeyPress(.return, phases: .down) { press in
            guard actions.canOpen, !selection.isEmpty else { return .ignored }
            if press.modifiers.contains(.option) {
                actions.open(selection, .init(.newWindow))
            } else if press.modifiers.contains(.command) {
                actions.open(selection, .init(.newTab, inBackground: false))
            } else if handlesPlainReturn {
                actions.open(selection, nil)
            } else {
                return .ignored
            }
            return .handled
        }
    }
}

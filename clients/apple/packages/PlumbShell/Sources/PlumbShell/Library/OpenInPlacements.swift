import SwiftUI

/// What a list of documents does with its selection (Documents, Timeline): Return and double-click open it where
/// "Open links in" says, ⌘↩ opens a tab and ⌥↩ a window (APP_DESIGN quick open), and the context menu offers Open,
/// Open in New Tab and Open in New Window. `open` gets nil for "as the preference says, with the keys held now".
struct OpenInPlacements: ViewModifier {
    let selection: Set<String>
    let open: (Set<String>, DocumentOpening.Placement?) -> Void

    func body(content: Content) -> some View {
        content
            .contextMenu(forSelectionType: String.self) { ids in
                if !ids.isEmpty {
                    Button { open(ids, nil) } label: { Text(ShellText.window("window.open.open")) }
                    Button { open(ids, .init(.newTab)) } label: { Text(ShellText.window("window.open.newTab")) }
                    Button { open(ids, .init(.newWindow)) } label: { Text(ShellText.window("window.open.newWindow")) }
                }
            } primaryAction: { ids in
                open(ids, nil)
            }
            .onKeyPress(.return, phases: .down) { press in
                // ⌘↩ and ⌥↩; a plain Return is the table's own primary action.
                guard !selection.isEmpty else { return .ignored }
                if press.modifiers.contains(.option) {
                    open(selection, .init(.newWindow))
                } else if press.modifiers.contains(.command) {
                    open(selection, .init(.newTab, inBackground: false))
                } else {
                    return .ignored
                }
                return .handled
            }
    }
}

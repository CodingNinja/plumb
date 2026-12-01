import AppKit
import PlumbDesign
import SwiftUI

/// ⌘F on a list: focuses the toolbar's search field (b2-34). The screen publishes it as the window's find target, so
/// Edit > Find > Find… and ⌘F reach the field of whatever list is on screen; Find Next and Find Previous have no
/// meaning in a filter, so they stay disabled.
@MainActor
final class ListFindTarget: FindCommandTarget {
    private let focus: @MainActor () -> Void

    init(focus: @escaping @MainActor () -> Void) {
        self.focus = focus
    }

    var canFind: Bool { true }
    var canStepMatches: Bool { false }
    var canUseSelectionForFind: Bool { false }
    func showFind() { focus() }
    func findNext() {}
    func findPrevious() {}
    func useSelectionForFind() {}
}

extension View {
    /// The one search pattern of every list (b2-34): a search field in the window toolbar (Mail-style) that narrows the
    /// list as you type, ⌘F to focus it, Esc to clear it. `text` is the model's search text; the model filters.
    /// `count` is how many rows match now, so VoiceOver can say it when the text changes.
    func listSearch(text: Binding<String>, prompt: LocalizedStringResource, resultCount: Int? = nil) -> some View {
        modifier(ListSearchModifier(text: text, prompt: prompt, resultCount: resultCount))
    }
}

private struct ListSearchModifier: ViewModifier {
    @Binding var text: String
    let prompt: LocalizedStringResource
    let resultCount: Int?
    @FocusState private var searchFocused: Bool

    func body(content: Content) -> some View {
        content
            .searchable(text: $text, placement: .toolbar, prompt: Text(prompt))
            .searchFocused($searchFocused)
            .focusedSceneValue(\.findCommandTarget, ListFindTarget { searchFocused = true })
            // Esc anywhere on the screen clears an active search (in the field itself, Esc clears it natively).
            .onKeyPress(.escape) {
                guard !text.isEmpty else { return .ignored }
                text = ""
                return .handled
            }
            .onChange(of: resultCount) { _, new in
                guard let new, !text.isEmpty else { return }
                SearchAnnouncement.post(ShellText.find(new == 0 ? "find.announce.none" : "find.announce.matches \(Int64(new))"))
            }
    }
}

/// What VoiceOver hears when a search settles.
enum SearchAnnouncement {
    @MainActor
    static func post(_ message: LocalizedStringResource) {
        guard let element = NSApp.keyWindow ?? NSApp.mainWindow else { return }
        NSAccessibility.post(
            element: element, notification: .announcementRequested,
            userInfo: [.announcement: String(localized: message), .priority: NSAccessibilityPriorityLevel.low.rawValue]
        )
    }
}

/// A list narrowed to nothing by a search: says what was searched for and offers Clear (never a blank list).
struct SearchEmptyView: View {
    /// What was searched for.
    let query: String
    /// Clears the search (and anything else narrowing the list, when the screen has filters).
    let clear: () -> Void
    @FocusedValue(\.windowCommandTarget) private var window

    var body: some View {
        ContentUnavailableView {
            Label { Text(ShellText.find("find.empty.title \(query)")) } icon: { Image(systemName: "magnifyingglass") }
        } description: {
            Text(ShellText.find("find.empty.message"))
        } actions: {
            Button { clear() } label: { Text(ShellText.find("find.empty.clear")) }
            // The list is only one place to look: the palette searches the whole repository (qa-10).
            if let host = window as? any PaletteHosting {
                Button { RepositorySearch.start(query, in: host) } label: { Text(ShellText.find("find.empty.repo")) }
            }
        }
        .symbolRenderingMode(.hierarchical)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .accessibilityElement(children: .combine)
    }
}

extension ShellText {
    static func find(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: "Find")
    }
}

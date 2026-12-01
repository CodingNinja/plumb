import PlumbDesign
import SwiftUI

extension View {
    /// The window's one search field (qa-10, SRC-01), the system's `.searchable` at the trailing edge as Mail and Finder
    /// have it:
    /// - on a screen with a list of its own (Documents, Systems, Decisions, Ideas, Findings, Agent Context, Today) that
    ///   screen's `listSearch` is the field and narrows its list as you type; the repository-wide search is ⌘K and the
    ///   "Search the Repository" button when a list has no match;
    /// - on every other screen (a folder, a file, the Timeline, Agents) this is a field for the whole repository.
    /// Either way the results are the command palette's (`RepositorySearch`), so there is one search.
    func repositorySearch(window: WindowModel) -> some View {
        modifier(RepositorySearchModifier(window: window))
    }
}

/// A search field for the whole repository, on screens that have no list of their own to narrow. Return opens the
/// palette's results for what was typed; Esc empties the field. Edit > Find (⌘F) and Edit > Find > Focus Search Field
/// (⌥⌘F) focus it.
private struct RepositorySearchModifier: ViewModifier {
    let window: WindowModel
    @State private var text = ""
    @FocusState private var focused: Bool

    func body(content: Content) -> some View {
        content
            .searchable(text: $text, placement: .toolbar, prompt: Text(ShellText.find("find.repo.prompt")))
            .searchFocused($focused)
            .onSubmit(of: .search) {
                RepositorySearch.start(text, in: window)
                text = ""
                focused = false
            }
            .focusedSceneValue(\.findCommandTarget, ListFindTarget { focused = true })
    }
}

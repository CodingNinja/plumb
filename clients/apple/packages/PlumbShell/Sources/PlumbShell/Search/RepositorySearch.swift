import Foundation

/// Searching the whole repository from anywhere but the palette itself (qa-10, SRC-01).
///
/// There is one search engine: the command palette (⌘K), which matches Systems, Decisions, Ideas and document titles
/// on this side and asks the daemon's `knowledge.search` for text. The toolbar field and the "Search Whole Repository"
/// button do not search; they open the palette with the words already typed (`start`), and the palette reads the
/// words back (`takeSeed`) when it appears.
@MainActor
public enum RepositorySearch {
    /// Words waiting for a window's palette, keyed by the window (a window object lives as long as its window).
    private static var seeds: [ObjectIdentifier: String] = [:]

    /// Opens the window's palette with `query` already typed in it. Blank text opens the palette empty, as ⌘K does.
    public static func start(_ query: String, in window: any PaletteHosting) {
        let words = query.trimmingCharacters(in: .whitespacesAndNewlines)
        let key = ObjectIdentifier(window)
        if words.isEmpty, window.isPaletteVisible {
            // The toolbar button is a toggle, as ⌘K is.
            window.isPaletteVisible = false
            return
        }
        seeds[key] = words.isEmpty ? nil : words
        if window.isPaletteVisible {
            // Already open: close and reopen so the palette reads the new words when it appears.
            window.isPaletteVisible = false
            DispatchQueue.main.async { window.isPaletteVisible = true }
        } else {
            window.isPaletteVisible = true
        }
    }

    /// The words `start` left for this window's palette, once.
    public static func takeSeed(for window: any PaletteHosting) -> String? {
        seeds.removeValue(forKey: ObjectIdentifier(window))
    }

    /// True when the screen for `destination` has its own search field that narrows its list as you type (`listSearch`,
    /// b2-34). Those screens keep that field in the toolbar and the window adds a "Search Repository" button beside
    /// it; every other screen gets the window's own repository field instead, so no screen is without a search field.
    public static func hasLocalSearch(_ destination: SidebarDestination) -> Bool {
        switch destination {
        case .today, .systems, .decisions, .ideas, .documents, .agentContext, .findings: true
        case .timeline, .agents, .folder, .file, .repository: false
        }
    }

    /// Whether the window's own repository search field is shown: a repository is open and the screen has no field of
    /// its own.
    public static func showsRepositoryField(repoID: String?, destination: SidebarDestination) -> Bool {
        repoID != nil && !hasLocalSearch(destination)
    }
}

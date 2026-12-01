import Foundation
@testable import PlumbShell
import Testing

// qa-10 (SRC-01, SRC-02): the toolbar's repository search hands what was typed to the palette.

@MainActor
@Suite("Repository search")
struct RepositorySearchTests {
    private func window(repo: String? = "r_tell", destination: SidebarDestination = .timeline) -> WindowModel {
        let suite = UserDefaults(suiteName: UUID().uuidString) ?? .standard
        let route = WindowRoute(repo: repo.map { .repo(id: $0) } ?? .all, destination: destination)
        return WindowModel(route: route, defaults: suite)
    }

    @Test("Return in the field opens the palette with the words already typed, once")
    func startSeeds() {
        let w = window()
        RepositorySearch.start("  trim calibration ", in: w)
        #expect(w.isPaletteVisible)
        #expect(RepositorySearch.takeSeed(for: w) == "trim calibration")
        #expect(RepositorySearch.takeSeed(for: w) == nil)
    }

    @Test("a blank field opens the palette empty, as ⌘K does, and the button toggles it closed again")
    func blank() {
        let w = window()
        RepositorySearch.start("   ", in: w)
        #expect(w.isPaletteVisible)
        #expect(RepositorySearch.takeSeed(for: w) == nil)
        RepositorySearch.start("", in: w)
        #expect(!w.isPaletteVisible)
    }

    @Test("words for one window never reach another window's palette")
    func perWindow() {
        let a = window(), b = window()
        RepositorySearch.start("decision", in: a)
        #expect(RepositorySearch.takeSeed(for: b) == nil)
        #expect(RepositorySearch.takeSeed(for: a) == "decision")
    }

    @Test("every screen has a search: its own list field, or the window's repository field")
    func everyScreenHasOne() {
        let destinations: [SidebarDestination] = SidebarDestination.rows + [.findings(.safeToArchive), .folder(path: ""), .folder(path: "docs"), .file(path: "a.go")]
        for destination in destinations {
            let own = RepositorySearch.hasLocalSearch(destination)
            let field = RepositorySearch.showsRepositoryField(repoID: "r_tell", destination: destination)
            #expect(own != field, "\(destination): exactly one search field")
        }
    }

    @Test("the lists that narrow as you type keep their own field; folders, files, the timeline and agents get the repository field")
    func which() {
        for destination: SidebarDestination in [.today, .systems, .decisions, .ideas, .documents, .agentContext, .findings(nil)] {
            #expect(RepositorySearch.hasLocalSearch(destination))
        }
        for destination: SidebarDestination in [.timeline, .agents, .folder(path: ""), .file(path: "main.go")] {
            #expect(!RepositorySearch.hasLocalSearch(destination))
        }
    }

    @Test("with no repository open there is nothing to search, so no repository field")
    func noRepository() {
        #expect(!RepositorySearch.showsRepositoryField(repoID: nil, destination: .timeline))
    }
}

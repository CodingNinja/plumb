import AppKit
import Foundation
@testable import PlumbShell
import Testing

@Suite("SidebarDestination")
struct SidebarDestinationTests {
    @Test func nineRows() {
        // The ⌘1-⌘9 numbers are no longer fixed here: they follow the lens's sidebar (ShortcutsFollowSidebarTests).
        #expect(SidebarDestination.rows.count == 9)
        #expect(Set(SidebarDestination.rows).count == 9)
    }

    @Test func savedFiltersBelongToFindings() {
        for filter in FindingsFilter.saved + [.heldByQuietStart(repoID: "r")] {
            let destination = SidebarDestination.findings(filter)
            #expect(LensCatalog.build.shortcutNumber(of: destination) == nil)
            #expect(destination.parent == .findings(nil))
            #expect(destination.section == .activity)
        }
        #expect(SidebarDestination.rows.allSatisfy { $0.parent == nil })
        #expect(FindingsFilter.saved == [.safeToArchive, .conflicts, .agentFiles])
    }

    /// APP_DESIGN §5.6, Sidebar row, verbatim.
    @Test func symbolsFollowTheSpec() {
        let expected = [
            "sun.max",
            "cube",
            "signpost.right.and.left",
            "lightbulb",
            "books.vertical",
            "text.and.command.macwindow",
            "clock.arrow.circlepath",
            "terminal",
            "stethoscope"
        ]
        #expect(SidebarDestination.rows.map(\.symbolName) == expected)
        #expect(SidebarDestination.findings(.safeToArchive).symbolName == "archivebox")
    }

    @MainActor
    @Test func everySymbolExistsInThisSDK() {
        let all = SidebarDestination.rows + FindingsFilter.saved.map { .findings($0) } + [.findings(.heldByQuietStart(repoID: "r"))]
        for destination in all {
            #expect(NSImage(systemSymbolName: destination.symbolName, accessibilityDescription: nil) != nil, "\(destination.symbolName)")
        }
    }

    @Test func sectionsAndMilestones() {
        #expect(SidebarDestination.rows.map(\.section) == [nil, .knowledge, .knowledge, .knowledge, .sources, .sources, .activity, .sources, .activity])
        #expect(SidebarSection.allCases == [.knowledge, .sources, .activity])
        #expect(SidebarDestination.rows.map(\.screenMilestone) == [.m7a, .m7b, .m7b, .m7b, .m7b, .m7c, .m7c, .m7c, .m7b])
        #expect(ShellMilestone.m7a.rawValue == "M7a")
    }

    @Test func titlesComeFromTheCatalog() throws {
        try #require(
            ShellText.isCompiled(table: "ShellCore"),
            "ShellCore.xcstrings is not compiled into the bundle: run make test-shell (plain swift test copies catalogs without compiling them)"
        )
        let titles = SidebarDestination.rows.map { String(localized: $0.title) }
        #expect(titles == ["Today", "Systems", "Decisions", "Ideas", "Documents", "Agent Context", "Timeline", "Agents", "Findings"])
        #expect(FindingsFilter.saved.map { String(localized: $0.title) } == ["Safe to archive", "Conflicts", "Agent files"])
        #expect(String(localized: FindingsFilter.heldByQuietStart(repoID: "r").title) == "Held by quiet start")
        #expect(SidebarSection.allCases.map { String(localized: $0.title) } == ["Knowledge", "Sources", "Activity"])
    }

    @Test("a reader's names for the rows say what each page holds, and a developer's stay as the spec has them (pp-07)")
    func plainTitles() throws {
        try #require(ShellText.isCompiled(table: "ShellCore"), "run through make test-shell, which compiles the catalogs")
        let plain = SidebarDestination.rows.map { String(localized: $0.title(register: .plain)) }
        #expect(plain == [
            "Today", "Project areas", "Decisions", "Ideas", "Documents", "What AI assistants read", "Recent changes", "AI assistants", "Things to check",
        ])
        let technical = SidebarDestination.rows.map { String(localized: $0.title(register: .technical)) }
        #expect(technical == SidebarDestination.rows.map { String(localized: $0.title) })
        #expect(plain != technical)
        // A reader meets no jargon in a row name.
        for word in ["Systems", "Findings", "Timeline", "Agent Context", "Agents"] {
            #expect(!plain.contains(word), "\(word)")
        }
    }

    @Test func codableRoundTrip() throws {
        let all = SidebarDestination.rows + [.findings(.heldByQuietStart(repoID: "telltale"))]
        let data = try JSONEncoder().encode(all)
        #expect(try JSONDecoder().decode([SidebarDestination].self, from: data) == all)
    }
}

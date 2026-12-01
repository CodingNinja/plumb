import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private let telltale = "r_9776797959db"

@MainActor
private func eventually(_ condition: @MainActor () -> Bool) async -> Bool {
    for _ in 0 ..< 500 {
        if condition() { return true }
        try? await Task.sleep(for: .milliseconds(10))
    }
    return condition()
}

@MainActor
private func makeWindow(_ route: WindowRoute) -> WindowModel {
    WindowModel(route: route, defaults: UserDefaults(suiteName: "plumb.window.tests.\(UUID().uuidString)") ?? .standard)
}

@MainActor
@Suite("ShellWindowRoot")
struct ShellWindowRootTests {
    @Test("every sidebar destination routes to Today or to a scaffold of its milestone")
    func routing() {
        let all = SidebarDestination.rows + FindingsFilter.saved.map { .findings($0) } + [.findings(.heldByQuietStart(repoID: telltale))]
        for destination in all {
            let kind = WindowDestinationKind(destination)
            if destination == .today {
                #expect(kind == .today)
            } else {
                #expect(kind == .scaffold(destination.screenMilestone))
            }
        }
        #expect(WindowDestinationKind(.systems) == .scaffold(.m7b))
        #expect(WindowDestinationKind(.findings(.conflicts)) == .scaffold(.m7b))
        #expect(WindowDestinationKind(.timeline) == .scaffold(.m7c))
        #expect(WindowDestinationKind(.agents) == .scaffold(.m7c))
        #expect(WindowDestinationKind(.agentContext) == .scaffold(.m7c))
    }

    @Test("no screen has a prominent toolbar action or a list column; only Today has inspector content")
    func toolbarHasNoProminentAction() {
        for destination in SidebarDestination.rows {
            let kind = WindowDestinationKind(destination)
            #expect(!kind.hasProminentAction)
            #expect(kind.providesInspector == (destination == .today))
            #expect(!kind.usesListColumn)
        }
    }

    @Test("scaffold destinations show the row's real count as one typed-plural sentence, in the profile's words")
    func scaffoldCounts() throws {
        guard ShellText.isCompiled(table: "Window") else { return }
        func sentence(_ destination: SidebarDestination, _ accessory: SidebarAccessory, _ register: WordRegister) -> String? {
            ScaffoldDestination.sentence(destination: destination, accessory: accessory, register: register).map { String(localized: $0) }
        }
        #expect(sentence(.documents, .count(148), .technical) == "148 documents")
        #expect(sentence(.documents, .count(1), .technical) == "1 document")
        #expect(sentence(.systems, .count(5), .technical) == "5 systems")
        #expect(sentence(.decisions, .count(0), .technical) == "0 decisions")
        #expect(sentence(.agentContext, .warning(3), .technical) == "3 agent files")
        #expect(sentence(.findings(.conflicts), .count(2), .technical) == "2 conflicts")
        #expect(sentence(.findings(nil), .count(203), .technical) == "203 findings")
        // A reader's words carry no developer noun (pp-17/18).
        #expect(sentence(.systems, .count(5), .plain) == "5 project areas")
        #expect(sentence(.agentContext, .warning(3), .plain) == "3 instruction files for AI assistants")
        #expect(sentence(.findings(.conflicts), .count(2), .plain) == "2 pairs of documents that disagree")
        #expect(sentence(.findings(nil), .count(203), .plain) == "203 things to check")
        #expect(sentence(.documents, .count(148), .plain) == "148 documents")
        for register in [WordRegister.technical, .plain] {
            #expect(sentence(.timeline, .none, register) == nil)
            #expect(sentence(.systems, .none, register) == nil)
        }
    }

    @Test("a scaffold built from the sidebar's rows carries only counts of the fixtures")
    func scaffoldFromRows() async throws {
        let clock = ManualClock()
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: clock, eventInterval: .seconds(2))
        let window = makeWindow(WindowRoute(repo: .repo(id: telltale)))
        let sidebar = SidebarModel(
            window: window, backend: backend,
            scopeFor: { repoID, _ in Scope(repoID: repoID, kind: .default, name: "main") }
        )
        sidebar.start()
        defer { sidebar.stop() }
        #expect(await eventually { sidebar.summary != nil })
        let documents = ScaffoldDestination(row: sidebar.row(for: .documents))
        #expect(documents.milestone == .m7b)
        #expect(documents.symbolName == "books.vertical")
        #expect(documents.countSentence != nil)
        let timeline = ScaffoldDestination(row: sidebar.row(for: .timeline))
        #expect(timeline.milestone == .m7c)
        #expect(timeline.countSentence == nil)
        if ShellText.isCompiled(table: "Window") {
            #expect(documents.countSentence.map { String(localized: $0) } == "152 documents")
        }
    }

    @Test("the breadcrumb names the repository, the parent and the destination, each clickable but the last")
    func breadcrumb() {
        let window = makeWindow(WindowRoute(repo: .repo(id: telltale), destination: .findings(.conflicts)))
        let segments = Breadcrumb.segments(for: window, repoName: "Telltale") { "T:\($0.symbolName)" }
        #expect(segments.map(\.title) == ["Telltale", "T:stethoscope", "T:\(FindingsFilter.conflicts.symbolName)"])
        // The repository's name opens its home page, the top folder (b2-40), so it is the first segment for every page.
        #expect(segments.map(\.destination) == [.folder(path: ""), .findings(nil), .findings(.conflicts)])
        #expect(segments.map(\.isCurrent) == [false, false, true])
        window.show(.today)
        let today = Breadcrumb.segments(for: window, repoName: "Telltale") { _ in "x" }
        #expect(today.map(\.destination) == [.folder(path: ""), .today])
        #expect(today.map(\.isCurrent) == [false, true])
    }

    @Test("a folder's breadcrumb is the repository and each enclosing folder, as Finder's path bar; a click carries where you came from")
    func folderBreadcrumb() {
        let window = makeWindow(WindowRoute(repo: .repo(id: telltale), destination: .folder(path: "src/trim")))
        let segments = Breadcrumb.segments(for: window, repoName: "Telltale") { _ in "x" }
        #expect(segments.map(\.title) == ["Telltale", "src", "trim"])
        #expect(segments.map(\.destination) == [.folder(path: ""), .folder(path: "src"), .folder(path: "src/trim")])
        #expect(segments.map(\.isCurrent) == [false, false, true])
        #expect(segments.map(\.select) == ["src", "src/trim", nil])
    }

    @Test("a file's breadcrumb ends on the file; the folders above it open their pages with the way down chosen")
    func fileBreadcrumb() {
        let window = makeWindow(WindowRoute(repo: .repo(id: telltale), destination: .file(path: "src/trim/Trim.swift")))
        let segments = Breadcrumb.segments(for: window, repoName: "Telltale") { _ in "x" }
        #expect(segments.map(\.title) == ["Telltale", "src", "trim", "Trim.swift"])
        #expect(segments.map(\.destination) == [.folder(path: ""), .folder(path: "src"), .folder(path: "src/trim"), .file(path: "src/trim/Trim.swift")])
        #expect(segments.map(\.isCurrent) == [false, false, false, true])
        #expect(segments.map(\.select) == ["src", "src/trim", "src/trim/Trim.swift", nil])
    }

    @Test("without a repository name there is no first segment to click")
    func breadcrumbWithoutRepoName() {
        let window = makeWindow(WindowRoute(repo: .repo(id: telltale), destination: .folder(path: "docs")))
        let segments = Breadcrumb.segments(for: window, repoName: nil) { _ in "x" }
        #expect(segments.map(\.title) == ["docs"])
    }

    @Test("All repositories shows only Today and a single breadcrumb segment")
    func allRepositories() {
        let window = makeWindow(WindowRoute(repo: .all))
        for destination in SidebarDestination.rows {
            #expect(window.isAvailable(destination) == (destination == .today))
        }
        window.show(.documents)
        #expect(window.destination == .today)
        let segments = Breadcrumb.segments(for: window, repoName: nil) { _ in "x" }
        #expect(segments.count == 1)
        #expect(window.sidebarVisibility == .all, "the sidebar stays: its header holds the repository switcher (lead-160)")
    }
}

import AppKit
import Observation
import PlumbClient
import UniformTypeIdentifiers

/// The first minute after a repository is added: the window moves to the Repository page, the card says what Plumb
/// is doing (a climbing count of documents found), and two gentle offers follow. Also writes the Markdown export.
@MainActor @Observable
public final class FirstRunCoordinator {
    public static let shared = FirstRunCoordinator()

    /// The repository whose first-run card is showing; nil when none.
    private(set) var activeRepoID: String?
    /// True until a window showing `activeRepoID` has moved to the Repository page.
    private(set) var needsNavigation = false
    /// What answers the briefing; set by the window that shows it.
    @ObservationIgnored var briefingSource: (any RepositoryBriefing)?
    /// Said after an export fails, for the card or the menu to show.
    private(set) var exportProblem: String?

    public init() {}

    /// Called when Add Repository has added `repoID` and is about to show it.
    public func repositoryAdded(_ repoID: String) {
        activeRepoID = repoID
        needsNavigation = true
        exportProblem = nil
    }

    func navigationDone() { needsNavigation = false }

    func dismiss() {
        activeRepoID = nil
        needsNavigation = false
    }

    /// File > Export Briefing as Markdown…: reads the briefing, then asks where to save it.
    func exportBriefing(repoID: String, repoName: String?) {
        guard let source = briefingSource else { return }
        Task { @MainActor in
            do {
                let briefing = try await source.reposBriefing(ReposBriefingParams(repoID: repoID))
                let text = BriefingMarkdown.render(briefing, repoName: repoName)
                let panel = NSSavePanel()
                panel.allowedContentTypes = [UTType(filenameExtension: "md") ?? .plainText]
                panel.nameFieldStringValue = (repoName ?? "Briefing") + " briefing.md"
                panel.canCreateDirectories = true
                panel.title = FirstRunText.plain("firstrun.export.panelTitle")
                guard panel.runModal() == .OK, let url = panel.url else { return }
                try text.write(to: url, atomically: true, encoding: .utf8)
                exportProblem = nil
            } catch {
                exportProblem = FirstRunText.plain("firstrun.export.failed")
                let alert = NSAlert()
                alert.messageText = FirstRunText.plain("firstrun.export.failed")
                alert.informativeText = FirstRunText.plain("firstrun.export.failed.next")
                alert.runModal()
            }
        }
    }

    var canExport: Bool { briefingSource != nil }
}

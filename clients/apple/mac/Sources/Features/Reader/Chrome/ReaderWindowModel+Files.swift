import AppKit
import OSLog
import PlumbClient
import PlumbRender
import PlumbShell

/// Opening a file a link names (b2-41, b2-43): the document it is; else the file's own page (design/ideas.file-page.md)
/// in a main window; else, when the link names a line, the person's editor at once (a sentence says so). Never silent.
enum ReaderFileOpening {
    enum Outcome: Equatable {
        /// The file is a document: open it as one.
        case document(String)
        /// The file is code or anything else Plumb has no reader for: it has its own page.
        case filePage
        /// What happened, to show at the link (opened in the editor, or why it could not open).
        case notice(String)
    }

    private static let log = Logger(subsystem: "app.plumb.mac", category: "links")

    @MainActor
    static func open(client: PlumbClient, scope: Scope, path: String, line: Int?) async -> Outcome {
        if let detail = try? await client.api.documentsGet(DocumentsGetParams(scope: scope, path: path)) {
            return .document(detail.docUID)
        }
        // A link to a line (`decomp.c:120`) means the code itself: the editor. A link to the file is about the file.
        if line == nil { return .filePage }
        let name = (path as NSString).lastPathComponent
        let root: String?
        do {
            root = try await client.api.reposList(ReposListParams()).repos.first(where: { $0.repoID == scope.repoID })?.localRoot
        } catch {
            log.error("repos.list failed opening a linked file: \(String(describing: error), privacy: .public)")
            root = nil
        }
        guard let root, let file = ShellRouting.fileURL(localRoot: root, path: path) else {
            return .notice(String(format: ReaderLinkText.string("link.file.noFolder"), path))
        }
        guard FileManager.default.fileExists(atPath: file.path) else {
            return .notice(String(format: ReaderLinkText.string("link.file.notOnDisk"), path))
        }
        // The editor chosen in Settings > General; Automatic (or one no longer installed) is the system's choice.
        let app = EditorPreference.appURL() ?? NSWorkspace.shared.urlForApplication(toOpen: file)
        guard let app else {
            return .notice(String(format: ReaderLinkText.string("link.file.editorFailed"), name))
        }
        do {
            _ = try await NSWorkspace.shared.open([file], withApplicationAt: app, configuration: NSWorkspace.OpenConfiguration())
        } catch {
            log.error("editor refused a linked file: \(String(describing: error), privacy: .public)")
            return .notice(String(format: ReaderLinkText.string("link.file.editorFailed"), name))
        }
        let editor = FileManager.default.displayName(atPath: app.path)
        if editor.isEmpty {
            return .notice(String(format: ReaderLinkText.string("link.file.openedInEditor.plain"), name))
        }
        return .notice(String(format: ReaderLinkText.string("link.file.openedInEditor"), name, (editor as NSString).deletingPathExtension))
    }
}

extension Notification.Name {
    /// A reader window asks the app to open a file's page (object: the window's model; userInfo: `FilePageRequest`).
    static let plumbOpenFilePage = Notification.Name("app.plumb.mac.openFilePage")
    /// A reader window asks the app to show the repository's timeline (userInfo: "repoID").
    static let plumbOpenTimeline = Notification.Name("app.plumb.mac.openTimeline")
}

/// Which file page to open, and in which repository.
struct FilePageRequest {
    static let key = "request"
    let repoID: String
    let path: String
}

extension ReaderWindowModel {
    /// Document > Show in Finder: the document's file in a Finder window. Nothing to show when the repository has no copy on this Mac.
    func revealInFinder() {
        guard let repoID, let path = documentPath else { return }
        Task { @MainActor [client = app.client] in
            let root = try? await client.api.reposList(ReposListParams()).repos.first(where: { $0.repoID == repoID })?.localRoot
            if let root, let file = ShellRouting.fileURL(localRoot: root, path: path) {
                NSWorkspace.shared.activateFileViewerSelecting([file])
            } else {
                NSSound.beep()
            }
        }
    }

    /// Document > History: the repository's timeline in a main window.
    func showHistory() {
        guard let repoID else { return }
        NotificationCenter.default.post(name: .plumbOpenTimeline, object: self, userInfo: ["repoID": repoID])
    }

    /// The file's own page opens in a main window (focusing one that already shows it), as a folder page does; the
    /// window's view does the opening, since only a view holds `openWindow`.
    func openFilePage(repoID: String, path: String) {
        NotificationCenter.default.post(name: .plumbOpenFilePage, object: self, userInfo: [FilePageRequest.key: FilePageRequest(repoID: repoID, path: path)])
    }
}

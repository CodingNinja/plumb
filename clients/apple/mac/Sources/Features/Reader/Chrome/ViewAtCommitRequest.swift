import Foundation
import PlumbShell

/// "View at this commit" (APP_DESIGN 4.5.12). Anything that lists commits (the History tab, a Timeline row's context
/// menu) sends one of these to open a document as it was at that commit. The app answers by opening a read-only reader
/// window on sepia paper with a banner (`ViewAtCommitBanner`); Esc or "Back to Today's Version" returns.
///
/// Usage for fp-46b4 / fp-46b6: take a `ViewAtCommitRequest` and call `request(repoID, docUID, commit)`; build one
/// from a window opener with `ViewAtCommitRequest.opening(openWindow)`.
typealias ViewAtCommitRequest = @MainActor (_ repoID: String, _ docUID: String, _ commit: String) -> Void

enum ViewAtCommitRoutes {
    /// The route that reads the document as of the commit.
    static func route(repoID: String, docUID: String, commit: String) -> DocumentRoute {
        DocumentRoute(repoID: repoID, docUID: docUID, commit: commit)
    }

    /// The route for today's version of the same document.
    static func today(of route: DocumentRoute) -> DocumentRoute {
        DocumentRoute(repoID: route.repoID, docUID: route.docUID, path: route.path)
    }
}

extension ViewAtCommitRoutes {
    /// A request that opens the commit's version through a window opener.
    static func request(opening openWindow: @escaping @MainActor (DocumentRoute) -> Void) -> ViewAtCommitRequest {
        { repoID, docUID, commit in openWindow(route(repoID: repoID, docUID: docUID, commit: commit)) }
    }
}

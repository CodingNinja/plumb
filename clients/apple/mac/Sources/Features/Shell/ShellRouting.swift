import Foundation
import PlumbClient
import PlumbShell

/// The pure routing rules of the Mac host (APP_DESIGN 4.2, 4.9): which route a new window opens, where a
/// `plumb://` URL goes and which file Open in Editor opens. No windows or system calls, so the app tests cover them.
enum ShellRouting {
    /// A new window with no saved route: All repositories when there is more than one repository, else that
    /// repository (Today either way); no repository yet shows All repositories.
    /// The screen is the one Settings > General says new windows open on.
    static func defaultRoute(repoIDs: [String], defaults: UserDefaults = .standard) -> WindowRoute {
        repoIDs.count == 1 ? WindowRoute(repo: .repo(id: repoIDs[0])).openingOnStartScreen(defaults: defaults) : WindowRoute(repo: .all)
    }

    /// The route a `plumb://` URL opens; nil for any other scheme or a link PlumbLink cannot parse.
    /// `plumb://today` is the daemon's All repositories link.
    static func route(forURL url: URL) -> WindowRoute? {
        guard url.scheme == PlumbLink.scheme else { return nil }
        if url.host == "today", url.pathComponents.filter({ $0 != "/" }).isEmpty {
            return WindowRoute(repo: .all)
        }
        return PlumbLink(url: url)?.route
    }

    /// The route a menu bar action opens; nil for `.app`, which only brings Plumb forward.
    static func route(for menuBar: MenuBarRoute) -> WindowRoute? {
        switch menuBar {
        case let .today(selection): WindowRoute(repo: selection)
        // The Today list has no deep selection yet, so an item opens its repository's Today.
        case let .item(repoID, _): WindowRoute(repo: .repo(id: repoID))
        case .app: nil
        }
    }

    /// The route a notification response opens; nil for Open in Editor, which opens a file instead.
    static func route(for response: NotificationResponse) -> WindowRoute? {
        switch response {
        case let .openRoute(route): route
        case .openInEditor: nil
        }
    }

    /// The file `path` names under `localRoot`; nil for an empty, absolute or escaping path (Open in Editor only
    /// opens files inside the repository).
    static func fileURL(localRoot: String, path: String) -> URL? {
        guard !localRoot.isEmpty, !path.isEmpty, !path.hasPrefix("/") else { return nil }
        let root = URL(fileURLWithPath: localRoot, isDirectory: true).standardizedFileURL
        let file = root.appending(path: path).standardizedFileURL
        guard file.path.hasPrefix(root.path + "/") else { return nil }
        return file
    }
}

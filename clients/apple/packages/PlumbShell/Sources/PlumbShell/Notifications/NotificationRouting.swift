import Foundation
import PlumbClient

/// Turns a notification's deep link into the window route that shows it.
public enum NotificationRouting {
    /// `plumb://today` and `plumb://repo/{id}/today[/{itemID}]` are the Today targets the daemon posts; every other
    /// form goes through `PlumbLink` (m7a-04). A link neither understands falls back to the repository's Today (or
    /// All repositories) so a tap always lands somewhere sensible.
    public static func route(for link: DeepLink) -> WindowRoute {
        if let url = URL(string: link.url), url.scheme == PlumbLink.scheme {
            let parts = url.pathComponents.filter { $0 != "/" }
            if url.host == "today", parts.isEmpty {
                return WindowRoute(repo: .all)
            }
            if url.host == "repo", parts.count >= 2, parts[1] == "today" {
                return WindowRoute(repo: .repo(id: parts[0]))
            }
            if let parsed = PlumbLink(url: url) {
                return parsed.route
            }
        }
        if let repoID = link.repoID {
            return WindowRoute(repo: .repo(id: repoID))
        }
        return WindowRoute(repo: .all)
    }
}

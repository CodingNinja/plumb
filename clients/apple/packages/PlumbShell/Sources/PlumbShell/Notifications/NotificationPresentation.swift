import Foundation
import PlumbClient

/// How the system shows one notification, as plain values, so the mapping from the wire is testable without an app
/// bundle. Title and body are the daemon's deterministic text, verbatim (S49): the client never rewrites them.
public struct NotificationPresentation: Hashable, Sendable {
    /// The interruption levels Plumb can use. There is deliberately no time-sensitive or critical case (APP_DESIGN
    /// 4.12: never the time-sensitive interruption level).
    public enum Level: Hashable, Sendable {
        case passive
        case active
    }

    public enum Action: String, Hashable, Sendable {
        /// Opens the target route.
        case review = "plumb.notification.review"
        /// Opens the target document in the user's editor.
        case openInEditor = "plumb.notification.open-in-editor"
        /// Stops notifications for the notification's repository (repo-scope `notifications.muted`).
        case muteRepository = "plumb.notification.mute-repository"
    }

    /// The `userInfo` key that carries the deep link URL, the only thing besides title and body.
    public static let linkKey = "plumb.link"
    public static let repoKey = "plumb.repo"
    public static let docKey = "plumb.doc"
    /// The thread of a notification that is not about one repository (the combined daily summary).
    public static let combinedThread = "all"

    public var title: String
    public var body: String
    public var categoryIdentifier: String
    public var threadIdentifier: String
    public var level: Level
    public var userInfo: [String: String]
    public var actions: [Action]

    /// - Parameter canOpenInEditor: the repository has a `local_root` (S48) and the editor can be opened.
    public init(_ notification: NotificationPosted, canOpenInEditor: Bool) {
        title = notification.title
        body = notification.body
        let hasDocument = notification.target.docUID != nil
        let editor = canOpenInEditor && hasDocument
        categoryIdentifier = Self.categoryIdentifier(notification.category, openInEditor: editor)
        threadIdentifier = notification.repoID ?? notification.target.repoID ?? Self.combinedThread
        level = Self.level(notification.interruption)
        var info = [Self.linkKey: notification.target.url]
        if let repoID = notification.target.repoID ?? notification.repoID {
            info[Self.repoKey] = repoID
        }
        if let docUID = notification.target.docUID {
            info[Self.docKey] = docUID
        }
        userInfo = info
        actions = editor ? [.review, .openInEditor] : [.review]
    }

    /// `passive` and `active` are the catalogue's two values; any other value (a newer daemon) is passive.
    public static func level(_ interruption: Interruption) -> Level {
        switch interruption {
        case .active: .active
        default: .passive
        }
    }

    /// One system category per alert rule; the variant with Open in Editor has its own identifier because a
    /// category's actions are fixed.
    public static func categoryIdentifier(_ category: NotificationCategory, openInEditor: Bool) -> String {
        "plumb.\(category.rawValue)" + (openInEditor ? ".editor" : "")
    }
}

import Foundation

/// One clickable segment of the toolbar breadcrumb.
public struct BreadcrumbSegment: Identifiable, Equatable, Sendable {
    public let title: String
    /// Where a click goes.
    public let destination: SidebarDestination
    /// The last segment is where the window already is.
    public let isCurrent: Bool

    /// What the folder page opens with chosen when this segment is a folder: the place the person came from (the next
    /// folder or the document on the way down), as Finder's Enclosing Folder and ⌘↑ do. Nil when it names no folder.
    public let select: String?

    /// Where inside the destination's page this segment goes: the open item for the segment that names it, nil for the
    /// collection itself (its overview). Only meaningful with `destination` equal to the window's own.
    var drill: DrillPath?

    /// The other items of the collection, offered in a menu on the collection's segment while the narrow column is hidden
    /// (the window is too narrow for it, or ⌃⌘L hid it), so the siblings are never out of reach.
    var siblings: [DrillSibling] = []

    public init(title: String, destination: SidebarDestination, isCurrent: Bool, select: String? = nil) {
        self.title = title
        self.destination = destination
        self.isCurrent = isCurrent
        self.select = select
    }

    public var id: String { "\(title)|\(destination)|\(isCurrent)" }
}

/// What the breadcrumb draws: a segment, or the folders in the middle of a long path folded into one menu (as Finder's
/// path bar and Safari's tab overflow do), so the path never pushes the toolbar's buttons into its overflow.
public enum BreadcrumbItem: Identifiable, Equatable, Sendable {
    case segment(BreadcrumbSegment)
    case folded([BreadcrumbSegment])

    public var id: String {
        switch self {
        case let .segment(segment): segment.id
        case let .folded(segments): "folded|" + segments.map(\.id).joined(separator: ",")
        }
    }
}

extension Breadcrumb {
    /// The first segment (the repository) and the last two (where you are and where you came from) always show; a
    /// longer path folds what lies between into one item, so at most `limit` items draw.
    public static func items(_ segments: [BreadcrumbSegment], limit: Int = 4) -> [BreadcrumbItem] {
        guard segments.count > limit, limit >= 3 else { return segments.map(BreadcrumbItem.segment) }
        let tail = limit - 2
        let hidden = Array(segments[1 ..< (segments.count - tail)])
        return [.segment(segments[0]), .folded(hidden)] + segments.suffix(tail).map(BreadcrumbItem.segment)
    }
}

/// The breadcrumb of a window: the repository (its root folder page), then the destination's parent and the
/// destination itself; a folder page shows its enclosing folders.
public enum Breadcrumb {
    /// "All repositories" is a single segment; a repository shows its name, then the destination (a saved Findings
    /// filter shows Findings first). `title` gives the lens's name of a destination.
    @MainActor
    public static func segments(
        for window: WindowModel,
        repoName: String?,
        title: (SidebarDestination) -> String
    ) -> [BreadcrumbSegment] {
        let destination = window.destination
        if window.isAllRepositories {
            return [BreadcrumbSegment(title: String(localized: ShellText.window("window.breadcrumb.all_repos")), destination: .today, isCurrent: true)]
        }
        var segments: [BreadcrumbSegment] = []
        // Where the person is, so a click on a folder up the path can show the place they came from chosen.
        var here: String?
        switch destination {
        case let .folder(path), let .file(path): here = path.isEmpty ? nil : path
        default: break
        }
        // The repository's name opens its home page, the root folder page (b2-40, directory links §6.1).
        if let repoName {
            segments.append(BreadcrumbSegment(title: repoName, destination: .folder(path: ""), isCurrent: destination == .folder(path: ""), select: here.flatMap { FolderPath.child(of: "", holding: $0) }))
        }
        if case let .folder(path) = destination {
            // Every enclosing folder is a segment of its own, as Finder's path bar.
            for folder in FolderPath.ancestry(of: path) {
                segments.append(BreadcrumbSegment(title: FolderPath.name(of: folder), destination: .folder(path: folder), isCurrent: folder == path, select: here.flatMap { FolderPath.child(of: folder, holding: $0) }))
            }
        } else if case let .file(path) = destination {
            // repository › folders › file: the enclosing folders open their pages, the file is where you are.
            for folder in FolderPath.ancestry(of: FolderPath.parent(of: path)) {
                segments.append(BreadcrumbSegment(title: FolderPath.name(of: folder), destination: .folder(path: folder), isCurrent: false, select: here.flatMap { FolderPath.child(of: folder, holding: $0) }))
            }
            segments.append(BreadcrumbSegment(title: FolderPath.name(of: path), destination: destination, isCurrent: true))
        } else {
            if let parent = destination.parent {
                segments.append(BreadcrumbSegment(title: title(parent), destination: parent, isCurrent: false))
            }
            var collection = BreadcrumbSegment(title: title(destination), destination: destination, isCurrent: window.route.drill == nil)
            if let drill = window.route.drill {
                // Repo › Systems › Billing, then › the decision opened from it. "Systems" leaves the drill (the same move
                // Back plays in reverse); the last segment is where you are now.
                if !window.showsDrillColumn || !window.drillColumnFits {
                    collection.siblings = window.currentDrillDescription?.siblings ?? []
                }
                segments.append(collection)
                var item = BreadcrumbSegment(
                    title: window.drillItemTitle ?? String(localized: ShellText.window("window.breadcrumb.opening")),
                    destination: destination, isCurrent: drill.nested == nil
                )
                item.drill = DrillPath(item: drill.item)
                segments.append(item)
                if let nested = drill.nested {
                    var deeper = BreadcrumbSegment(
                        title: window.drillNestedTitle ?? title(nested.kind), destination: destination, isCurrent: true
                    )
                    deeper.drill = drill
                    segments.append(deeper)
                }
            } else {
                segments.append(collection)
            }
        }
        return segments
    }
}

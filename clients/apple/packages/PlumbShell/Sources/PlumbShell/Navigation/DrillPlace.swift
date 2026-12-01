import SwiftUI

/// A card on a drilled-in page that is itself opened (a decision on a System page): the kind of page it belongs to and
/// its key. Only the right-hand side shows it; the narrow column stays.
struct DrillItemRef: Codable, Hashable, Sendable {
    var kind: SidebarDestination
    var key: String

    init(kind: SidebarDestination, key: String) {
        self.kind = kind
        self.key = key
    }
}

/// Where a collection page is drilled to: the open item and, one level deeper, a card opened from that item's page.
/// Codable, so a relaunch reopens drilled in. A path saved by sys-nav as a bare string decodes as the item.
struct DrillPath: Codable, Hashable, Sendable {
    var item: String
    var nested: DrillItemRef?

    init(item: String, nested: DrillItemRef? = nil) {
        self.item = item
        self.nested = nested
    }

    init(from decoder: any Decoder) throws {
        if let single = try? decoder.singleValueContainer(), let step = try? single.decode(String.self) {
            self.init(item: step)
            return
        }
        let values = try decoder.container(keyedBy: CodingKeys.self)
        self.init(item: try values.decode(String.self, forKey: .item), nested: try values.decodeIfPresent(DrillItemRef.self, forKey: .nested))
    }

    private enum CodingKeys: String, CodingKey { case item, nested }
}

/// One item of the collection as the breadcrumb needs it: the key and the name the person sees.
struct DrillSibling: Hashable, Sendable {
    var key: String
    var title: String
}

/// What the page lists, handed to the window by the container: the collection's words and every item in list order. The
/// window shows the open item's name in the breadcrumb and, while the narrow column is hidden, the siblings in a menu on
/// the collection's segment.
struct DrillDescription: Hashable, Sendable {
    var collection: DrillCollection
    var siblings: [DrillSibling]
}

/// Where a collection page is inside its own drill, and how to move. The window supplies one for every collection page,
/// so going in is a step of the window's history (toolbar Back and Forward, ⌘[ and ⌘], Go › Back and the two-finger
/// swipe all work). Without one (renders, tests, previews) `DrillContainer` keeps the path itself.
///
/// The breadcrumb, the narrow column's highlight and the history all read the one `path`, so they always agree.
struct DrillPlace {
    /// The drill, or nil on the overview.
    var path: DrillPath?
    /// Opens an item from the overview: pushes one history step.
    let enter: @MainActor (String) -> Void
    /// Picks another item in the narrow column: replaces the current step, so ⌘[ goes back to the overview and not
    /// through every row the person arrowed past (decision 3 of the spec).
    let select: @MainActor (String) -> Void
    /// Opens a card from the open item's page: pushes one step, and only the right side changes.
    let enterNested: @MainActor (DrillItemRef) -> Void
    /// Goes up one level (⌘↑, Esc, the toolbar Back, the breadcrumb): a nested card to its item, an item to the
    /// overview. Takes the window's Back when the last step was this level's, so Forward returns into it.
    let leave: @MainActor () -> Void
    /// Whether the person wants the narrow column (View › Show Systems List, ⌃⌘L). The window owns it, so the menu item
    /// and the breadcrumb agree with the screen. Pass it to `DrillContainer(showsColumn:)`.
    var showsColumn: Binding<Bool> = .constant(true)
    /// Tells the window what the page lists, so the breadcrumb can name the open item and offer its siblings. The
    /// container calls it; a page never has to.
    var describe: @MainActor (DrillDescription) -> Void = { _ in }
    /// Tells the window the name of the card opened from the item's page (a decision's title), for the breadcrumb's last
    /// segment. The deeper page calls it as it appears (nav-05); until then the breadcrumb says the kind of page it is.
    var describeNested: @MainActor (DrillItemRef, String) -> Void = { _, _ in }

    var item: String? { path?.item }
    var nested: DrillItemRef? { path?.nested }
}

private struct DrillPlaceKey: EnvironmentKey {
    static let defaultValue: DrillPlace? = nil
}

extension EnvironmentValues {
    /// The window's drill for the page being shown (nil in renders and tests).
    var drillPlace: DrillPlace? {
        get { self[DrillPlaceKey.self] }
        set { self[DrillPlaceKey.self] = newValue }
    }
}

extension DrillPlace {
    /// A place that keeps its path in a binding: what the container uses when the window supplies none, and what tests
    /// and previews use.
    @MainActor static func local(_ path: Binding<DrillPath?>) -> DrillPlace {
        DrillPlace(
            path: path.wrappedValue,
            enter: { path.wrappedValue = DrillPath(item: $0) },
            select: { path.wrappedValue = DrillPath(item: $0) },
            enterNested: { ref in
                guard let current = path.wrappedValue else { return }
                path.wrappedValue = DrillPath(item: current.item, nested: ref)
            },
            leave: {
                guard let current = path.wrappedValue else { return }
                path.wrappedValue = current.nested == nil ? nil : DrillPath(item: current.item)
            }
        )
    }
}

/// Keeps what the overview was showing while an item is open, so Back returns to the same place: the card the scroll
/// was anchored on. A plain reference, so scrolling never redraws the screen. (The Map keeps its viewport in its own
/// model; the anchor is also kept in SceneStorage per page by the page, for a relaunch.)
@MainActor final class DrillReturnMemory {
    /// The key of the card the overview was scrolled to when the item opened.
    var overviewAnchor: String?

    init(overviewAnchor: String? = nil) { self.overviewAnchor = overviewAnchor }
}

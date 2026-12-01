/// A back/forward history of places (⌘[ and ⌘]): the current entry, the entries behind it and the ones ahead.
/// Opening a new place pushes the current one and clears what was ahead, like a browser. Pure value; the reader
/// window keeps one per window or tab. (`WindowModel` keeps its own stacks for the shell's routes.)
public struct NavigationHistory<Entry: Equatable> {
    /// Back entries kept; the oldest drop first.
    public static var limit: Int { 100 }

    public private(set) var current: Entry
    /// Oldest first; the last one is where Back goes.
    public private(set) var back: [Entry] = []
    /// The last one is where Forward goes.
    public private(set) var forward: [Entry] = []

    public init(_ current: Entry) {
        self.current = current
    }

    public var canGoBack: Bool { !back.isEmpty }
    public var canGoForward: Bool { !forward.isEmpty }

    /// Opens `entry` as a new step. Returns false (and changes nothing) when it is already the current place.
    @discardableResult
    public mutating func push(_ entry: Entry) -> Bool {
        guard entry != current else { return false }
        back.append(current)
        if back.count > Self.limit {
            back.removeFirst(back.count - Self.limit)
        }
        forward.removeAll()
        current = entry
        return true
    }

    /// Goes back one step; returns the entry now current, or nil at the start.
    @discardableResult
    public mutating func goBack() -> Entry? {
        guard let previous = back.popLast() else { return nil }
        forward.append(current)
        current = previous
        return previous
    }

    @discardableResult
    public mutating func goForward() -> Entry? {
        guard let next = forward.popLast() else { return nil }
        back.append(current)
        current = next
        return next
    }

    /// Replaces the current entry without a history step (a place that only learned more about itself).
    public mutating func replaceCurrent(_ entry: Entry) {
        current = entry
    }
}

extension NavigationHistory: Sendable where Entry: Sendable {}

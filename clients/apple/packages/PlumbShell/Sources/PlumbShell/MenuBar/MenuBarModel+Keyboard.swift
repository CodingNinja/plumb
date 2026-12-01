import Foundation

/// Keyboard navigation of the panel: up and down move through the top items, then the repositories; Return opens
/// the selected item in the window, or that repository's Today; the right arrow opens a repository's top item. The
/// panel view only forwards key presses.
extension MenuBarModel {
    /// The rows a key can land on (a row that lost access has no action).
    var selectableRows: [MenuBarRepoRow] {
        rows.filter { !$0.lostAccess }
    }

    /// One stop of the arrow keys.
    private enum Stop: Equatable {
        case item(String)
        case repo(String)
    }

    private var stops: [Stop] {
        briefing.items.filter { !$0.isResolved }.map { Stop.item($0.id) } + selectableRows.map { Stop.repo($0.id) }
    }

    private var currentStop: Stop? {
        if let id = selectedItemID { return .item(id) }
        if let id = selectedRowID { return .repo(id) }
        return nil
    }

    private func select(_ stop: Stop?) {
        switch stop {
        case let .item(id): selectedItemID = id; selectedRowID = nil
        case let .repo(id): selectedRowID = id; selectedItemID = nil
        case nil: selectedItemID = nil; selectedRowID = nil
        }
    }

    /// Moves the selection by `delta` stops, stopping at the ends; the first move selects the first or last stop.
    public func moveSelection(_ delta: Int) {
        let all = stops
        guard !all.isEmpty else {
            select(nil)
            return
        }
        guard let current = currentStop.flatMap({ all.firstIndex(of: $0) }) else {
            select(delta >= 0 ? all.first : all.last)
            return
        }
        select(all[min(max(current + delta, 0), all.count - 1)])
    }

    /// Return: the selected item opens in the window, or the selected repository's Today. Returns true when
    /// something opened.
    @discardableResult
    public func openSelected(using opening: MenuBarOpening) -> Bool {
        if let id = selectedItemID, let item = briefing.items.first(where: { $0.id == id }) {
            opening(.item(repoID: item.repoID, itemID: item.itemID))
            return true
        }
        guard let id = selectedRowID, selectableRows.contains(where: { $0.id == id }) else { return false }
        opening(.today(.repo(id: id)))
        return true
    }

    /// The right arrow or the row's ›: the selected repository's top item. Returns true when something opened.
    @discardableResult
    public func openTopItem(of id: String, using opening: MenuBarOpening) -> Bool {
        guard let row = selectableRows.first(where: { $0.id == id }), let item = row.topItem else { return false }
        opening(.item(repoID: id, itemID: item.itemID))
        return true
    }

    @discardableResult
    public func openSelectedTopItem(using opening: MenuBarOpening) -> Bool {
        guard let id = selectedRowID else { return false }
        return openTopItem(of: id, using: opening)
    }
}

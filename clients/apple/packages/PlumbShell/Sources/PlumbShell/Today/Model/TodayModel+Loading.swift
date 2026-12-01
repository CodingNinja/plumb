import Foundation
import PlumbClient

extension TodayModel {

    // MARK: Loading

    func run() async {
        await loadAll()
        do {
            for try await update in backend.subscribe(.today(repoID: repoID)) {
                await handle(update)
            }
        } catch is CancellationError {
            return
        } catch {
            if summary == nil {
                phase = .failed(ShellError(client: error))
            }
        }
    }

    /// today.get plus every NEEDS YOU page; replaces what is shown.
    func loadAll() async {
        do {
            let fresh = try await backend.todayGet(TodayGetParams(repoID: repoID))
            let items = try await fetchAll(.needsYou)
            summary = fresh
            loadedMeta = fresh.meta
            replaceQueue(items)
            await reloadExpanded()
            phase = .ready
        } catch is CancellationError {
            return
        } catch {
            phase = .failed(ShellError(client: error))
        }
    }

    func handle(_ update: ShellTopicUpdate) async {
        switch update {
        case let .snapshot(snapshot):
            guard case let .today(fresh) = snapshot else { return }
            awaitingSnapshot = false
            isStale = false
            if phase == .ready, fresh.meta == loadedMeta {
                summary = fresh
                // A snapshot can carry the "checks finished" flag too: release what was held, don't wait for the limit.
                await flushHeldIfSettled()
                return
            }
            do {
                let items = try await fetchAll(.needsYou)
                summary = fresh
                loadedMeta = fresh.meta
                replaceQueue(items)
                await reloadExpanded()
                phase = .ready
            } catch is CancellationError {
                return
            } catch {
                summary = fresh
                phase = .failed(ShellError(client: error))
            }
        case let .event(data):
            if awaitingSnapshot {
                return
            }
            if buffered != nil {
                buffered?.append(data)
            } else if shouldHold(data) {
                hold(data)
            } else {
                await apply(data)
            }
        case .reset:
            awaitingSnapshot = true
            isStale = true
        }
    }

    /// Replaces the queue with a fresh list and drops everything staged on the old one.
    func replaceQueue(_ items: [TodayItem]) {
        if needsYou != items { needsYou = items }
        decided = []
        rankBriefing()
        staged = []
        for timer in timers.values {
            timer.cancel()
        }
        timers = [:]
        resolving = []
        remembered = [:]
        ownJudgedCount = 0
        ownJudgedIDs = []
    }

    func params(_ section: TodaySection, cursor: String?) -> TodayListParams {
        TodayListParams(
            repoID: repoID,
            section: section,
            chips: selectedChips.isEmpty ? nil : selectedChips,
            cursor: cursor,
            limit: Self.pageLimit
        )
    }

    /// Every page of one section, following `next_cursor` to the end.
    func fetchAll(_ section: TodaySection) async throws -> [TodayItem] {
        var items: [TodayItem] = []
        var cursor: String?
        var seen: Set<String> = []
        while true {
            let page = try await backend.todayList(params(section, cursor: cursor))
            items += page.items
            guard let next = page.nextCursor else { return items }
            guard seen.insert(next).inserted else {
                throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
            }
            cursor = next
        }
    }

    // MARK: LATER and RESOLVED

    public func expandLater() async {
        later.isExpanded = true
        await loadFirstPage(.later)
    }

    public func collapseLater() {
        later.isExpanded = false
    }

    public func expandResolved() async {
        resolved.isExpanded = true
        await loadFirstPage(.resolved)
    }

    public func collapseResolved() {
        resolved.isExpanded = false
    }

    /// The next page of an expanded section (the daemon may hold hundreds of held items).
    public func loadMore(_ section: TodaySection) async {
        guard section == .later || section == .resolved, let cursor = page(section).nextCursor, !page(section).isLoading else { return }
        await load(section, cursor: cursor)
    }

    func page(_ section: TodaySection) -> TodaySectionPage {
        section == .later ? later : resolved
    }

    func setPage(_ section: TodaySection, _ body: (inout TodaySectionPage) -> Void) {
        if section == .later {
            body(&later)
        } else {
            body(&resolved)
        }
    }

    private func loadFirstPage(_ section: TodaySection) async {
        let current = page(section)
        guard !current.isLoading, !current.isLoaded || current.isStale else { return }
        await load(section, cursor: nil)
    }

    func load(_ section: TodaySection, cursor: String?) async {
        setPage(section) { $0.isLoading = true }
        do {
            let result = try await backend.todayList(params(section, cursor: cursor))
            setPage(section) { page in
                page.items = cursor == nil ? result.items : page.items + result.items
                page.nextCursor = result.nextCursor
                page.isLoaded = true
                page.isStale = false
            }
        } catch {
            if !(error is CancellationError) {
                phase = .failed(ShellError(client: error))
            }
        }
        setPage(section) { $0.isLoading = false }
    }

    /// After a snapshot or a count change behind the items: expanded sections load again, collapsed ones forget.
    func reloadExpanded() async {
        for section in [TodaySection.later, .resolved] {
            let expanded = page(section).isExpanded
            setPage(section) { $0 = TodaySectionPage(isExpanded: expanded) }
            if expanded {
                await load(section, cursor: nil)
            }
        }
    }

    // MARK: Chips

    /// Selects or deselects a chip and refetches the sections with the chips applied (`today.list` `chips`).
    public func toggleChip(_ chip: TodayChip) async {
        if let index = selectedChips.firstIndex(of: chip) {
            selectedChips.remove(at: index)
        } else {
            selectedChips.append(chip)
        }
        buffered = []
        do {
            let items = try await fetchAll(.needsYou)
            replaceQueue(items)
            await reloadExpanded()
        } catch is CancellationError {
            buffered = nil
            return
        } catch {
            phase = .failed(ShellError(client: error))
        }
        while let data = buffered?.first {
            buffered?.removeFirst()
            await apply(data)
        }
        buffered = nil
    }

    // MARK: Focus and staging

    /// The view tells the model which card has keyboard focus; staged arrivals join once they would no longer
    /// move it.
    public func setFocus(_ itemID: String?) {
        focusedItemID = itemID
        flushStaged()
    }

    /// Appends every staged item that now fits below the focused card.
    public func flushStaged() {
        var waiting: [TodayItem] = []
        for item in staged {
            if !append(item) {
                waiting.append(item)
            }
        }
        staged = waiting
    }

    /// Appends `item` to the end of the queue (its section or group) unless that would move the focused card.
    @discardableResult
    func append(_ item: TodayItem) -> Bool {
        if let focused = focusedItemID {
            let before = TodayRow.build(from: needsYou).map(\.id)
            let after = TodayRow.build(from: needsYou + [item]).map(\.id)
            if let was = before.firstIndex(of: focused), after.firstIndex(of: focused) != was {
                return false
            }
        }
        needsYou.append(item)
        return true
    }

    /// The view calls this when an item's strike-through and fade are done.
    public func finishResolving(_ itemID: String) {
        guard resolving.remove(itemID) != nil else { return }
        timers.removeValue(forKey: itemID)?.cancel()
        needsYou.removeAll { $0.itemID == itemID }
    }
}

import Foundation
import PlumbClient

extension TodayModel {
    /// Applies one delta of the `today` topic. Background work never reflows the list under the pointer: arrivals
    /// join the end of their section or group (or wait in `staged` while that would move the focused card), updates
    /// change in place, and auto-resolved items strike through first (`resolving`) before they leave.
    func apply(_ data: EventData) async {
        switch data {
        case let .todayItemAddedV1(item): await added(item)
        case let .todayItemUpdatedV1(item): updated(item)
        case let .todayItemRemovedV1(removal): await remove(removal)
        case let .todaySummaryUpdatedV1(fresh):
            summary = fresh
            await flushHeldIfSettled()
        default:
            break
        }
    }

    private func matchesChips(_ item: TodayItem) -> Bool {
        selectedChips.isEmpty || selectedChips.contains { $0.includes(item.kind) }
    }

    /// Local count changes so the progress and the section counts move at once; the next
    /// `today.summary.updated` replaces them with the daemon's numbers.
    private func adjust(needsYou: Int64 = 0, later: Int64 = 0, resolved: Int64 = 0, automatic: Int64 = 0) {
        guard var current = summary else { return }
        current.needsYouCount = max(0, current.needsYouCount + needsYou)
        current.laterCount = max(0, current.laterCount + later)
        current.resolvedWeek.total = max(0, current.resolvedWeek.total + resolved)
        current.resolvedWeek.automatic = max(0, current.resolvedWeek.automatic + automatic)
        summary = current
    }

    private func added(_ item: TodayItem) async {
        let id = item.itemID
        if resolving.contains(id) {
            // The condition came back before the fade ended: the item stays and the auto-resolve is undone.
            resolving.remove(id)
            timers.removeValue(forKey: id)?.cancel()
            if let index = needsYou.firstIndex(where: { $0.itemID == id }), needsYou[index] != item {
                needsYou[index] = item
            }
            adjust(needsYou: 1, resolved: -1, automatic: -1)
            return
        }
        decided.remove(id)
        if needsYou.contains(where: { $0.itemID == id }) || staged.contains(where: { $0.itemID == id }) {
            updated(item)
            return
        }
        if let index = later.items.firstIndex(where: { $0.itemID == id }) {
            later.items.remove(at: index)
            adjust(later: -1)
        }
        adjust(needsYou: 1)
        guard matchesChips(item) else { return }
        if ownJudgedIDs.remove(id) != nil { ownJudgedCount = max(0, ownJudgedCount - 1) }
        if let position = takeRemembered(id) {
            // An undo brought it back within the window: it returns to where it stood (a user action, so the
            // card the user is looking at is the one they just acted on and may move).
            needsYou.insert(item, at: min(position, needsYou.count))
        } else if !append(item) {
            staged.append(item)
        }
    }

    private func updated(_ item: TodayItem) {
        let id = item.itemID
        if let index = needsYou.firstIndex(where: { $0.itemID == id }) {
            // Only a real change reassigns the queue: it clears the cached rows and focus order.
            if needsYou[index] != item { needsYou[index] = item }
        } else if let index = staged.firstIndex(where: { $0.itemID == id }) {
            staged[index] = item
        } else if let index = later.items.firstIndex(where: { $0.itemID == id }) {
            later.items[index] = item
        } else if let index = resolved.items.firstIndex(where: { $0.itemID == id }) {
            resolved.items[index] = item
        }
    }

    private func remove(_ removal: TodayItemRemoved) async {
        let id = removal.itemID
        let automatic = removal.reason == .resolvedAuto
        if staged.contains(where: { $0.itemID == id }) {
            staged.removeAll { $0.itemID == id }
            adjust(needsYou: -1)
            return
        }
        if let index = needsYou.firstIndex(where: { $0.itemID == id }) {
            if resolving.contains(id) {
                return
            }
            remember(id, at: index)
            switch removal.reason {
            case .resolvedAuto:
                resolving.insert(id)
                scheduleTimeout(id)
                adjust(needsYou: -1, resolved: 1, automatic: 1)
            case .held:
                needsYou.remove(at: index)
                adjust(needsYou: -1, later: 1)
                later.isStale = true
                await refreshExpanded(.later)
            default:
                // judged, acknowledged, snoozed: the progress advances.
                needsYou.remove(at: index)
                adjust(needsYou: -1)
                if removal.reason == .judged || removal.reason == .acknowledged || removal.reason == .snoozed {
                    ownJudgedCount += 1
                    ownJudgedIDs.insert(id)
                }
            }
        } else if let index = later.items.firstIndex(where: { $0.itemID == id }) {
            later.items.remove(at: index)
            adjust(later: -1, resolved: automatic ? 1 : 0, automatic: automatic ? 1 : 0)
        }
        if automatic {
            resolved.isStale = true
            await refreshExpanded(.resolved)
        }
    }

    private func refreshExpanded(_ section: TodaySection) async {
        if page(section).isExpanded {
            await load(section, cursor: nil)
        }
    }

    /// A removed item's position is kept only for a short window, so only an undo can use it.
    private func remember(_ id: String, at index: Int) {
        remembered[id] = (index, clock.now())
    }

    /// The remembered position for `id`, if it is still inside the window; expired entries are dropped.
    private func takeRemembered(_ id: String) -> Int? {
        let now = clock.now()
        remembered = remembered.filter { now.timeIntervalSince($0.value.at) <= TodayModel.rememberedWindow }
        return remembered.removeValue(forKey: id)?.index
    }

    private func scheduleTimeout(_ id: String) {
        timers[id]?.cancel()
        timers[id] = Task { [weak self, timeoutClock] in
            do {
                try await timeoutClock.sleep(for: TodayModel.resolvingTimeout)
            } catch {
                return
            }
            self?.finishResolving(id)
        }
    }
}

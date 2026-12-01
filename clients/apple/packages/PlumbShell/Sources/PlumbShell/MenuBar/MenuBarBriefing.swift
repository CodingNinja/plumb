import Foundation
import PlumbClient

/// What the panel opens with (pp-14): Today's opening sentence, word for word, and the top of Today's handful.
/// Built once when the data changes, never in a view body (b2-44).
public struct MenuBarBriefing: Sendable {
    public enum Phase: Sendable {
        /// Today has not answered yet, or is checking: the sentence says so and never says "nothing needs a look".
        case checking
        /// Today could not be read: the sentence says so and the panel offers Try Again.
        case failed
        case ready
    }

    /// One row: one item, or a stack of like items that one decision settles.
    public struct Item: Identifiable, Hashable, Sendable {
        /// The Today entry id: the item id, or `stack:<key>`.
        public let id: String
        public let repoID: String
        /// The item the row opens (the first of a stack).
        public let itemID: String
        /// Every item the row stands for (a stack has several).
        public let itemIDs: [String]
        public let title: String
        /// Where: the document, or the repository.
        public let place: String
        /// "Open <title>. <place>." for VoiceOver.
        public let label: String
        /// True once nothing on the row needs a look any more: it stays where it was, dimmed, until the panel closes.
        public var isResolved = false
    }

    public let phase: Phase
    /// Today's opening sentence ("Good morning. Three things in your repositories are worth your judgment today.").
    public let opening: LocalizedStringResource
    /// A caution under the list: "from the last check", or "some checks didn't run".
    public let note: LocalizedStringResource?
    public let items: [Item]
    /// "2 more in Today" when the handful is longer than the panel shows.
    public let moreLine: LocalizedStringResource?
    /// "2 new. Open Today to see them." Items that arrived since the panel opened are counted, never inserted.
    public var newLine: LocalizedStringResource?
    /// Repositories Plumb cannot open. They count as needing a look: the sentence names them, never "nothing".
    public var lostNames: [String] = []

    /// The panel shows this many of Today's handful; the rest are one click away in Today.
    static let shown = 5

    /// Before anything arrived: the same words Today uses while it checks.
    static func checking(now: Date = Date()) -> MenuBarBriefing {
        let place = String(localized: ShellText.briefing("briefing.place.all"))
        return MenuBarBriefing(
            phase: .checking, opening: ShellText.briefing("briefing.opening.checking \(place)"),
            note: nil, items: [], moreLine: nil
        )
    }

    /// The briefing from Today's summary and the queue. The ranking, the handful and the sentence are Today's own
    /// (`BriefingRanker`, `BriefingData.opening`), so the menu bar and Today never disagree.
    static func build(
        today: TodaySummary?, queue: [TodayItem], state: MenuBarModel.QueueState,
        now: Date, locale: Locale, timeZone: TimeZone = .current, lostNames: [String] = []
    ) -> MenuBarBriefing {
        let place = String(localized: ShellText.briefing("briefing.place.all"))
        if state == .failed {
            return MenuBarBriefing(
                phase: .failed, opening: ShellText.menuBar("menubar.sentence.failed"),
                note: nil, items: [], moreLine: nil
            )
        }
        guard let today, state == .ready else { return checking(now: now) }

        let byID = Dictionary(queue.map { ($0.itemID, $0) }, uniquingKeysWith: { first, _ in first })
        let entries = BriefingRanker.rank(queue).prefix(BriefingRanker.handfulLimit)
        let rows: [Item] = entries.prefix(shown).compactMap { entry in
            let items = entry.itemIDs.compactMap { byID[$0] }
            return items.isEmpty ? nil : Self.item(entry: entry, items: items)
        }
        let more = entries.count - rows.count
        let moreLine: LocalizedStringResource? = more > 0 ? ShellText.menuBar("menubar.more \(more)") : nil

        if today.settling ?? false {
            return MenuBarBriefing(
                phase: .checking, opening: ShellText.briefing("briefing.opening.checking \(place)"),
                note: ShellText.briefing("briefing.checking.note"), items: rows, moreLine: moreLine
            )
        }

        let incomplete = today.checksIncomplete ?? []
        let incompletePlace = incomplete.first.map { first in
            incomplete.count > 1 ? "\(first.repoName) · \(first.snapshot)" : first.snapshot
        }
        let opening: LocalizedStringResource
        let lostSentence: LocalizedStringResource? = lostNames.isEmpty ? nil
            : lostNames.count == 1 ? ShellText.menuBar("menubar.sentence.lost \(lostNames[0])")
            : ShellText.menuBar("menubar.sentence.lost_many \(lostNames.count)")
        if entries.isEmpty, let lostSentence {
            // A repository Plumb cannot open needs a look: never say nothing does.
            opening = lostSentence
        } else if entries.isEmpty, let incompletePlace {
            // The queue may be missing items: never say nothing needs a look.
            opening = ShellText.today("today.headline.checks_incomplete \(incompletePlace)")
        } else {
            opening = BriefingData.opening(count: entries.count, place: place, now: now, locale: locale, timeZone: timeZone)
        }
        var note = incompletePlace.map { ShellText.today("today.checks.incomplete \($0)") }
        if note == nil, !entries.isEmpty { note = lostSentence }
        var result = MenuBarBriefing(phase: .ready, opening: opening, note: note, items: rows, moreLine: moreLine)
        result.lostNames = lostNames
        return result
    }

    /// The order of an open panel (design: no re-ranking under the pointer). The rows, sentence and "more" line stay as
    /// they were when the panel's read finished; a row nothing is left of is dimmed in place; new items are counted.
    func frozen(by live: MenuBarBriefing, queue: [TodayItem], known: Set<String>) -> MenuBarBriefing {
        let present = Set(queue.map(\.itemID))
        let rows = items.map { row -> Item in
            var row = row
            row.isResolved = !row.itemIDs.contains(where: present.contains)
            return row
        }
        let new = queue.reduce(0) { $0 + (known.contains($1.itemID) ? 0 : 1) }
        var result = MenuBarBriefing(phase: phase, opening: opening, note: live.note, items: rows, moreLine: moreLine)
        result.lostNames = lostNames
        result.newLine = new > 0 ? ShellText.menuBar("menubar.new \(new)") : nil
        return result
    }

    private static func item(entry: BriefingEntry, items: [TodayItem]) -> Item {
        let first = items[0]
        let isStack = entry.stackKey != nil && items.count >= BriefingRanker.minimumStack
        let title: String
        let place: String
        if isStack {
            title = entry.kind == .newDocument
                ? String(localized: ShellText.menuBar("menubar.item.new_documents \(items.count)"))
                : first.title
            place = entry.kind == .newDocument
                ? first.repoName
                : String(localized: ShellText.menuBar("menubar.item.in_documents \(items.count)"))
        } else {
            title = first.title
            place = first.subjectText ?? first.subject?.path ?? first.repoName
        }
        return Item(
            id: entry.id, repoID: first.repoID, itemID: first.itemID, itemIDs: items.map(\.itemID), title: title, place: place,
            label: String(localized: ShellText.menuBar("menubar.item.label \(title) \(place)"))
        )
    }
}

// MARK: Model

extension MenuBarModel {
    /// Where the queue read stands.
    enum QueueState: Sendable {
        case loading, ready, failed
    }

    /// Rebuilds the sentence and rows. Called when Today's data changes and when the panel opens (the greeting
    /// follows the clock), never from a view body.
    func rebuildBriefing() {
        let lost = repos.filter { $0.health == .lostAccess }.map(\.name)
        let live = MenuBarBriefing.build(
            today: today, queue: queue, state: queueState, now: clock.now(), locale: locale, lostNames: lost
        )
        if live.phase != .ready || (frozenBriefing != nil && frozenBriefing?.lostNames != lost) {
            // Also when a repository was lost or reconnected while the panel was open: the sentence must not go stale.
            // Checking or failed: show it as it is; the order is fixed again when the checks finish.
            frozenBriefing = nil
            briefing = live
        } else if awaitingFreshRead {
            // What the last opening left, until this opening's own read arrives.
            briefing = live
        } else if let frozenBriefing {
            briefing = frozenBriefing.frozen(by: live, queue: queue, known: frozenKnown)
        } else {
            frozenBriefing = live
            frozenKnown = Set(queue.map(\.itemID))
            briefing = live
        }
        if let id = selectedItemID, !briefing.items.contains(where: { $0.id == id && !$0.isResolved }) { selectedItemID = nil }
    }

    /// Reads the needs-a-look queue of every repository (one page, the daemon's order) and rebuilds. A newer call
    /// replaces an older one.
    func refreshQueue() {
        queueTask?.cancel()
        queueTask = Task { [weak self] in
            guard let self else { return }
            do {
                let page = try await backend.todayList(
                    TodayListParams(repoID: nil, section: .needsYou, limit: Self.queueLimit)
                )
                guard !Task.isCancelled else { return }
                queue = page.items
                queueState = .ready
                if awaitingFreshRead {
                    // This opening's own read: its order is the one the panel keeps while it stays open.
                    awaitingFreshRead = false
                    frozenBriefing = nil
                }
            } catch is CancellationError {
                return
            } catch {
                guard !Task.isCancelled else { return }
                // A read that failed after one that worked keeps what was shown; the first failure says so.
                if queueState != .ready { queueState = .failed }
            }
            rebuildBriefing()
        }
    }

    /// Try Again on a failed read.
    public func retryBriefing() {
        queueState = .loading
        rebuildBriefing()
        refreshQueue()
    }

    /// Applies one Today item event to the queue the way Today's own model does: an added item joins, an updated one
    /// changes only if it is already there, a removed one leaves.
    func applyQueueEvent(_ data: EventData) {
        guard queueState == .ready else { return }
        switch data {
        case let .todayItemAddedV1(item):
            if let index = queue.firstIndex(where: { $0.itemID == item.itemID }) { queue[index] = item } else { queue.append(item) }
        case let .todayItemUpdatedV1(item):
            if let index = queue.firstIndex(where: { $0.itemID == item.itemID }) { queue[index] = item }
        case let .todayItemRemovedV1(removal):
            queue.removeAll { $0.itemID == removal.itemID }
        default:
            return
        }
        rebuildBriefing()
    }
}

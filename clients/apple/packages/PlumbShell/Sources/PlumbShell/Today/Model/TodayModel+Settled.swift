import Foundation
import PlumbClient

/// The client half of design/plans/settled-updates.md: finding changes are held while a snapshot's checks run and apply
/// as one diff when `findings.settled` says they were published together. The list is not re-sorted per change, and
/// Today says "Checking…" meanwhile (b2-39).
extension TodayModel {
    /// How long held changes wait for a settle that never comes, so a lost event cannot freeze Today.
    static let holdLimit: Duration = .seconds(15)

    /// True while a shown snapshot is being checked: the summary says so, or the settled topic lists one.
    public var isSettling: Bool {
        (summary?.settling ?? false) || !settlingSnapshots.isEmpty
    }

    func runSettled() async {
        do {
            for try await update in backend.subscribe(.findingsSettled(repoID: repoID)) {
                await handleSettled(update)
            }
        } catch {
            // Without the topic the summary's `settling` flag still holds and releases changes.
        }
    }

    func handleSettled(_ update: ShellTopicUpdate) async {
        switch update {
        case let .snapshot(.findingsSettled(snapshot)):
            settledKnown = true
            settlingSnapshots = snapshot.settling
            await flushHeldIfSettled()
        case let .event(.findingsSettledV1(settled)):
            settlingSnapshots.removeAll { $0.repoID == settled.repoID && $0.snapshot == settled.snapshot }
            await flushHeldIfSettled()
        default:
            break
        }
    }

    /// Finding changes the indexer makes while it checks are held; what the person does (judged, snoozed) is not.
    func shouldHold(_ data: EventData) -> Bool {
        guard isSettling else { return false }
        switch data {
        case let .todayItemAddedV1(item), let .todayItemUpdatedV1(item): return item.kind == .finding
        case let .todayItemRemovedV1(removal): return removal.reason == .resolvedAuto || removal.reason == .held
        default: return false
        }
    }

    func hold(_ data: EventData) {
        heldEvents.append(data)
        guard holdTimer == nil else { return }
        holdTimer = Task { [weak self, timeoutClock] in
            do {
                try await timeoutClock.sleep(for: TodayModel.holdLimit)
            } catch {
                return
            }
            await self?.flushHeld()
        }
    }

    func flushHeldIfSettled() async {
        guard !isSettling else { return }
        await flushHeld()
    }

    /// Merges the held events off the main thread, then applies them in one pass: one publish, in place (arrivals
    /// wait in the "N new" row, auto-resolved items fade where they stand).
    func flushHeld() async {
        holdTimer?.cancel()
        holdTimer = nil
        let events = heldEvents
        heldEvents = []
        guard !events.isEmpty else { return }
        let merged = await Task.detached(priority: .userInitiated) { SettledDiff.coalesce(events) }.value
        if buffered != nil {
            buffered?.append(contentsOf: merged)
            return
        }
        buffered = []
        for event in merged {
            await apply(event)
        }
        while let next = buffered?.first {
            buffered?.removeFirst()
            await apply(next)
        }
        buffered = nil
        if !briefingTouched { rankBriefing() }
    }
}

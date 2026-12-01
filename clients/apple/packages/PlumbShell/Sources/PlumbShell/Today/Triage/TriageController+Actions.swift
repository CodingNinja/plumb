import Foundation
import PlumbClient

extension TriageController {

    // MARK: Availability

    /// The actions the focused card (or every item of the batch) allows, in the card's order: the Judge menu's
    /// items, the accessibility actions under VoiceOver, and the buttons.
    public var availableActions: [TodayAction] {
        guard !hasOpenPrompt else { return [] }
        return actions(for: targets)
    }

    /// The actions one card allows (for its buttons and accessibility actions when it is not focused).
    public func actions(for item: TodayItem) -> [TodayAction] {
        actions(for: [item])
    }

    func actions(for items: [TodayItem]) -> [TodayAction] {
        guard let first = items.first else { return [] }
        return first.quickActions.filter { action in items.allSatisfy { isAvailable(action, on: $0, batch: items.count > 1) } }
    }

    func isAvailable(_ action: TodayAction) -> Bool {
        availableActions.contains(action)
    }

    /// Only actions the daemon listed in `quick_actions`, and only when they can be carried out here.
    func isAvailable(_ action: TodayAction, on item: TodayItem, batch: Bool) -> Bool {
        guard item.quickActions.contains(action) else { return false }
        switch action {
        case .confirm, .historical, .intentional, .dismiss, .suspected:
            return item.findingID != nil
        case .verifiedCorrect:
            // A doc-level item (no finding) opens the reader's Verify: one item at a time, and only with a reader.
            return item.findingID != nil || (!batch && documentOpening != nil && item.subject != nil)
        case .fixPrompt:
            guard !batch, let findingID = item.findingID else { return false }
            return details[findingID].map { !$0.fixPrompt.isEmpty } ?? true
        case .keep, .markWorkingNotes, .archiveCandidate, .markDocHistorical:
            return item.subject != nil
        case .markSupersededBy:
            return !batch && !supersedeCandidates(for: item).isEmpty
        case .findingOnly, .markSessionReviewed, .done, .snooze:
            return true
        default:
            return false
        }
    }

    // MARK: TriageTarget

    /// Performs `action` on the focused card or batch (keys, buttons and the Judge menu all end here). E with the
    /// item extent opens the reason field; "Mark superseded by…" opens the successor picker; ⌥E and ⇧⌥E judge at
    /// once.
    public func perform(_ action: TodayAction, extent: JudgmentExtent) {
        guard !hasOpenPrompt else { return }
        let items = targets
        guard !items.isEmpty, actions(for: items).contains(action) else { return }
        switch action {
        case .intentional where extent == .item:
            reasonPrompt = ReasonPrompt(itemIDs: items.map(\.itemID), extent: extent)
        case .markSupersededBy:
            supersedePicker = items.first.map { SupersedePicker(itemID: $0.itemID, candidates: supersedeCandidates(for: $0)) }
        case .fixPrompt:
            let item = items[0]
            enqueue { await self.copyFixPrompt(item) }
        case .verifiedCorrect where items[0].findingID == nil:
            if let request = openRequest(for: items[0], intent: .verify), let documentOpening {
                documentOpening(request)
            }
        default:
            submit(action, items: items, extent: extent, reason: nil)
        }
    }

    /// Judges `items` with one action: focus advances now, the writes follow in key order.
    func submit(_ action: TodayAction, items: [TodayItem], extent: JudgmentExtent, reason: String?) {
        let ids = items.map(\.itemID)
        judged.formUnion(ids)
        let returnTo = focusedItemID
        selection = []
        anchorID = nil
        setFocus(focusAfter(ids))
        let ops = ops(for: action, items: items, extent: extent, reason: reason)
        enqueue {
            let applied = await self.send(ops, returnFocusTo: returnTo)
            self.judged.subtract(ids)
            if !applied {
                // The answer was not saved: the cards come back where they were, at once, and the notice offers Try Again.
                self.model.cancelDecision(ids)
                if case .failed = self.notice {
                    self.notice = .couldNotSave
                    self.failedJudgment = FailedJudgment(action: action, itemIDs: ids, extent: extent, reason: reason)
                }
            }
            if applied, action == .historical {
                self.offerDocHistorical(items)
            }
        }
    }

    /// Try Again on "Couldn't save your answer": sends the same decision to the same items again, hiding them at once
    /// as the first try did. Items that left the queue meanwhile are skipped.
    public func retryFailedJudgment() {
        guard let failed = failedJudgment else { return }
        failedJudgment = nil
        notice = nil
        let items = failed.itemIDs.compactMap { model.needsYouItem($0) }
        guard !items.isEmpty else { return }
        if let entry = model.liveEntries.first(where: { $0.items.contains { failed.itemIDs.contains($0.itemID) } }) {
            model.beginDecision(entryID: entry.id, itemIDs: items.map(\.itemID))
        }
        submit(failed.action, items: items, extent: failed.extent, reason: failed.reason)
    }

    /// The E reason field or the successor picker is open: other actions wait until it closes.
    var hasOpenPrompt: Bool {
        reasonPrompt != nil || supersedePicker != nil
    }

    // MARK: E reason

    /// ↩ in the reason field: judges with the reason (none when the field is empty).
    public func saveReason() {
        guard let prompt = reasonPrompt else { return }
        guard prompt.isWithinLimit else {
            notice = .reasonTooLong
            return
        }
        reasonPrompt = nil
        let items = prompt.itemIDs.compactMap(item).filter { !judged.contains($0.itemID) }
        guard !items.isEmpty else { return }
        let reason = prompt.reason.trimmingCharacters(in: .whitespacesAndNewlines)
        submit(.intentional, items: items, extent: prompt.extent, reason: reason.isEmpty ? nil : reason)
    }

    /// Escape in the reason field: nothing is judged.
    public func cancelReason() {
        reasonPrompt = nil
    }

    // MARK: Mark the doc Historical

    func offerDocHistorical(_ items: [TodayItem]) {
        let docs = Dictionary(items.compactMap { item in item.subject.map { ($0.docUID, (item.repoID, $0)) } }, uniquingKeysWith: { first, _ in first })
        guard docs.count == 1, let entry = docs.values.first, entry.1.authority != .historical else { return }
        docHistoricalOffer = DocHistoricalOffer(repoID: entry.0, doc: entry.1)
    }

    /// [Mark the doc Historical]: `documents.annotate mark_authority historical` on the document.
    public func acceptDocHistorical() {
        guard let offer = docHistoricalOffer else { return }
        docHistoricalOffer = nil
        let params = DocumentsAnnotateParams(
            docUID: offer.doc.docUID, action: .markAuthority, authority: .historical, meta: writeMeta.newWrite(repoID: offer.repoID)
        )
        enqueue { _ = await self.send([(.annotate(params), [])], returnFocusTo: nil) }
    }

    public func declineDocHistorical() {
        docHistoricalOffer = nil
    }

    // MARK: Mark superseded by…

    /// The documents an item names (peeks, evidence document chips), without the document being marked.
    public func supersedeCandidates(for item: TodayItem) -> [SupersedeCandidate] {
        let subject = item.subject?.docUID
        let lines = (item.strongestEvidence.map { [$0] } ?? []) + item.evidence
        let fromPeeks = item.peeks.compactMap { peek in peek.docUID.map { SupersedeCandidate(docUID: $0, label: peek.path ?? peek.label) } }
        let fromChips = lines.flatMap(\.evidence).compactMap { chip in
            chip.docUID.map { SupersedeCandidate(docUID: $0, label: chip.path ?? chip.label) }
        }
        var seen: Set<String> = subject.map { [$0] } ?? []
        return (fromPeeks + fromChips).filter { seen.insert($0.docUID).inserted }
    }

    /// The picker's choice: `documents.annotate mark_superseded_by`.
    public func chooseSuccessor(_ candidate: SupersedeCandidate) {
        guard let picker = supersedePicker else { return }
        supersedePicker = nil
        guard let item = item(picker.itemID), !judged.contains(item.itemID), let subject = item.subject else { return }
        let params = DocumentsAnnotateParams(
            docUID: subject.docUID, action: .markSupersededBy, supersededBy: candidate.docUID, itemID: item.itemID,
            meta: writeMeta.newWrite(repoID: item.repoID)
        )
        judged.insert(item.itemID)
        let returnTo = focusedItemID
        setFocus(focusAfter([item.itemID]))
        enqueue {
            _ = await self.send([(.annotate(params), [item.itemID])], returnFocusTo: returnTo)
            self.judged.remove(item.itemID)
        }
    }

    public func cancelSupersede() {
        supersedePicker = nil
    }

    // MARK: P

    func copyFixPrompt(_ item: TodayItem) async {
        guard let detail = await loadDetail(for: item), !detail.fixPrompt.isEmpty else { return }
        pasteboard.copy(detail.fixPrompt)
        notice = .fixPromptCopied
    }

    // MARK: Ops

    /// The exact writes for one action on `items`: each with a fresh idempotency key; `expected_evidence_hash` from
    /// the finding detail the card loaded, when it did.
    func ops(for action: TodayAction, items: [TodayItem], extent: JudgmentExtent, reason: String?) -> [(TriageOp, [String])] {
        if let state = Self.judgment(for: action) {
            return items.filter { $0.findingID != nil }.groupedByRepo().flatMap { $0.chunked(Self.batchLimit) }.map { chunk in
                let ids = chunk.compactMap(\.findingID)
                let hashes = Dictionary(ids.compactMap { id in details[id].map { (id, $0.evidenceHash) } }, uniquingKeysWith: { first, _ in first })
                let params = FindingsSetStateParams(
                    findingIds: ids, state: state, reason: reason, extent: extent,
                    expectedEvidenceHash: hashes.isEmpty ? nil : hashes, meta: writeMeta.newWrite(repoID: chunk[0].repoID)
                )
                return (.setState(params), chunk.map(\.itemID))
            }
        }
        if let mode = Self.ackMode(for: action) {
            let until = mode == .snooze ? nextSnoozeEnd() : nil
            return items.groupedByRepo().flatMap { $0.chunked(Self.batchLimit) }.map { chunk in
                let params = TodayAckParams(
                    itemIds: chunk.map(\.itemID), mode: mode, until: until, meta: writeMeta.newWrite(repoID: chunk[0].repoID)
                )
                return (.ack(params), chunk.map(\.itemID))
            }
        }
        return items.compactMap { item in
            guard let subject = item.subject else { return nil }
            let meta = writeMeta.newWrite(repoID: item.repoID)
            let params: DocumentsAnnotateParams
            switch action {
            case .keep:
                params = DocumentsAnnotateParams(docUID: subject.docUID, action: .keepClassification, itemID: item.itemID, meta: meta)
            case .markWorkingNotes:
                params = DocumentsAnnotateParams(
                    docUID: subject.docUID, action: .markAuthority, authority: .workingNotes, itemID: item.itemID, meta: meta
                )
            case .markDocHistorical:
                params = DocumentsAnnotateParams(
                    docUID: subject.docUID, action: .markAuthority, authority: .historical, itemID: item.itemID, meta: meta
                )
            case .archiveCandidate:
                params = DocumentsAnnotateParams(docUID: subject.docUID, action: .archiveCandidate, itemID: item.itemID, meta: meta)
            default:
                return nil
            }
            return (.annotate(params), [item.itemID])
        }
    }

    static func judgment(for action: TodayAction) -> FindingJudgment? {
        switch action {
        case .confirm: .confirmed
        case .verifiedCorrect: .verifiedCorrect
        case .historical: .historical
        case .intentional: .intentionalException
        case .dismiss: .dismissed
        case .suspected: .suspected
        default: nil
        }
    }

    static func ackMode(for action: TodayAction) -> AckMode? {
        switch action {
        case .findingOnly, .done: .done
        case .markSessionReviewed: .sessionReviewed
        case .snooze: .snooze
        default: nil
        }
    }

    /// The next local 9:00 after now (injected clock and calendar).
    func nextSnoozeEnd() -> Date {
        let now = clock.now()
        let nine = DateComponents(hour: Self.snoozeHour, minute: 0, second: 0)
        return calendar.nextDate(after: now, matching: nine, matchingPolicy: .nextTime) ?? now
    }

    // MARK: Sending

    /// Sends `ops` in order. A conflict refetches the findings and shows "Evidence changed"; any failure stops the
    /// rest and puts focus back on the card that was focused. True when every op applied.
    func send(_ ops: [(TriageOp, [String])], returnFocusTo returnID: String?) async -> Bool {
        for (op, itemIDs) in ops {
            do {
                let result = try await write(op)
                record(TriageRecord(op: op, result: result, itemIDs: itemIDs))
            } catch {
                let failure = error as? ShellError ?? .connectionLost
                if failure.plumbCode == .conflict {
                    if case let .setState(params) = op {
                        // The fresh evidence hash goes with the next try.
                        for findingID in params.findingIds {
                            await fetchDetail(findingID)
                        }
                    }
                    notice = .evidenceChanged(itemIDs: itemIDs)
                } else {
                    notice = .failed(failure)
                }
                if let back = itemIDs.first ?? returnID, model.focusOrder.contains(back) {
                    focus(back)
                }
                return false
            }
        }
        return true
    }

    func write(_ op: TriageOp) async throws -> JudgmentResult {
        switch op {
        case let .setState(params): try await backend.findingsSetState(params)
        case let .ack(params): try await backend.todayAck(params)
        case let .annotate(params): try await backend.documentsAnnotate(params)
        }
    }

    func record(_ record: TriageRecord) {
        let time = clock.now()
        if firstJudgmentAt == nil {
            firstJudgmentAt = time
        }
        lastJudgmentAt = time
        judgedCount += record.itemIDs.count
        recordSink.yield(record)
    }
}

private extension Array where Element == TodayItem {
    /// Items grouped by repository, groups and members in display order.
    func groupedByRepo() -> [[TodayItem]] {
        var order: [String] = []
        var groups: [String: [TodayItem]] = [:]
        for item in self {
            if groups[item.repoID] == nil { order.append(item.repoID) }
            groups[item.repoID, default: []].append(item)
        }
        return order.compactMap { groups[$0] }
    }
}

private extension Array {
    /// Consecutive slices of at most `size` elements.
    func chunked(_ size: Int) -> [[Element]] {
        stride(from: 0, to: count, by: size).map { Array(self[$0 ..< Swift.min($0 + size, count)]) }
    }
}

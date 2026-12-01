import Foundation
import PlumbClient

extension FindingsModel {

    // MARK: TriageTarget

    private static let judgments: [(TodayAction, FindingJudgment)] = [
        (.confirm, .confirmed), (.verifiedCorrect, .verifiedCorrect), (.historical, .historical),
        (.intentional, .intentionalException), (.dismiss, .dismissed), (.suspected, .suspected),
    ]

    /// The actions the selection allows, in the Judge menu's order: every judgment but the state a finding is already
    /// in (as `findings.get`'s `next_states` says), and the fix for one finding (or, in Safe to archive, for the set).
    var availableActions: [TodayAction] {
        actions(for: selectedRows)
    }

    func actions(for rows: [FindingRow]) -> [TodayAction] {
        guard reasonPrompt == nil, !rows.isEmpty else { return [] }
        var result = Self.judgments.filter { _, judgment in
            rows.contains { $0.state != FindingState(rawValue: judgment.rawValue) }
        }.map(\.0)
        if rows.count == 1 || mode == .safeToArchive { result.append(.fixPrompt) }
        return result
    }

    func perform(_ action: TodayAction, extent: JudgmentExtent) {
        perform(action, extent: extent, on: selection)
    }

    /// `ids` is the selection, or the rows a context menu was opened on.
    func perform(_ action: TodayAction, extent: JudgmentExtent, on ids: Set<String>) {
        let rows = flatIDs.filter(ids.contains).compactMap { row($0) }
        guard actions(for: rows).contains(action) else { return }
        switch action {
        case .fixPrompt:
            copyFix(for: rows)
        case .intentional where extent == .item:
            reasonPrompt = ReasonPrompt(itemIDs: rows.map(\.findingID), extent: extent)
        default:
            guard let judgment = Self.judgments.first(where: { $0.0 == action })?.1 else { return }
            judge(judgment, ids: rows.map(\.findingID), extent: extent, reason: nil)
        }
    }

    /// Try Again on "Couldn't save your answer": sends the same answer for the same findings again.
    func retryFailedJudgment() {
        guard let failed = failedJudgment else { return }
        failedJudgment = nil
        dismissNotice()
        judge(failed.judgment, ids: failed.ids, extent: failed.extent, reason: failed.reason)
    }

    /// ↩ in the reason sheet.
    func saveReason() {
        guard let prompt = reasonPrompt else { return }
        guard prompt.isWithinLimit else { return }
        reasonPrompt = nil
        let reason = prompt.reason.trimmingCharacters(in: .whitespacesAndNewlines)
        judge(.intentionalException, ids: prompt.itemIDs, extent: prompt.extent, reason: reason.isEmpty ? nil : reason)
    }

    func cancelReason() {
        reasonPrompt = nil
    }

    // MARK: Judging

    /// Shows the new state at once (the row leaves a list the state no longer belongs in), then writes. The write is
    /// one undo group per daemon call; a failure reads the list again so it tells the truth.
    func judge(_ judgment: FindingJudgment, ids: [String], extent: JudgmentExtent, reason: String?) {
        let rows = ids.compactMap { row($0) }
        guard !rows.isEmpty else { return }
        let next = nextID(after: Set(ids)) ?? previousID(before: Set(ids))
        let state = FindingState(rawValue: judgment.rawValue)
        let kept = Set(feed.query.states)
        let judged = Set(ids)
        var updated = feed.rows
        updated = updated.compactMap { row in
            guard judged.contains(row.findingID) else { return row }
            var copy = row
            copy.state = state
            return kept.contains(state) ? copy : nil
        }
        let leaving = selection.isSubset(of: judged) && !kept.contains(state)
        feed.replaceRows(updated)
        if leaving { selection = next.map { [$0] } ?? [] }
        let hashes = Dictionary(ids.compactMap { id in details[id].map { (id, $0.evidenceHash) } }, uniquingKeysWith: { first, _ in first })
        let repo = repoID
        enqueue {
            for chunk in stride(from: 0, to: ids.count, by: 200).map({ Array(ids[$0 ..< min($0 + 200, ids.count)]) }) {
                let params = FindingsSetStateParams(
                    findingIds: chunk, state: judgment, reason: reason, extent: extent,
                    expectedEvidenceHash: chunk.isEmpty ? nil : hashes.filter { chunk.contains($0.key) },
                    meta: self.writeMeta.newWrite(repoID: repo)
                )
                do {
                    let result = try await self.backend.findingsSetState(params)
                    self.recordSink.yield(TriageRecord(op: .setState(params), result: result, itemIDs: chunk))
                } catch {
                    let failure = ShellError(client: error)
                    if failure.plumbCode == .conflict {
                        for id in chunk { self.details[id] = nil }
                        self.show(.evidenceChanged)
                    } else {
                        // The rows come back with the reload below; Try Again sends the answer for the ones not saved.
                        let rest = Array(ids.drop(while: { !chunk.contains($0) }))
                        self.failedJudgment = FailedFindingJudgment(judgment: judgment, ids: rest, extent: extent, reason: reason)
                        self.show(.couldNotSave)
                    }
                    self.reload()
                    return
                }
            }
            if extent != .item { self.reload() }
        }
    }

    // MARK: Fix for an AI agent

    private func copyFix(for rows: [FindingRow]) {
        if mode == .safeToArchive {
            pasteboard.copy(ArchiveText.fixPrompt(rows: rows))
            show(.archivePromptCopied(count: rows.count))
            return
        }
        guard let row = rows.first else { return }
        enqueue {
            var known = self.details[row.findingID]
            if known == nil { known = await self.fetchDetail(row.findingID) }
            guard let detail = known, !detail.fixPrompt.isEmpty else { return }
            // A prompt drafted on this Mac, when one is ready, goes first; Plumb's own exact details follow it.
            if let draft = self.ai.draft(findingID: row.findingID) {
                self.pasteboard.copy(draft.clipboardText(withDetails: detail.fixPrompt))
                self.show(.fixDraftCopied)
                return
            }
            self.pasteboard.copy(detail.fixPrompt)
            self.show(.fixCopied)
        }
    }

    // MARK: Safe to archive

    var canCopyArchiveCommands: Bool {
        mode == .safeToArchive && selectedRows.contains { $0.subject != nil }
    }

    func copyArchiveCommands() {
        copyArchiveCommands(for: selection)
    }

    func copyArchiveCommands(for ids: Set<String>) {
        let rows = flatIDs.filter(ids.contains).compactMap { row($0) }
        let paths = rows.compactMap { $0.subject?.path }
        guard !paths.isEmpty else { return }
        pasteboard.copy(ArchiveText.commands(paths: paths))
        show(.archiveCommandsCopied(count: Set(paths).count))
    }

    var canMarkDocumentsHistorical: Bool {
        selectedRows.contains { $0.subject != nil && $0.subject?.authority != .historical }
    }

    func markDocumentsHistorical() {
        markDocumentsHistorical(for: selection)
    }

    /// `documents.annotate mark_authority historical` for every document of the rows, one write (and one undo step) per
    /// document, then the list is read again: a historical document no longer raises archive findings.
    func markDocumentsHistorical(for ids: Set<String>) {
        let rows = flatIDs.filter(ids.contains).compactMap { row($0) }
        var seen = Set<String>()
        let docs = rows.compactMap(\.subject).filter { $0.authority != .historical && seen.insert($0.docUID).inserted }
        guard !docs.isEmpty else { return }
        let repo = repoID
        enqueue {
            var done = 0
            for doc in docs {
                let params = DocumentsAnnotateParams(
                    docUID: doc.docUID, action: .markAuthority, authority: .historical, meta: self.writeMeta.newWrite(repoID: repo)
                )
                do {
                    let result = try await self.backend.documentsAnnotate(params)
                    self.recordSink.yield(TriageRecord(op: .annotate(params), result: result, itemIDs: rows.filter { $0.subject?.docUID == doc.docUID }.map(\.findingID)))
                    done += 1
                } catch {
                    self.show(.failed(ShellError(client: error)))
                    break
                }
            }
            if done > 0 {
                self.show(.markedHistorical(count: done))
            }
            self.reload()
        }
    }

    // MARK: Ordering

    /// Writes run one at a time, in the order the user asked.
    func enqueue(_ body: @escaping @MainActor () async -> Void) {
        let previous = tail
        tail = Task {
            await previous?.value
            await body()
        }
    }

    /// Waits until every write started so far has finished.
    func idle() async {
        while let current = tail {
            await current.value
            if tail == current { tail = nil }
        }
    }
}

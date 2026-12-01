import Foundation
import Observation
import PlumbClient
import PlumbCore

/// ⌘Z and ⇧⌘Z for judgments (APP_DESIGN 4.5.3, 4.7, 4.8), plus the 3-second toast after a batch.
///
/// Every `JudgmentResult` the triage controller emits becomes one undo group on the window's `UndoManager`
/// (unlimited within the session: `levelsOfUndo` is set to 0). The group's target is its own `UndoEntry`, so a
/// group whose `undo_until` passed can be removed alone.
///
/// - Undo: `judgments.undo(judgment_id)` with a fresh idempotency key. The daemon restores the previous state and
///   publishes the inverse events; the Today model puts the card back where it stood.
/// - Redo: the original op's params with a fresh key; the new judgment id replaces the old one.
/// - Network calls run one at a time, in the order the user pressed the keys. The manager's stacks move at the key
///   press; the call follows. If the call fails, the group is put back and a notice says so.
///
/// A judgment without `undo_until` has no deadline (the demo daemon's unlimited session undo, decisions/m7a-14-undo-
/// window.md); if the daemon refuses it later (`not_found`, `conflict`) the group is removed with the notice. A chunked batch (more than 200 items, or
/// several repositories) arrives as one record per daemon call, so it is one undo group per call.
@MainActor
@Observable
public final class JudgmentUndoController {
    /// Whether a judgment without `undo_until` is undoable (the demo daemon's unlimited session undo). The schema says
    /// absent means "cannot be undone"; set this to false once a real daemon sends deadlines, and such judgments get no
    /// undo group. See decisions/m7a-14-undo-window.md.
    public static let absentUndoUntilIsUndoable = true

    /// The batch toast; nil when none is showing.
    public internal(set) var toast: UndoToast?
    /// The last "can no longer be undone" or failure line.
    public internal(set) var notice: UndoNotice?
    /// Called after an undo or redo write has finished (or failed), so a screen that lists the judged things can read
    /// them again (the Findings screens, b2-26).
    @ObservationIgnored public var didSettle: (@MainActor () -> Void)?

    @ObservationIgnored let backend: any ShellBackend
    @ObservationIgnored let clock: any PlumbClock
    @ObservationIgnored let timerClock: any Clock<Duration>
    @ObservationIgnored let writeMeta: WriteMetaFactory
    @ObservationIgnored let undoManager: UndoManager
    @ObservationIgnored var entries: [ObjectIdentifier: UndoEntry] = [:]
    @ObservationIgnored var consumer: Task<Void, Never>?
    @ObservationIgnored var toastTimer: Task<Void, Never>?
    @ObservationIgnored var tail: Task<Void, Never>?

    /// `records` is `TriageController.records` (one consumer); `undoManager` is the window's (the view passes the
    /// environment's); `timerClock` times undo expiry and the toast (tests pass a manual clock).
    public init(
        records: AsyncStream<TriageRecord>,
        backend: any ShellBackend,
        clock: any PlumbClock,
        undoManager: UndoManager,
        writeMeta: WriteMetaFactory = WriteMetaFactory(),
        timerClock: any Clock<Duration> = ContinuousClock()
    ) {
        self.backend = backend
        self.clock = clock
        self.undoManager = undoManager
        self.writeMeta = writeMeta
        self.timerClock = timerClock
        undoManager.levelsOfUndo = 0
        consumer = Task { [weak self] in
            for await record in records {
                guard let self else { return }
                self.register(record)
            }
        }
    }

    public convenience init(triage: TriageController, environment: ShellEnvironment, undoManager: UndoManager) {
        self.init(
            records: triage.records,
            backend: environment.backend,
            clock: environment.clock,
            undoManager: undoManager,
            writeMeta: environment.writeMeta
        )
    }

    isolated deinit {
        consumer?.cancel()
        toastTimer?.cancel()
        for entry in entries.values {
            entry.expiry?.cancel()
        }
    }

    // MARK: Toast

    /// The toast's Undo button: the same as ⌘Z (the toast always names the newest group).
    public func undoFromToast() {
        guard toast != nil else { return }
        clearToast()
        if undoManager.canUndo {
            undoManager.undo()
        }
    }

    /// The toast went away (the view's dismiss, or any later judgment, undo or redo).
    public func clearToast() {
        toast = nil
        toastTimer?.cancel()
        toastTimer = nil
    }

    public func dismissNotice() {
        notice = nil
    }

    /// Waits until every undo or redo write started so far has finished.
    public func idle() async {
        while let current = tail {
            await current.value
            if tail == current {
                tail = nil
            }
        }
    }

    // MARK: Registering

    /// One judgment: one undo group (and the toast, for a batch).
    func register(_ record: TriageRecord) {
        clearToast()
        if let until = record.result.undoUntil {
            if until <= clock.now() { return }
        } else if !Self.absentUndoUntilIsUndoable {
            return
        }
        let entry = UndoEntry(
            op: record.op, itemIDs: record.itemIDs, judgmentID: record.result.judgmentID, undoUntil: record.result.undoUntil
        )
        entries[ObjectIdentifier(entry)] = entry
        registerAction(for: entry, grouped: true)
        scheduleExpiry(entry)
        if entry.count > 1 {
            showToast(UndoToast(verb: entry.verb, itemCount: entry.count))
        }
    }

    /// Puts `entry`'s next step on the manager: the opposite stack while undoing or redoing, the undo stack
    /// otherwise. The handler fires when the user presses ⌘Z or ⇧⌘Z.
    private func registerAction(for entry: UndoEntry, grouped: Bool) {
        if grouped {
            undoManager.beginUndoGrouping()
        }
        undoManager.registerUndo(withTarget: entry) { [weak self] entry in
            MainActor.assumeIsolated { self?.flipped(entry) }
        }
        undoManager.setActionName(String(localized: entry.verb.actionName(count: entry.count)))
        if grouped {
            undoManager.endUndoGrouping()
        }
    }

    /// ⌘Z or ⇧⌘Z reached `entry`: register the way back at once, then do the write in order.
    private func flipped(_ entry: UndoEntry) {
        guard entries[ObjectIdentifier(entry)] != nil else { return }
        let wantsApplied = undoManager.isRedoing
        registerAction(for: entry, grouped: false)
        clearToast()
        enqueue {
            await self.settle(entry, applied: wantsApplied)
            self.didSettle?()
        }
    }

    // MARK: Writes

    /// Makes the daemon match the state the stacks say `entry` is in.
    func settle(_ entry: UndoEntry, applied: Bool) async {
        guard entries[ObjectIdentifier(entry)] != nil, entry.isApplied != applied else { return }
        if applied {
            await reissue(entry)
        } else {
            await undo(entry)
        }
    }

    private func undo(_ entry: UndoEntry) async {
        if let until = entry.undoUntil, until <= clock.now() {
            expire(entry)
            return
        }
        do {
            _ = try await backend.judgmentsUndo(
                JudgmentsUndoParams(judgmentID: entry.judgmentID, meta: writeMeta.newWrite(repoID: entry.op.meta.repoID))
            )
            entry.isApplied = false
            entry.expiry?.cancel()
            entry.expiry = nil
        } catch {
            let failure = error as? ShellError ?? .connectionLost
            if failure.plumbCode == .notFound || failure.plumbCode == .conflict {
                // The daemon no longer holds this judgment's undo.
                expire(entry)
                return
            }
            // Nothing changed: the judgment stays applied and undoable (the redo that the press registered goes).
            undoManager.removeAllActions(withTarget: entry)
            registerAction(for: entry, grouped: true)
            notice = .failed(failure)
        }
    }

    private func reissue(_ entry: UndoEntry) async {
        do {
            let result = try await write(entry.op.replacingMeta(writeMeta.newWrite(repoID: entry.op.meta.repoID)))
            entry.judgmentID = result.judgmentID
            entry.undoUntil = result.undoUntil
            entry.isApplied = true
            scheduleExpiry(entry)
        } catch {
            // Still undone; the undo the press registered is stale.
            drop(entry)
            notice = .failed(error as? ShellError ?? .connectionLost)
        }
    }

    private func write(_ op: TriageOp) async throws -> JudgmentResult {
        switch op {
        case let .setState(params): try await backend.findingsSetState(params)
        case let .ack(params): try await backend.todayAck(params)
        case let .annotate(params): try await backend.documentsAnnotate(params)
        }
    }

    private func enqueue(_ body: @escaping @MainActor () async -> Void) {
        let previous = tail
        tail = Task {
            await previous?.value
            await body()
        }
    }

    // MARK: Expiry

    private func scheduleExpiry(_ entry: UndoEntry) {
        entry.expiry?.cancel()
        guard let until = entry.undoUntil else { return }
        let wait = Duration.seconds(max(0, until.timeIntervalSince(clock.now())))
        entry.expiry = Task { [weak self, timerClock] in
            do {
                try await timerClock.sleep(for: wait)
            } catch {
                return
            }
            guard let self, entry.isApplied else { return }
            self.expire(entry)
        }
    }

    /// `undo_until` passed: the group leaves the manager and a line says so.
    private func expire(_ entry: UndoEntry) {
        drop(entry)
        notice = .expired(entry.verb)
    }

    private func drop(_ entry: UndoEntry) {
        entry.expiry?.cancel()
        entry.expiry = nil
        entries.removeValue(forKey: ObjectIdentifier(entry))
        undoManager.removeAllActions(withTarget: entry)
    }

    private func showToast(_ value: UndoToast) {
        toast = value
        toastTimer = Task { [weak self, timerClock] in
            do {
                try await timerClock.sleep(for: UndoToast.lifetime)
            } catch {
                return
            }
            self?.clearToast()
        }
    }
}

/// One judgment on the undo stacks. The manager's target for its groups.
@MainActor
final class UndoEntry {
    let op: TriageOp
    let itemIDs: [String]
    var judgmentID: String
    var undoUntil: Date?
    /// The daemon's state: applied (undoable) or undone (redoable).
    var isApplied = true
    var expiry: Task<Void, Never>?

    init(op: TriageOp, itemIDs: [String], judgmentID: String, undoUntil: Date?) {
        self.op = op
        self.itemIDs = itemIDs
        self.judgmentID = judgmentID
        self.undoUntil = undoUntil
    }

    var verb: UndoVerb { UndoVerb(op: op) }
    var count: Int { max(1, itemIDs.count) }
}

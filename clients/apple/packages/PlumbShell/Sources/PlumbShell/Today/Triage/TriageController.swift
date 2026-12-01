import Foundation
import Observation
import PlumbClient
import PlumbCore
import PlumbRender

/// Triage of Today (APP_DESIGN 4.5.3, 4.7, 4.11.1): keyboard focus and layers, the triage keys behind the inertness
/// gate, every quick action mapped to its exact op, batch selection by kind, the E reason field, conflicts, the
/// next-card advance and the done line. It is the Judge menu's `TriageTarget` (publish it as the
/// `\.triageTarget` focused value while a card has focus) and emits every `JudgmentResult` on `records` for the undo
/// toast and ⌘Z (m7a-14).
///
/// Writes are serialized in key order. Focus moves to the next card when a key is pressed, before the answer (so a
/// fast second key never judges the same card twice); a failed or conflicting write puts focus back and changes
/// nothing. The model changes only through the topic's events (`today.item.removed.v1` and friends).
@MainActor
@Observable
public final class TriageController: TriageTarget {
    /// `findings.setState` takes at most this many ids per call.
    public static let batchLimit = 200
    /// The local hour a snooze ends (the next 9:00).
    public static let snoozeHour = 9

    public let model: TodayModel
    public let accessibility: AccessibilityState

    /// The card with keyboard focus; nil means the triage keys are inert.
    public internal(set) var focusedItemID: String?
    /// The ⇧↑ ⇧↓ batch, in display order; empty when only the focused card is the target.
    public internal(set) var selection: [String] = []
    public internal(set) var layers: [String: TriageLayer] = [:]
    /// `findings.get` answers, per finding id (cached for layer 2, P and `expected_evidence_hash`).
    public internal(set) var details: [String: FindingDetail] = [:]
    public internal(set) var notice: TriageNotice?
    /// The last decision the daemon refused or never got; Try Again on the notice sends it again.
    var failedJudgment: FailedJudgment?
    /// The E reason field; the view binds `reasonPrompt.reason`.
    public var reasonPrompt: ReasonPrompt?
    public internal(set) var docHistoricalOffer: DocHistoricalOffer?
    public internal(set) var supersedePicker: SupersedePicker?
    /// Set by the view while another text field (search, a sheet) has focus.
    public var externalTextInputActive = false
    /// Items judged in this run (a batch counts each item).
    public internal(set) var judgedCount = 0
    public internal(set) var firstJudgmentAt: Date?
    public internal(set) var lastJudgmentAt: Date?

    /// Every judgment the daemon applied, in order (one consumer: the undo stack).
    public let records: AsyncStream<TriageRecord>

    @ObservationIgnored let backend: any ShellBackend
    @ObservationIgnored let clock: any PlumbClock
    @ObservationIgnored let writeMeta: WriteMetaFactory
    @ObservationIgnored let documentOpening: DocumentOpening?
    @ObservationIgnored let editorOpening: EditorOpening?
    @ObservationIgnored let pasteboard: TriagePasteboard
    @ObservationIgnored let calendar: Calendar
    @ObservationIgnored let recordSink: AsyncStream<TriageRecord>.Continuation
    @ObservationIgnored var typeSelect = TypeSelectTracker()
    @ObservationIgnored var anchorID: String?
    @ObservationIgnored var lastFocusIndex: Int?
    /// Items with a judgment in flight: a prompt opened earlier must not judge them a second time.
    @ObservationIgnored var judged: Set<String> = []
    /// The focus order when focus last sat on a card still in the list: where the focused card was when it leaves.
    @ObservationIgnored var lastFocusOrder: [String] = []
    @ObservationIgnored var tail: Task<Void, Never>?

    public init(
        model: TodayModel,
        backend: any ShellBackend,
        clock: any PlumbClock,
        writeMeta: WriteMetaFactory = WriteMetaFactory(),
        documentOpening: DocumentOpening? = nil,
        editorOpening: EditorOpening? = nil,
        accessibility: AccessibilityState = AccessibilityState(),
        pasteboard: TriagePasteboard = .general,
        calendar: Calendar = .current
    ) {
        self.model = model
        self.backend = backend
        self.clock = clock
        self.writeMeta = writeMeta
        self.documentOpening = documentOpening
        self.editorOpening = editorOpening
        self.accessibility = accessibility
        self.pasteboard = pasteboard
        self.calendar = calendar
        (records, recordSink) = AsyncStream.makeStream(of: TriageRecord.self)
        observeFocusOrder()
    }

    public convenience init(model: TodayModel, environment: ShellEnvironment, accessibility: AccessibilityState) {
        self.init(
            model: model,
            backend: environment.backend,
            clock: environment.clock,
            writeMeta: environment.writeMeta,
            documentOpening: environment.documentOpening,
            editorOpening: environment.editorOpening,
            accessibility: accessibility
        )
    }

    isolated deinit {
        recordSink.finish()
    }

    // MARK: Gate

    public var textInputActive: Bool {
        reasonPrompt != nil || externalTextInputActive
    }

    public var gate: TriageKeyGate {
        TriageKeyGate(
            cardHasFocus: focusedItem != nil,
            listTypeSelectActive: typeSelect.isActive(at: now),
            voiceOverQuickNav: accessibility.quickNavActive,
            textInputActive: textInputActive
        )
    }

    /// Keycap hints render only on the focused card, and only while its keys would act.
    public func showsKeycaps(for itemID: String) -> Bool {
        itemID == focusedItemID && gate.isEnabled
    }

    /// The list's type-select callback fired: single keys go inert for a second.
    public func listDidTypeSelect() {
        typeSelect.noteTypeSelect(at: now)
    }

    var now: Double {
        clock.now().timeIntervalSinceReferenceDate
    }

    // MARK: Focus

    public var focusedItem: TodayItem? {
        focusedItemID.flatMap(item)
    }

    func item(_ id: String) -> TodayItem? {
        model.needsYouItem(id)
    }

    /// Focus on one card (nil: nothing focused, keys inert). Clears the batch.
    public func focus(_ itemID: String?) {
        selection = []
        anchorID = nil
        setFocus(itemID)
    }

    func setFocus(_ itemID: String?) {
        focusedItemID = itemID
        if let itemID, let index = model.focusOrder.firstIndex(of: itemID) {
            lastFocusIndex = index
            lastFocusOrder = model.focusOrder
        }
        model.setFocus(itemID)
    }

    /// Fixes focus up as soon as the model's order changes (a card left without a key), so the next card visibly
    /// takes focus before any key arrives.
    private func observeFocusOrder() {
        withObservationTracking {
            _ = model.focusOrder
        } onChange: { [weak self] in
            Task { @MainActor [weak self] in
                guard let self else { return }
                reconcileFocus()
                observeFocusOrder()
            }
        }
    }

    /// The focused card left the list without a key (auto-resolve, a judgment on another device): focus the card
    /// that took its place.
    func reconcileFocus() {
        guard let id = focusedItemID else { return }
        let order = model.focusOrder
        if let index = order.firstIndex(of: id) {
            // Cards above may have left (judged earlier, their removals arrived later): keep the position current.
            lastFocusIndex = index
            lastFocusOrder = order
            return
        }
        selection.removeAll { !order.contains($0) }
        guard !order.isEmpty else {
            setFocus(nil)
            return
        }
        setFocus(successor(of: id, in: order))
    }

    /// The first surviving card after where `id` was, else the last one before it.
    private func successor(of id: String, in order: [String]) -> String {
        if let was = lastFocusOrder.firstIndex(of: id) {
            let alive = Set(order)
            if let next = lastFocusOrder[(was + 1)...].first(where: alive.contains) {
                return next
            }
            if let previous = lastFocusOrder[..<was].last(where: alive.contains) {
                return previous
            }
        }
        return order[min(lastFocusIndex ?? 0, order.count - 1)]
    }

    func move(by step: Int) {
        let order = model.focusOrder
        guard !order.isEmpty else { return }
        let index = focusedItemID.flatMap { order.firstIndex(of: $0) }
        let next = index.map { min(max($0 + step, 0), order.count - 1) } ?? (step > 0 ? 0 : order.count - 1)
        focus(order[next])
    }

    /// ⇧↑ ⇧↓: the batch grows or shrinks across items of the anchor's kind only (items of other kinds in between
    /// are skipped, never selected).
    func extend(by step: Int) {
        guard let focused = focusedItem else { return }
        let anchor = anchorID.flatMap(item) ?? focused
        let kinds = Dictionary(model.needsYou.map { ($0.itemID, $0.kind) }, uniquingKeysWith: { first, _ in first })
        let sameKind = model.focusOrder.filter { kinds[$0] == anchor.kind }
        guard let anchorIndex = sameKind.firstIndex(of: anchor.itemID) else { return }
        let cursor = sameKind.firstIndex(of: focused.itemID) ?? anchorIndex
        let next = cursor + step
        guard sameKind.indices.contains(next) else { return }
        anchorID = anchor.itemID
        selection = Array(sameKind[min(anchorIndex, next) ... max(anchorIndex, next)])
        setFocus(sameKind[next])
    }

    /// The items a key acts on: the batch, or the focused card.
    var targets: [TodayItem] {
        let ids = selection.isEmpty ? focusedItemID.map { [$0] } ?? [] : selection
        guard ids.count > 1 else { return ids.compactMap(item) }
        let byID = Dictionary(model.needsYou.map { ($0.itemID, $0) }, uniquingKeysWith: { first, _ in first })
        return ids.compactMap { byID[$0] }
    }

    /// Where focus goes after a key acted on `ids`: the next card, or the previous one when they were the last.
    func focusAfter(_ ids: [String]) -> String? {
        let order = model.focusOrder
        let acted = Set(ids)
        guard let last = order.lastIndex(where: acted.contains) else { return focusedItemID }
        if let next = order[(last + 1)...].first(where: { !acted.contains($0) }) {
            return next
        }
        return order[..<last].last { !acted.contains($0) }
    }

    // MARK: Layers

    public func layer(of itemID: String) -> TriageLayer {
        layers[itemID] ?? .card
    }

    /// ? on the focused card: layer 2 (Why) and its `findings.get`, or back to layer 1.
    public func toggleWhy() async {
        guard let item = focusedItem else { return }
        if flipWhy(item) {
            await loadDetail(for: item)
        }
    }

    /// Flips `item` between layers 1 and 2 at once; true when layer 2 is now showing.
    func flipWhy(_ item: TodayItem) -> Bool {
        let showing = layer(of: item.itemID) == .why
        layers[item.itemID] = showing ? .card : .why
        return !showing
    }

    /// ␣ on the focused card: layer 3 (Peek), or back to layer 1.
    public func togglePeek() {
        guard let item = focusedItem else { return }
        layers[item.itemID] = layer(of: item.itemID) == .peek ? .card : .peek
    }

    /// The local file Quick Look may show in layer 3: only when the repository has a `local_root` (sent only to a
    /// client with the `local_files` capability, S48) and the item has a subject document.
    public func quickLookURL(for item: TodayItem) -> URL? {
        guard let root = model.repoRows[item.repoID]?.localRoot, let path = item.subject?.path else { return nil }
        return URL(fileURLWithPath: root, isDirectory: true).appending(path: path)
    }

    /// The finding detail of `item`, loaded once.
    @discardableResult
    public func loadDetail(for item: TodayItem) async -> FindingDetail? {
        guard let findingID = item.findingID else { return nil }
        if let cached = details[findingID] {
            return cached
        }
        return await fetchDetail(findingID)
    }

    @discardableResult
    func fetchDetail(_ findingID: String) async -> FindingDetail? {
        do {
            let detail = try await backend.findingsGet(FindingsGetParams(findingID: findingID, meta: writeMeta.read()))
            details[findingID] = detail
            return detail
        } catch {
            notice = .failed(error as? ShellError ?? .connectionLost)
            return nil
        }
    }

    // MARK: Keys

    /// Handles one key press; false means the key is not triage's (the view passes it on, for example to the
    /// list's type-to-select).
    @discardableResult
    public func handle(_ press: TriageKeyPress) -> Bool {
        let reconciled = focusedItemID.map { !model.focusOrder.contains($0) } ?? false
        if reconciled {
            // The focused card left and nobody saw the next card focused: move focus; a triage key is consumed
            // without acting, anything else passes on.
            reconcileFocus()
        }
        let continuesPrefix = press.isTypedLetter && typeSelect.continues(at: now)
        var gate = gate
        if continuesPrefix { gate.listTypeSelectActive = true }
        let enabled = press.isSingleKey ? gate.isEnabled : gate.listKeysEnabled
        if reconciled, press.command != nil, enabled {
            return true
        }
        guard !reconciled, let command = press.command, enabled, perform(command)
        else {
            if press.isTypedLetter, !textInputActive {
                typeSelect.noteListLetter(at: now)
            }
            return false
        }
        return true
    }

    /// Runs one command on the focused card or batch; false when it does not apply there.
    func perform(_ command: TriageCommand) -> Bool {
        switch command {
        case let .judge(action, extent):
            guard isAvailable(action) else { return false }
            perform(action, extent: extent)
        case .copyFixPrompt:
            guard isAvailable(.fixPrompt) else { return false }
            perform(.fixPrompt, extent: .item)
        case .why:
            guard let item = focusedItem else { return false }
            if flipWhy(item) {
                enqueue { await self.loadDetail(for: item) }
            }
        case .peek:
            guard let item = focusedItem, !item.peeks.isEmpty || quickLookURL(for: item) != nil else { return false }
            togglePeek()
        case .openInEditor:
            guard let item = focusedItem, let request = editorRequest(for: item), let editorOpening else { return false }
            editorOpening(request)
        case .open:
            guard let item = focusedItem, let request = openRequest(for: item, intent: .open), let documentOpening else { return false }
            documentOpening(request)
        case .next: move(by: 1)
        case .previous: move(by: -1)
        case .extendNext: extend(by: 1)
        case .extendPrevious: extend(by: -1)
        }
        return true
    }

    /// Waits until every queued write and read has finished (tests, and the view before it closes).
    public func idle() async {
        while let current = tail {
            await current.value
            if tail == current {
                tail = nil
            }
        }
    }

    func enqueue(_ body: @escaping @MainActor () async -> Void) {
        let previous = tail
        tail = Task {
            await previous?.value
            await body()
        }
    }

    // MARK: Openers

    /// Opening a finding's document carries the lines that caused it, so the reader marks just that span; the Verify
    /// flow and items that are not findings open the document alone.
    func openRequest(for item: TodayItem, intent: DocumentOpening.Intent) -> DocumentOpening.Request? {
        guard let subject = item.subject else { return nil }
        let evidence = intent == .open && item.findingID != nil
            ? EvidenceTarget(findingID: item.findingID, subject: subject, evidence: (item.strongestEvidence.map { [$0] } ?? []) + item.evidence)
            : nil
        return DocumentOpening.Request(repoID: item.repoID, docUID: subject.docUID, path: subject.path, evidence: evidence, intent: intent)
    }

    /// ⌘E: the subject document at the strongest evidence line's first line in it, else the first chip with a path.
    func editorRequest(for item: TodayItem) -> EditorOpening.Request? {
        let chips = (item.strongestEvidence.map { [$0] } ?? []) + item.evidence
        let refs = chips.flatMap(\.evidence)
        if let subject = item.subject {
            let line = refs.first { $0.path == subject.path && $0.lineStart != nil }?.lineStart
            return EditorOpening.Request(repoID: item.repoID, path: subject.path, line: line.map(Int.init))
        }
        guard let chip = refs.first(where: { $0.path != nil }), let path = chip.path else { return nil }
        return EditorOpening.Request(repoID: item.repoID, path: path, line: chip.lineStart.map(Int.init))
    }

    // MARK: Progress and done

    /// Remaining NEEDS YOU and the count it started from, for the progress dots (3 → 2 → 1 → 0).
    public var progress: (start: Int, remaining: Int) {
        (model.progressStart, model.progress)
    }

    public var progressText: LocalizedStringResource {
        model.progressText
    }

    /// Whole seconds from the first judgment of the run to the latest one (injected clock).
    public var elapsedSeconds: Int {
        guard let firstJudgmentAt, let lastJudgmentAt else { return 0 }
        return Int(lastJudgmentAt.timeIntervalSince(firstJudgmentAt).rounded())
    }

    /// True when this run judged something and NEEDS YOU is empty.
    public var isDone: Bool {
        judgedCount > 0 && model.focusOrder.isEmpty && model.progress == 0
    }

    /// "All done. 3 judged in 48 seconds." for this run (nil before the first judgment).
    public var doneLine: LocalizedStringResource? {
        guard judgedCount > 0 else { return nil }
        return ShellText.triage("triage.done \(judgedCount) \(elapsedSeconds)")
    }

    public func dismissNotice() {
        notice = nil
        failedJudgment = nil
    }
}

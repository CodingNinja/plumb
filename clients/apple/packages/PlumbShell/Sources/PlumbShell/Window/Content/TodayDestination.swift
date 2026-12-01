import PlumbClient
import os
import PlumbDesign
import SwiftUI

/// What the Today screen may ask of its window: show a destination (Review now opens Findings filtered to the held
/// items) and switch repository (the header's filter). Both are absent in a host that cannot, and the controls then
/// do nothing (the repository filter only names the current scope).
struct TodayNavigation {
    var show: ((SidebarDestination) -> Void)?
    var selectRepo: ((String?) -> Void)?

    static var none: TodayNavigation { TodayNavigation() }
}

/// The Today screen of a window (APP_DESIGN 4.5.3): the models behind it, the focus and the keys through the gate,
/// the Judge menu's focused value, undo and the toast. The window root gives it the `TodayModel` of the window's
/// repository; everything else is built here, from that model's own backend and clock unless the host passes the full
/// environment, the notification offer and the navigation.
struct TodayDestination: View {
    let model: TodayModel
    private let session: TodaySession
    private let checking: (@MainActor () -> String?)?
    private let navigation: TodayNavigation
    private let offer: NotificationPermissionOffer?
    private let inspector: TodayInspectorFeed?
    private let environment: ShellEnvironment
    @State private var undo: JudgmentUndoController?
    @State private var fader = TodayFadeScheduler()
    /// Bumped when an input of the cached data changed, so this body runs again and rebuilds.
    @State private var revision = 0
    @Environment(\.undoManager) private var undoManager
    /// The window's AI readings: the briefing's overview and the change explanations (m89-15).
    @Environment(\.aiReadings) private var aiReadings
    @Environment(\.openURL) private var openURL
    /// Reader: plain words. Developer: the finding kind and its state join each card (ProfileDefaults, wordRegister).
    @AppStorage(ProfileDefaults.key) private var profile: UserProfile = .fallback

    private var isDeveloper: Bool { profile.wordRegister == .technical }

    /// The session (model, triage, built data) comes from the window's store, so it outlives this view (b2-39).
    init(
        session: TodaySession,
        environment: ShellEnvironment,
        offer: NotificationPermissionOffer? = nil,
        navigation: TodayNavigation = .none,
        inspector: TodayInspectorFeed? = nil,
        checking: (@MainActor () -> String?)? = nil
    ) {
        self.session = session
        model = session.model
        self.inspector = inspector
        self.navigation = navigation
        self.offer = offer
        self.checking = checking
        self.environment = environment
    }

    init(
        model: TodayModel,
        environment: ShellEnvironment? = nil,
        offer: NotificationPermissionOffer? = nil,
        navigation: TodayNavigation = .none,
        inspector: TodayInspectorFeed? = nil
    ) {
        let environment = environment ?? ShellEnvironment(backend: model.backend, clock: model.clock)
        self.init(
            session: TodaySession(model: model, environment: environment),
            environment: environment, offer: offer, navigation: navigation, inspector: inspector
        )
    }

    private var triage: TriageController { session.triage }
    private var cache: TodayDataCache { session.cache }

    private var data: TodayScreenData {
        TodayScreenData(
            model: model,
            triage: triage,
            toast: undo?.toast,
            notice: triage.notice?.text ?? undo?.notice?.text,
            offerVisible: offer?.state == .offered,
            checkingRepoName: checking?(),
            isDeveloper: isDeveloper,
            cards: session.cards
        )
    }

    var body: some View {
        // Each build makes a card per row (2,000+ on a big repo), so it is cached and rebuilt only when something it read
        // changed (items, triage state, search text, ...) or the toast, notice or offer did; not on a layout pass, an
        // unrelated invalidation of the window or the clock (b2-37).
        _ = revision
        RenderLoopGuard.note("TodayDestination")
        let (data, now) = cache.current(
            key: TodayDataCache.Key(toast: undo?.toast, notice: triage.notice?.text ?? undo?.notice?.text, offerVisible: offer?.state == .offered, isDeveloper: isDeveloper),
            build: { self.data },
            now: { model.clock.now() },
            invalidated: { revision += 1 }
        )
        return BriefingScreen(data: data, now: now, actions: actions)
            .listSearch(text: Bindable(model).searchText, prompt: ShellText.today("today.search"), resultCount: data.search.isEmpty ? nil : data.entries.count)
            .focusedSceneValue(\.triageTarget, triage.focusedItemID == nil ? nil : triage)
            .environment(session.proposals)
            .environment(\.todayProposalModels, model.proposalModels)
            .sheet(isPresented: Binding(get: { triage.reasonPrompt != nil }, set: { if !$0 { triage.cancelReason() } })) {
                ReasonPromptSheet(triage: triage)
            }
            .confirmationDialog(
                triage.docHistoricalOffer.map { Text($0.text) } ?? Text(verbatim: ""),
                isPresented: Binding(get: { triage.docHistoricalOffer != nil }, set: { if !$0 { triage.declineDocHistorical() } }),
                titleVisibility: .visible
            ) {
                Button { triage.acceptDocHistorical() } label: { Text(TriageActionText.title(.markDocHistorical) ?? "") }
                Button { triage.declineDocHistorical() } label: { Text(TriageActionText.title(.findingOnly) ?? "") }
                Button(role: .cancel) {} label: { Text(ShellText.screen("screen.prompt.cancel")) }
            }
            .confirmationDialog(
                Text(ShellText.screen("screen.prompt.supersede.title")),
                isPresented: Binding(get: { triage.supersedePicker != nil }, set: { if !$0 { triage.cancelSupersede() } }),
                titleVisibility: .visible
            ) {
                ForEach(triage.supersedePicker?.candidates ?? []) { candidate in
                    Button { triage.chooseSuccessor(candidate) } label: { Text(verbatim: candidate.label) }
                }
                Button(role: .cancel) {} label: { Text(ShellText.screen("screen.prompt.cancel")) }
            }
            // The window's own undo manager (Edit > Undo <action>, as in Mail): the environment has none until the view is
            // in a window, so the controller is made once, when it arrives (a replaced controller would leave the earlier
            // judgments' undo steps with nothing to run them).
            .task(id: undoManager.map(ObjectIdentifier.init)) {
                guard undo == nil, let undoManager else { return }
                undo = JudgmentUndoController(triage: triage, environment: environment, undoManager: undoManager)
            }
            .task { await offer?.refresh() }
            .onAppear { focusFirstIfNeeded() }
            .onChange(of: data.detail, initial: true) { _, detail in inspector?.update(from: detail) }
            .onChange(of: model.focusOrder) { focusFirstIfNeeded() }
            .onChange(of: model.resolving) { _, resolving in startFade(of: resolving) }
            // VoiceOver hears what the toast and the notice say; sighted people see them appear, so nothing here is silent.
            .onChange(of: undo?.toast) { _, toast in
                if let toast { announce(String(localized: toast.title)) }
            }
            .onChange(of: data.notice) { _, notice in
                if let notice { announce(String(localized: notice)) }
            }
    }

    // MARK: Actions

    private var actions: TodayScreenActions {
        TodayScreenActions(
            focus: { triage.focus($0) },
            perform: { id, kind in
                if triage.focusedItemID != id { triage.focus(id) }
                triage.perform(kind.wire, extent: .item)
            },
            openEntry: { id in
                model.openEntry(id)
                if let first = model.liveEntries.first(where: { $0.id == id })?.items.first { triage.focus(first.itemID) }
            },
            closeEntry: { model.closeEntry() },
            step: { delta in
                model.stepEntry(delta)
                if let id = model.openEntryID, let first = model.liveEntries.first(where: { $0.id == id })?.items.first { triage.focus(first.itemID) }
            },
            decide: { entryID, decision in decide(entryID, decision) },
            showNew: { model.showNew() },
            toggleChip: { chip in Task { await model.toggleChip(chip.wire) } },
            selectRepo: navigation.selectRepo,
            reviewNow: { banner in navigation.show?(.findings(.heldByQuietStart(repoID: banner.repoID))) },
            dismissBanner: { model.dismiss($0) },
            toggleLater: { Task { if model.later.isExpanded { model.collapseLater() } else { await model.expandLater() } } },
            toggleResolved: { Task { if model.resolved.isExpanded { model.collapseResolved() } else { await model.expandResolved() } } },
            acceptOffer: { Task { await offer?.accept() } },
            dismissOffer: { offer?.dismiss() },
            undo: { undo?.undoFromToast() },
            dismissNotice: {
                triage.dismissNotice()
                undo?.notice = nil
            },
            retry: {
                model.stop()
                model.start()
            },
            retryChecks: { model.retryChecks(repoID: $0) },
            showStaged: { model.flushStaged() },
            clearSearch: { model.searchText = "" },
            keyPress: { press in
                let handled = triage.handle(press)
                if !handled, press.isTypedLetter, !triage.textInputActive {
                    triage.listDidTypeSelect()
                }
                return handled
            },
            narrative: model.repoID.flatMap { aiReadings?.briefing(repoID: $0) },
            openSource: { [environment, openURL] ref in
                guard let repoID = model.repoID else { return }
                AIEvidenceOpening.open(ref, repoID: repoID, documentOpening: environment.documentOpening, openURL: openURL)
            },
            narrativeNeedsRepo: model.repoID == nil && aiReadings?.enabled == true,
            changeOf: { id in
                model.liveEntries.first(where: { $0.id == id })?.items.first.flatMap(TodayChangeSubject.of)
            }
        )
    }

    // MARK: Decisions

    /// Carries a plain decision out on the open entry: on every item of a stack (up to the batch limit), by the first
    /// action the items offer for it. The judged items leave the briefing at once and the next card takes the stage.
    private func decide(_ entryID: String, _ decision: BriefingDecision) {
        guard !triage.hasOpenPrompt, let live = model.liveEntries.first(where: { $0.id == entryID }) else { return }
        let targets = Array(live.items.prefix(TriageController.batchLimit))
        let available = triage.actions(for: targets)
        guard let action = decision.preferred.first(where: available.contains), let first = targets.first else { return }
        let ids = targets.map(\.itemID)
        triage.focus(first.itemID)
        if ids.count > 1 { triage.selection = ids }
        let judges = action != .fixPrompt && !(action == .verifiedCorrect && targets.contains { $0.findingID == nil })
        if judges { model.beginDecision(entryID: entryID, itemIDs: ids) }
        triage.perform(action, extent: .item)
    }

    private func announce(_ text: String) {
        AccessibilityNotification.Announcement(text).post()
    }

    // MARK: Focus and fade

    /// The first card has focus until the user picks another, so the triage keys and the Judge menu have a target.
    private func focusFirstIfNeeded() {
        guard triage.focusedItemID == nil, let first = model.focusOrder.first else { return }
        triage.focus(first)
    }

    /// An item that struck through fades for 0.25 s and then leaves the list (Reduce Motion: the fade alone, drawn by
    /// the row). The model also removes it by timeout if this view is gone.
    private func startFade(of resolving: Set<String>) {
        fader.start(resolving, in: model)
    }
}

/// Holds the Today screen's built data between body passes. It is built inside `withObservationTracking`, so the
/// first change to anything the build read (the model's rows, the triage state, the search text, ...) marks it stale
/// and asks the view for one more pass; the toast, notice and offer arrive as a key. Nothing else rebuilds it.
@MainActor
final class TodayDataCache {
    struct Key: Equatable {
        var toast: UndoToast?
        var notice: LocalizedStringResource?
        var offerVisible: Bool
        var isDeveloper = false
    }

    private var stored: (data: TodayScreenData, now: Date)?
    private var key: Key?
    private var generation = 0
    private let stale = OSAllocatedUnfairLock(initialState: true)

    func current(
        key: Key,
        build: () -> TodayScreenData,
        now: () -> Date,
        invalidated: @escaping @MainActor () -> Void
    ) -> (TodayScreenData, Date) {
        if let stored, key == self.key, !stale.withLock({ $0 }) { return stored }
        self.key = key
        generation += 1
        let mine = generation
        stale.withLock { $0 = false }
        let stale = stale
        let data = withObservationTracking(build) {
            // Runs in the mutating call (the models are main-actor): mark at once, redraw on the next turn.
            stale.withLock { $0 = true }
            Task { @MainActor [weak self] in
                guard self?.generation == mine else { return }
                invalidated()
            }
        }
        let built = (data, now())
        stored = built
        return built
    }
}

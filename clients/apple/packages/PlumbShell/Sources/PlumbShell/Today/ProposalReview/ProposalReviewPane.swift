import PlumbClient
import PlumbDesign
import SwiftUI

/// The review queue as a sheet over Today (APP_DESIGN 4.5.20): the proposals on the left (Waiting for you, then Set
/// aside), the selected one's card on the right, and the outcome of the last action at the bottom. ↑ ↓ move through
/// the list; ⌘↩ applies or accepts, ⇧⌘C copies the patch, ⌘⌫ rejects, ⇧⌘L sets aside, Esc closes.
struct ProposalReviewPane: View {
    @Bindable var model: ProposalReviewModel
    let dismiss: () -> Void
    @State private var triage = DecisionTriage()

    var body: some View {
        VStack(spacing: 0) {
            content
            Divider()
            footer
        }
        .frame(minWidth: 820, idealWidth: 960, minHeight: 520, idealHeight: 640)
        .background(Color.ds.bgContent)
        .task { await model.open() }
        .task { await model.watch() }
        .sheet(item: $model.rejectDraft) { _ in
            ProposalRejectSheet(model: model)
        }
        .focusedSceneValue(\.proposalCommandTarget, model)
        .onKeyPress(phases: .down) { handleKey($0) }
        .onChange(of: model.selectedID) { _, id in
            if triage.selection.count <= 1 { triage.selection = id.map { [$0] } ?? [] }
        }
        .sheet(isPresented: Binding(get: { triage.rejectManyDraft != nil }, set: { if !$0 { triage.rejectManyDraft = nil } })) {
            DecisionBulkRejectSheet(
                reason: Binding(get: { triage.rejectManyDraft ?? "" }, set: { triage.rejectManyDraft = $0 }),
                confirm: rejectMany,
                cancel: { triage.rejectManyDraft = nil }
            )
        }
        .accessibilityIdentifier("proposals.pane")
    }

    @ViewBuilder private var content: some View {
        switch model.phase {
        case .idle, .loading:
            centred {
                ProgressView { Text(verbatim: ProposalText.loading) }
            }
        case .unavailable:
            centred {
                ContentUnavailableView {
                    Label { Text(verbatim: ProposalText.unavailableTitle) } icon: { Image(systemName: "tray") }
                } description: {
                    Text(verbatim: ProposalText.unavailableBody)
                }
            }
        case let .failed(error):
            centred {
                ContentUnavailableView {
                    Label { Text(verbatim: ProposalText.failedTitle) } icon: { Image(systemName: "exclamationmark.triangle") }
                } description: {
                    Text(error.copy)
                } actions: {
                    Button(ProposalText.tryAgain) { Task { await model.load() } }
                }
            }
        case .ready where model.proposals.isEmpty:
            centred {
                ContentUnavailableView {
                    Label { Text(verbatim: ProposalText.emptyTitle) } icon: { Image(systemName: "checkmark.circle") }
                } description: {
                    Text(verbatim: ProposalText.emptyBody)
                }
            }
        case .ready:
            HStack(spacing: 0) {
                list.frame(width: 300)
                Divider()
                detail.frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
    }

    private func centred(@ViewBuilder _ content: () -> some View) -> some View {
        content().frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    // MARK: List

    private var list: some View {
        VStack(spacing: 0) {
            HStack {
                Picker(DecisionText.groupBy, selection: $triage.grouping) {
                    ForEach(DecisionTriage.Grouping.allCases) { Text(verbatim: $0.title).tag($0) }
                }
                .pickerStyle(.menu)
                .help(Text(verbatim: DecisionText.groupHelp))
            }
            .padding(.horizontal, DS.Space.s).padding(.vertical, DS.Space.xs)
            List(selection: selectionBinding) {
                ForEach(triage.groups(of: model.waiting)) { group in
                    Section(sectionTitle(group, fallback: ProposalText.sectionWaiting)) {
                        ForEach(group.proposals, id: \.proposalID) { row($0) }
                    }
                }
                if !model.setAside.isEmpty {
                    Section(ProposalText.sectionSetAside) {
                        ForEach(model.setAside, id: \.proposalID) { row($0) }
                    }
                }
            }
            .listStyle(.sidebar)
            .accessibilityLabel(Text(verbatim: ProposalText.paneTitle))
            .accessibilityHint(Text(verbatim: DecisionText.keysHint))
        }
    }

    private func sectionTitle(_ group: DecisionTriage.Group, fallback: String) -> String {
        guard let title = group.title else { return fallback }
        return DecisionText.groupHeader(title, group.proposals.count)
    }

    /// One row selected shows its card; several show what can be done to all of them.
    private var selectionBinding: Binding<Set<String>> {
        Binding(
            get: { triage.selection },
            set: {
                triage.selection = $0
                if $0.count == 1 { model.selectedID = $0.first }
            }
        )
    }

    private func rejectMany() {
        let reason = (triage.rejectManyDraft ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !reason.isEmpty else { return }
        triage.rejectManyDraft = nil
        settleMany(.reject(reason: reason))
    }

    private func settleMany(_ action: ProposalReviewModel.BulkAction) {
        let ids = triage.selection
        Task {
            await model.settle(ids, action)
            triage.selection = model.selectedID.map { [$0] } ?? []
        }
    }

    /// The triage keys, as Mail files messages: 1–9 pick an option, A accepts the agent's pick, R rejects, L sets aside,
    /// J and K move. They only fire when no text field is being typed in.
    private func handleKey(_ press: KeyPress) -> KeyPress.Result {
        guard press.modifiers.isEmpty, model.rejectDraft == nil, triage.rejectManyDraft == nil else { return .ignored }
        let many = triage.selection.count > 1
        switch press.characters.lowercased() {
        case "j": model.moveSelection(by: 1)
        case "k": model.moveSelection(by: -1)
        case "a":
            if many { settleMany(.acceptPicks) } else { Task { await model.acceptPick() } }
        case "r":
            if many { triage.rejectManyDraft = "" } else { model.beginReject() }
        case "l":
            if many { settleMany(.later) } else { Task { await model.decideLater() } }
        case let digit where Int(digit).map({ (1...9).contains($0) }) ?? false:
            guard !many, let number = Int(digit) else { return .ignored }
            Task { await model.pickOption(number: number) }
        default: return .ignored
        }
        return .handled
    }

    private func row(_ proposal: Proposal) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            Text(verbatim: proposal.title).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary).lineLimit(2)
            HStack(spacing: DS.Space.xs) {
                if proposal.status == .outdated {
                    Image(systemName: "exclamationmark.triangle").foregroundStyle(Color.ds.signalWatch)
                        .help(Text(verbatim: ProposalText.outOfDateHelp))
                        .accessibilityLabel(Text(verbatim: ProposalText.outOfDate))
                }
                Text(verbatim: "\(ProposalText.kind(proposal.kind)) · \(proposal.createdAt.formatted(.relative(presentation: .named)))")
                    .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).lineLimit(1)
            }
        }
        .padding(.vertical, DS.Space.xxs)
        .tag(proposal.proposalID)
        .accessibilityElement(children: .combine)
    }

    // MARK: Detail

    @ViewBuilder private var detail: some View {
        if triage.selection.count > 1 {
            ScrollView {
                DecisionBulkView(
                    count: triage.selection.count,
                    isWorking: model.isBulkWorking,
                    acceptPicks: { settleMany(.acceptPicks) },
                    reject: { triage.rejectManyDraft = "" },
                    later: { settleMany(.later) }
                )
                .padding(DS.Space.l)
            }
        } else if let proposal = model.selected {
            ScrollView {
                VStack(alignment: .leading, spacing: DS.Space.m) {
                    if let error = model.detailErrors[proposal.proposalID] {
                        HStack(spacing: DS.Space.s) {
                            Text(verbatim: ProposalText.detailFailed).font(Font.ds.callout)
                            Text(error.copy).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                            Button(ProposalText.tryAgain) { Task { await model.loadDetail(proposal.proposalID, force: true) } }
                        }
                    }
                    ProposalReviewCard(
                        proposal: proposal,
                        isDetailLoaded: model.details[proposal.proposalID] != nil,
                        isWorking: model.isWorking(proposal.proposalID),
                        actions: .init(
                            apply: { Task { await model.apply() } },
                            copyPatch: { model.copyPatch() },
                            accept: { Task { await model.accept() } },
                            pick: { id in Task { await model.accept(optionID: id, ownWords: nil) } },
                            ownWords: { text in Task { await model.accept(optionID: nil, ownWords: text) } },
                            reject: { model.beginReject() },
                            decideLater: { Task { await model.decideLater() } }
                        )
                    )
                }
                .padding(DS.Space.l)
            }
            .task(id: proposal.proposalID) { await model.loadDetail(proposal.proposalID) }
        } else {
            Text(verbatim: ProposalText.selectOne).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }

    // MARK: Footer

    private var footer: some View {
        HStack(spacing: DS.Space.s) {
            if let outcome = model.outcome {
                Image(systemName: outcome.isFailure ? "exclamationmark.triangle" : "checkmark.circle")
                    .foregroundStyle(outcome.isFailure ? Color.ds.signalWatch : Color.ds.signalOk)
                    .accessibilityHidden(true)
                Text(verbatim: outcome.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                    .accessibilityAddTraits(.updatesFrequently)
                if outcome.canRetry {
                    Button(ProposalText.tryAgain) { Task { await model.retry() } }
                }
                if outcome.canUndo, model.canUndoLast {
                    Button(ProposalText.undo) { Task { await model.undoLast() } }
                        .help(ProposalText.undoHelp)
                }
            } else {
                Text(verbatim: ProposalText.paneSubtitle).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
            Spacer(minLength: DS.Space.m)
            Button(ProposalText.done, action: dismiss).keyboardShortcut(.cancelAction)
        }
        .padding(DS.Space.m)
        .onChange(of: model.outcome) { _, outcome in
            if let outcome { AccessibilityNotification.Announcement(outcome.text).post() }
        }
    }
}

/// Reject… : a reason is required (one line); agents and later reviewers see it with the proposal.
struct ProposalRejectSheet: View {
    @Bindable var model: ProposalReviewModel
    @FocusState private var focused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(verbatim: ProposalText.rejectTitle).font(Font.ds.headline)
            if let title = model.rejectDraft?.title {
                Text(verbatim: title).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).lineLimit(2)
            }
            TextField(ProposalText.rejectPrompt, text: reason, axis: .vertical)
                .lineLimit(1...4)
                .textFieldStyle(.roundedBorder)
                .focused($focused)
                .onSubmit { Task { await model.confirmReject() } }
                .accessibilityLabel(Text(verbatim: ProposalText.rejectPrompt))
            Text(verbatim: ProposalText.rejectFootnote).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            HStack {
                Spacer()
                Button(ProposalText.cancel) { model.rejectDraft = nil }.keyboardShortcut(.cancelAction)
                Button(ProposalText.rejectConfirm) { Task { await model.confirmReject() } }
                    .keyboardShortcut(.defaultAction)
                    .disabled(model.rejectDraft?.trimmedReason.isEmpty ?? true)
            }
        }
        .padding(DS.Space.l)
        .frame(width: 420)
        .onAppear { focused = true }
    }

    private var reason: Binding<String> {
        Binding(get: { model.rejectDraft?.reason ?? "" }, set: { model.rejectDraft?.reason = $0 })
    }
}

/// Today's quiet row above NEEDS YOU (like Mail's "N new messages"): how many proposals wait, and a click (or Return
/// when focused) opens the review. Hidden at 0, so it never says "nothing needs you".
struct ProposalWaitingRow: View {
    let count: Int
    let open: () -> Void

    var body: some View {
        Button(action: open) {
            HStack(spacing: DS.Space.s) {
                Image(systemName: "tray.full").foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
                Text(verbatim: count == 1 ? ProposalText.waitingRowOne : ProposalText.waitingRow(count))
                    .font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                Spacer(minLength: DS.Space.s)
                Image(systemName: "chevron.right").font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                    .accessibilityHidden(true)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .dsFocusRing(cornerRadius: DS.Radius.xs)
        .padding(.vertical, DS.Space.xs)
        .help(Text(verbatim: ProposalText.waitingRowHelp))
        .accessibilityLabel(Text(verbatim: count == 1 ? ProposalText.waitingRowOne : ProposalText.waitingRow(count)))
        .accessibilityHint(Text(verbatim: ProposalText.waitingRowHint))
        .accessibilityIdentifier("today.proposals.row")
    }
}

/// Today's waiting row for the window's repository, when its session made a review model
/// (`.environment(session.proposals)` in TodayDestination). Shows nothing at 0 or without a model.
struct ProposalTodayRow: View {
    @Environment(ProposalReviewModel.self) private var model: ProposalReviewModel?

    var body: some View {
        if let model, model.waitingCount > 0 {
            ProposalWaitingRow(count: model.waitingCount) { model.isReviewOpen = true }
        }
    }
}

/// Today's list carries the review sheet and reads the queue when Today appears and again when the sheet closes, so
/// the row's count follows what the person decided.
struct ProposalReviewPresenter: ViewModifier {
    @Environment(ProposalReviewModel.self) private var model: ProposalReviewModel?

    func body(content: Content) -> some View {
        if let model {
            @Bindable var model = model
            content
                .task { await model.load() }
                .sheet(isPresented: $model.isReviewOpen, onDismiss: { Task { await model.load() } }) {
                    ProposalReviewPane(model: model) { model.isReviewOpen = false }
                }
        } else {
            content
        }
    }
}

extension View {
    /// Mounts the proposal review sheet (see `ProposalReviewPresenter`).
    func proposalReview() -> some View { modifier(ProposalReviewPresenter()) }
}

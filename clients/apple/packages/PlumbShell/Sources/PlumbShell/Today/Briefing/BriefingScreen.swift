import AppKit
import PlumbDesign
import SwiftUI

/// The Today screen as a morning briefing (design/ideas.today-redesign.md): an opening sentence, a handful of cards
/// ranked by consequence, one item at a time on its own stage, and an ending. LATER and RESOLVED THIS WEEK open inline.
/// Plain data in, closures out, like `TodayScreen`; solid surfaces, no prominent buttons.
struct BriefingScreen: View {
    let data: TodayScreenData
    let now: Date
    var actions = TodayScreenActions()

    @Environment(\.motionPolicy) private var motionPolicy
    /// The card that was open on its own, so Esc (or Back) puts the keyboard on it again.
    @State private var lastOpened: String?

    var body: some View {
        VStack(spacing: 0) {
            if let state = data.pageState(actions: actions) {
                state
            } else if let focus = data.briefing.focus {
                BriefingFocusView(focus: focus, actions: actions)
            } else {
                ScrollView {
                    BriefingList(data: data, now: now, actions: actions, returnFocusTo: lastOpened)
                        .frame(maxWidth: 680)
                        .frame(maxWidth: .infinity)
                        .padding(.horizontal, DS.Space.l)
                        .padding(.vertical, DS.Space.l)
                }
                .accessibilityLabel(Text(ShellText.briefing("briefing.a11y")))
                .accessibilityIdentifier("today.briefing")
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.ds.bgContent)
        .overlay(alignment: .bottom) {
            VStack(spacing: DS.Space.s) {
                if let notice = data.notice {
                    TodayNoticeLine(text: notice, dismiss: actions.dismissNotice, retry: data.noticeRetry?.run)
                }
                if let toast = data.toast {
                    UndoToastView(toast, onUndo: actions.undo)
                }
            }
            .padding(DS.Space.l)
            .transition(.opacity)
        }
        .dsAnimation(DS.Motion.quick, value: data.toast)
        .proposalReview()
        .animation(motionPolicy.reduces ? nil : .easeInOut(duration: 0.2), value: data.briefing.focus?.entryID)
        .onChange(of: data.briefing.focus?.entryID) { _, new in
            if let new { lastOpened = new }
        }
    }
}

/// The briefing itself: opening, notices, the handful, what waits, the ending, then LATER and RESOLVED.
struct BriefingList: View {
    let data: TodayScreenData
    let now: Date
    let actions: TodayScreenActions
    /// The card to put the keyboard on when the list appears; the first card when nil or gone.
    var returnFocusTo: String?

    @Environment(\.motionPolicy) private var motionPolicy
    /// The card with the keyboard: ↑ and ↓ move it, ↩ opens it. On arrival it is the first card, so the keys work at once.
    @FocusState private var focusedCard: String?
    @Environment(\.todayProposalModels) private var proposalModels
    private var briefing: BriefingData { data.briefing }

    var body: some View {
        let _ = RenderLoopGuard.note("BriefingList")
        VStack(alignment: .leading, spacing: DS.Space.m) {
            opening
            notices
            if let narrative = actions.narrative, !briefing.isChecking {
                AIOffHidden(model: narrative) { AINarrativeView(model: narrative, open: actions.openSource) }
            } else if actions.narrativeNeedsRepo, !briefing.isChecking {
                AllRepositoriesNarrative(repos: data.repoOptions.compactMap { option in
                    guard let id = option.repoID, let name = option.name else { return nil }
                    return (id: id, name: name)
                })
            }
            if briefing.isChecking {
                checking
            }
            cards
            if let line = briefing.newLine {
                Button(action: actions.showNew) {
                    Text(line).font(Font.ds.callout).foregroundStyle(Color.ds.accent)
                }
                .buttonStyle(.plain)
                .dsFocusRing(cornerRadius: DS.Radius.xs)
                .help(Text(ShellText.briefing("briefing.new.help")))
                .accessibilityHint(Text(ShellText.briefing("briefing.new.help")))
            }
            if let line = briefing.waitingLine {
                Text(line).font(Font.ds.callout).foregroundStyle(Color.ds.labelTertiary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if let ending = briefing.ending {
                BriefingEnding(ending: ending)
                if case let .overview(overview) = data.detail {
                    TodayOverviewModules(overview: overview).padding(.top, DS.Space.m)
                }
            }
            Divider().padding(.vertical, DS.Space.xs)
            later
            resolved
            if let footnote = data.header.aiFootnote {
                AIFootnote(text: footnote)
            }
        }
        .animation(motionPolicy.reduces ? nil : .easeInOut(duration: 0.2), value: data.later.isExpanded)
        .animation(motionPolicy.reduces ? nil : .easeInOut(duration: 0.2), value: data.resolved.isExpanded)
        .animation(motionPolicy.reduces ? nil : .easeInOut(duration: 0.2), value: briefing.isChecking)
        .onAppear { focusInitialCard() }
        .onChange(of: briefing.cards.map(\.id)) { old, new in keepFocus(old: old, new: new) }
    }

    // MARK: Keyboard

    private func focusInitialCard() {
        guard focusedCard == nil else { return }
        focusedCard = BriefingFocus.initial(in: briefing.cards.map(\.id), returningTo: returnFocusTo)
    }

    /// A card left the handful (judged from its menu, or it resolved): the keyboard goes to the card that took its place.
    private func keepFocus(old: [String], new: [String]) {
        guard let current = focusedCard else { return }
        focusedCard = BriefingFocus.afterRemoval(of: current, old: old, new: new)
    }

    private func moveFocus(_ delta: Int) -> KeyPress.Result {
        let ids = briefing.cards.map(\.id)
        guard let next = BriefingFocus.moved(from: focusedCard, by: delta, in: ids) else { return .ignored }
        focusedCard = next
        return .handled
    }

    // MARK: Opening

    private var opening: some View {
        HStack(alignment: .firstTextBaseline) {
            if let sentence = briefing.opening {
                Text(sentence).font(Font.ds.title2).foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
            }
            Spacer(minLength: DS.Space.m)
            TodayHeader(data: data, actions: actions).repoFilter
        }
    }

    private var checking: some View {
        HStack(spacing: DS.Space.s) {
            ProgressView().controlSize(.small)
            if let note = briefing.checkingNote {
                Text(note).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder private var notices: some View {
        if let sentence = data.status.failureSentence {
            TodayErrorLine(sentence: sentence, isOffline: data.status.isOffline, actions: actions)
        }
        if data.header.isStale {
            Text(ShellText.screen("screen.stale")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
        }
        ForEach(data.checks) { ChecksIncompleteNotice(notice: $0, actions: actions) }
        ForEach(data.banners) { QuietStartBanner(banner: $0, actions: actions) }
        if data.showsPermissionOffer {
            PermissionOfferCard(actions: actions)
        }
        ForEach(data.missing) { MissingRepoRowView(row: $0) }
    }

    // MARK: Cards

    private var cards: some View {
        VStack(spacing: DS.Space.s) {
            ForEach(Array(briefing.cards.enumerated()), id: \.element.id) { index, card in
                if let models = proposalModels, TodayProposalModels.proposalID(ofItem: card.id) != nil {
                    ProposalTodayCard(itemID: card.id, title: card.title, place: card.place, models: models, open: { actions.openEntry(card.id) })
                } else {
                BriefingCard(
                    card: card,
                    isFirst: index == 0 && focusedCard == nil,
                    focus: $focusedCard,
                    open: { actions.openEntry(card.id) },
                    decide: { actions.decide(card.id, $0) },
                    oneLiner: actions.changeOf(card.id)
                )
                }
            }
        }
        .onKeyPress(.downArrow) { moveFocus(1) }
        .onKeyPress(.upArrow) { moveFocus(-1) }
        .onKeyPress(.return) {
            guard let id = focusedCard, briefing.cards.contains(where: { $0.id == id }) else { return .ignored }
            actions.openEntry(id)
            return .handled
        }
    }

    // MARK: Later and resolved

    @ViewBuilder private var later: some View {
        TodayDisclosureHeader(
            title: ShellText.today("today.section.later"),
            caption: data.later.caption,
            hint: ShellText.screen("screen.later.hint"),
            isExpanded: data.later.isExpanded,
            toggle: actions.toggleLater
        )
        if data.later.isExpanded {
            section(data.later, empty: briefing.laterEmpty)
        }
    }

    @ViewBuilder private var resolved: some View {
        TodayDisclosureHeader(
            title: ShellText.today("today.section.resolved"),
            caption: data.resolved.caption,
            hint: ShellText.screen("screen.resolved.hint"),
            isExpanded: data.resolved.isExpanded,
            toggle: actions.toggleResolved
        )
        if data.resolved.isExpanded {
            section(data.resolved, empty: briefing.resolvedEmpty, isResolved: true)
        }
    }

    /// Rows of an opened section; an opened section is never a dead click: a spinner while loading, a sentence when empty.
    @ViewBuilder private func section(_ section: TodaySectionData, empty: LocalizedStringResource, isResolved: Bool = false) -> some View {
        if section.rows.isEmpty {
            if section.isLoading {
                ProgressView().controlSize(.small).accessibilityLabel(Text(ShellText.screen("screen.loading")))
            } else {
                Text(empty).font(Font.ds.callout).foregroundStyle(Color.ds.labelTertiary)
                    .padding(.horizontal, DS.Space.m)
            }
        } else {
            ForEach(section.rows) { row in
                BriefingItemRow(row: row, now: now, isQuiet: isResolved).equatable()
            }
        }
    }
}

/// Where the keyboard is among the cards: pure, so it can be tested without a window.
enum BriefingFocus {
    /// On arrival the first card has it, so ↑ ↓ ↩ work without a click; coming back from a card's own page, that card.
    static func initial(in ids: [String], returningTo: String?) -> String? {
        if let returningTo, ids.contains(returningTo) { return returningTo }
        return ids.first
    }

    /// ↓ (+1) and ↑ (-1): one card, stopping at the ends. With nothing focused the first card takes it.
    static func moved(from current: String?, by delta: Int, in ids: [String]) -> String? {
        guard !ids.isEmpty else { return nil }
        guard let current, let index = ids.firstIndex(of: current) else { return ids.first }
        return ids[min(max(index + delta, 0), ids.count - 1)]
    }

    /// The focused card left the list: the card now at its place, or the last one; unchanged while it is still there.
    static func afterRemoval(of current: String, old: [String], new: [String]) -> String? {
        guard !new.contains(current) else { return current }
        guard !new.isEmpty else { return nil }
        let index = old.firstIndex(of: current) ?? 0
        return new[min(index, new.count - 1)]
    }
}

/// One card of the handful: large and calm, one claim, where it is and what it rests on. Opens the one-item view.
/// ↑ and ↓ move between cards, ↩ opens one, ⌘C copies it, and the right-click menu offers the three plain choices.
struct BriefingCard: View {
    let card: BriefingCardData
    let isFirst: Bool
    let focus: FocusState<String?>.Binding
    let open: () -> Void
    var decide: (ItemChoice) -> Void = { _ in }
    /// The document this card is about, so its one-line summary can sit inside the card (nil: none).
    var oneLiner: TodayChangeSubject?

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            cardButton
            if let oneLiner {
                // Inside the card, under its own text, quiet until a summary exists (Hypothesis tag and Why? with it).
                AIDocSummarySlot(repoID: oneLiner.repoID, docUID: oneLiner.docUID)
                    .padding(.horizontal, DS.Space.m)
                    .padding(.bottom, DS.Space.s)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
        .opacity(card.isFading ? 0.5 : 1)
    }

    private var cardButton: some View {
        Button(action: open) {
            HStack(alignment: .top, spacing: DS.Space.m) {
                if let severity = card.severity {
                    FindingDot(severity).padding(.top, 5)
                }
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    if let severity = card.severity {
                        // The mark's word beside it, so nobody has to guess what the dot means.
                        Text(verbatim: severity.word).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                            .accessibilityHidden(true)
                    }
                    if let stack = card.stackLine, card.title.isEmpty {
                        Text(stack).font(Font.ds.headline).foregroundStyle(Color.ds.labelPrimary)
                    } else {
                        // The claim keeps its subject: up to three lines, then the tail is cut, never the start.
                        Text(verbatim: card.title).font(Font.ds.headline).foregroundStyle(Color.ds.labelPrimary)
                            .multilineTextAlignment(.leading)
                            .lineLimit(3)
                            .truncationMode(.tail)
                        if let stack = card.stackLine {
                            Text(stack).font(Font.ds.callout).foregroundStyle(Color.ds.accent)
                        }
                    }
                    Text(verbatim: card.place).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).lineLimit(1)
                        .truncationMode(.middle)
                    if let reason = card.reason {
                        Text(verbatim: reason).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).lineLimit(2)
                    }
                    if let developer = card.developerLine, !developer.isEmpty {
                        Text(verbatim: developer).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelTertiary)
                    }
                }
                Spacer(minLength: DS.Space.s)
                Image(systemName: "chevron.right").font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                    .accessibilityHidden(true)
            }
            .padding(DS.Space.m)
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .dsFocusRing(cornerRadius: DS.Radius.m)
        .focused(focus, equals: card.id)
        .modifier(FirstCardReturn(isFirst: isFirst))
        .copyable([card.copyText])
        .contextMenu { menu }
        .help(Text(card.title.isEmpty ? card.place : card.title)
            + Text(verbatim: card.severity.map { "\n" + $0.help } ?? "")
            + Text(verbatim: "\n") + Text(ShellText.briefing("briefing.card.help")))
        .accessibilityElement(children: .combine)
        .accessibilityLabel(Text(verbatim: card.spokenLabel))
        .accessibilityIdentifier("today.briefing.card")
        .accessibilityHint(Text(verbatim: (card.severity.map { $0.help + " " } ?? "") + String(localized: ShellText.briefing("briefing.card.help"))))
        .accessibilityActions {
            ForEach(card.decisions) { choice in
                Button { decide(choice.decision) } label: { Text(choice.title) }
            }
        }
    }

    /// Right-click: open it, answer it, copy it. What the three choices do is in each one's tooltip.
    @ViewBuilder private var menu: some View {
        Button(action: open) { Text(ShellText.today("today.card.open")) }
        if !card.decisions.isEmpty {
            Divider()
            ForEach(card.decisions) { choice in
                Button { decide(choice.decision) } label: { Text(choice.title) }
                    .help(choice.help.map { Text($0) } ?? Text(choice.title))
            }
        }
        Divider()
        Button {
            let board = NSPasteboard.general
            board.clearContents()
            board.setString(card.copyText, forType: .string)
        } label: { Text(ShellText.today("today.card.copy")) }
    }
}

/// ↩ opens the first card (the main choice of the briefing).
private struct FirstCardReturn: ViewModifier {
    let isFirst: Bool

    /// One view either way: swapping between "with" and "without" the shortcut made a different view each time the
    /// keyboard moved on or off the first card, which threw away the card's focus and set the change off again.
    func body(content: Content) -> some View {
        content.keyboardShortcut(isFirst ? .defaultAction : nil)
    }
}

/// "That's everything for today." and what Plumb resolved on its own; the person can close the window done.
struct BriefingEnding: View {
    let ending: BriefingEndingData

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(ending.title).font(Font.ds.headline).foregroundStyle(Color.ds.labelPrimary)
            if let line = ending.resolvedLine {
                Text(line).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .padding(.vertical, DS.Space.l)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("today.ending")
    }
}

import Foundation
import PlumbClient

/// One line of NEEDS YOU: a card's list data (row, suggestion, actions).
struct TodayListEntry: Identifiable, Equatable {
    var card: TodayCardData
    var actor: String?
    /// The row's strings, built once with the card (nil: the row builds them itself).
    var texts: TodayRowTexts?

    var id: String { card.id }
    var role: TodayRowData.Role { card.row.role }
}

/// A repository row for "moved or lost access" (APP_DESIGN 4.5.3 states).
struct MissingRepoData: Identifiable, Equatable {
    var id: String
    var title: LocalizedStringResource
    /// "Snapshot from 2 days ago".
    var snapshot: LocalizedStringResource?
}

struct RepoOption: Identifiable, Equatable {
    /// Nil is "All repositories".
    var repoID: String?
    var name: String?

    var id: String { repoID ?? "" }
}

/// LATER and RESOLVED THIS WEEK: the caption always shows, the rows only while expanded.
struct TodaySectionData: Equatable {
    var caption: LocalizedStringResource
    var count: Int
    var isExpanded: Bool
    var isLoading: Bool
    var rows: [TodayRowData]
}

/// What the right column shows.
enum TodayDetailData: Equatable {
    case card(TodayCardData, TodayCardExtras)
    case overview(OverviewData)
    case none
}

enum TodayScreenStatus: Equatable {
    /// No cached rows yet.
    case loading
    case ready
    /// One sentence for the failure; the screen offers one action (try again).
    case failed(LocalizedStringResource)
    /// Plumb's helper isn't answering (not a broken list): the offline words and Reconnect Now.
    case offline(LocalizedStringResource)

    /// The sentence of either kind of failure, for the notice shown over rows that were already loaded.
    var failureSentence: LocalizedStringResource? {
        switch self {
        case let .failed(sentence), let .offline(sentence): sentence
        case .loading, .ready: nil
        }
    }
}

/// The Try Again of a notice. Two of these compare equal: the screen only needs to know whether the button is there.
struct NoticeRetry: Equatable {
    let run: @MainActor () -> Void
    static func == (_: NoticeRetry, _: NoticeRetry) -> Bool { true }
}

/// Everything the Today screen draws, as plain values (APP_DESIGN 4.5.3). The live host builds it from the models;
/// the snapshots build it from fixtures. No model, no clock and no daemon type reaches the views.
struct TodayScreenData: Equatable {
    var status: TodayScreenStatus = .ready
    var header: HeadlineData
    /// "All repositories" or the repository's name.
    var repoFilterTitle: String
    var repoOptions: [RepoOption] = []
    /// The repository shown; nil is all of them. It is the repository filter's ticked choice.
    var currentRepoID: String?
    var banners: [QuietStartBannerData] = []
    var checks: [ChecksIncompleteData] = []
    var showsPermissionOffer = false
    var missing: [MissingRepoData] = []
    var entries: [TodayListEntry] = []
    /// Items that arrived while they would have pushed the focused card.
    var stagedCount = 0
    var later: TodaySectionData
    var resolved: TodaySectionData
    var resolvedTotal = 0
    var resolvedAutomatic = 0
    var focusedID: String?
    var detail: TodayDetailData = .none
    /// "All done. 3 judged in 48 seconds." after a run that emptied NEEDS YOU.
    var doneLine: LocalizedStringResource?
    var toast: UndoToast?
    /// A one-line message about the last key or undo (a conflict, a failure).
    var notice: LocalizedStringResource?
    /// Set when the notice is "Couldn't save your answer": Try Again sends the same decision again.
    var noticeRetry: NoticeRetry?
    /// What the search field says; the list says what was searched when nothing matches.
    var search = ""
    /// The briefing the screen draws (b2-47); the fields above still feed the inspector, the notices and the sections.
    var briefing = BriefingData()

    var isEmpty: Bool { entries.isEmpty }
}

// MARK: From the models

extension TodayScreenData {
    /// The screen's data from the live models. `offerVisible` is the notification offer's state.
    @MainActor
    init(model: TodayModel, triage: TriageController, toast: UndoToast?, notice: LocalizedStringResource?, offerVisible: Bool, checkingRepoName: String? = nil, isDeveloper: Bool = false, cards: TodayCardMemo? = nil, locale: Locale = .current, timeZone: TimeZone = .current) {
        let rows = model.rows
        let hypothesesVisible = model.hypothesesVisible
        let resolving = model.resolving
        let cardMemo = cards ?? TodayCardMemo()
        cardMemo.begin(triage: triage)
        let entries = rows.map { row in
            let built = cardMemo.built(for: row, triage: triage, hypothesesVisible: hypothesesVisible, resolving: resolving)
            return TodayListEntry(
                card: built.card,
                actor: row.item.actor?.name,
                texts: built.texts
            )
        }
        let focused = triage.focusedItemID.flatMap { id in rows.first { $0.id == id } } ?? rows.first
        let detail: TodayDetailData
        if let overview = model.overviewData {
            detail = .overview(overview)
        } else if let focused {
            detail = .card(cardMemo.card(for: focused, triage: triage, hypothesesVisible: hypothesesVisible, resolving: resolving), TodayCardExtras(item: focused.item))
        } else {
            detail = .none
        }
        cardMemo.end()
        let status: TodayScreenStatus = switch model.phase {
        case .loading: entries.isEmpty ? .loading : .ready
        case .ready: .ready
        case let .failed(error): error.plumbCode == .unavailable ? .offline(error.copy) : .failed(error.copy)
        }
        let context = model.viewDataContext
        var header = model.headlineData(locale: locale, timeZone: timeZone)
        if let checkingRepoName {
            // Checks are still running: never "Nothing needs you" until they are done.
            // No moving counts while they are settling: a stable sentence without a number, and the arrow gives way to a spinner.
            header.checkingRepoName = checkingRepoName
            header.headline = ShellText.todayChecking("today.checking.headline \(checkingRepoName)")
            header.overnight = nil
        }
        self.init(
            status: status,
            header: header,
            repoFilterTitle: model.repoFilterTitle,
            repoOptions: model.repoOptions,
            banners: model.quietStartBannerData,
            checks: model.checksIncompleteData,
            showsPermissionOffer: offerVisible,
            missing: model.missingRepos.map {
                MissingRepoData(id: $0.repoID, title: model.missingTitle($0), snapshot: model.snapshotCaption($0, locale: locale))
            },
            entries: entries,
            stagedCount: model.staged.count,
            later: TodaySectionData(
                caption: model.laterCaption,
                count: model.laterCount,
                isExpanded: model.later.isExpanded,
                isLoading: model.later.isLoading,
                rows: model.searched(model.later.items).map { TodayViewDataBuilder.row($0, context: context) }
            ),
            resolved: TodaySectionData(
                caption: model.resolvedSummary,
                count: Int(model.summary?.resolvedWeek.total ?? 0),
                isExpanded: model.resolved.isExpanded,
                isLoading: model.resolved.isLoading,
                rows: model.searched(model.resolved.items).map { TodayViewDataBuilder.row($0, context: context) }
            ),
            resolvedTotal: Int(model.summary?.resolvedWeek.total ?? 0),
            resolvedAutomatic: Int(model.summary?.resolvedWeek.automatic ?? 0),
            focusedID: triage.focusedItemID ?? rows.first?.id,
            detail: detail,
            doneLine: triage.isDone ? triage.doneLine : nil,
            toast: toast,
            notice: notice,
            search: model.searchText
        )
        if triage.notice == .couldNotSave { noticeRetry = NoticeRetry { [weak triage] in triage?.retryFailedJudgment() } }
        currentRepoID = model.repoID
        briefing = BriefingData(model: model, triage: triage, isDeveloper: isDeveloper, checkingRepoName: checkingRepoName, locale: locale, timeZone: timeZone)
    }
}

extension TodayModel {
    /// "All repositories", or the name of the repository this model shows.
    var repoFilterTitle: String {
        guard let repoID else { return String(localized: ShellText.screen("screen.repo_filter.all")) }
        return repoRows[repoID]?.name ?? needsYou.first?.repoName ?? repoID
    }

    /// "All repositories" first, then every repository the `repos` topic listed, by name.
    var repoOptions: [RepoOption] {
        [RepoOption(repoID: nil, name: nil)]
            + repoRows.values
            .sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
            .map { RepoOption(repoID: $0.repoID, name: $0.name) }
    }
}

extension TodayScreenStatus {
    var isOffline: Bool {
        if case .offline = self { return true }
        return false
    }
}

extension TodayScreenData {
    /// The whole-page state while Today has nothing to show yet (the same `StateView` as every other page): loading,
    /// Plumb not answering (Reconnect Now), or a failure (Try Again). With rows already on screen it is nil and a notice
    /// shows over them instead, so what was loaded is never hidden. The still-checking and briefing sentences stay
    /// Today's own: this only replaces the cases that had no words of their own.
    @MainActor func pageState(actions: TodayScreenActions) -> StateView? {
        guard entries.isEmpty else { return nil }
        switch status {
        case .ready: return nil
        case .loading: return StateView.loading(ShellText.screen("screen.loading"))
        case .offline: return StateView.offline(reconnect: actions.retry)
        case let .failed(sentence): return StateView.failure(sentence, retry: actions.retry)
        }
    }
}

import Foundation
import PlumbClient
import PlumbDesign

/// One card of the briefing: a claim in plain words, where it is, and what it rests on.
struct BriefingCardData: Identifiable, Equatable {
    var id: String
    /// The claim.
    var title: String
    /// Where: the document, or the repository.
    var place: String
    /// The strongest evidence sentence, nil when there is none.
    var reason: String?
    var severity: DSSeverity?
    /// "The same claim may be out of date in 12 documents"; nil for one item.
    var stackLine: LocalizedStringResource?
    /// Developer register only: the finding kind and its state.
    var developerLine: String?
    /// Auto-resolved: struck through and fading where it stands.
    var isFading: Bool
    /// The plain choices the entry offers, for the right-click menu and VoiceOver's actions.
    var decisions: [ItemDecisionData] = []
    /// The words ⌘C and Copy put on the clipboard: the claim, where it is, and what it rests on.
    var copyText: String {
        let claim = title.isEmpty ? stackLine.map { String(localized: $0) } ?? "" : title
        return [claim, place, reason].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: "\n")
    }
    /// What VoiceOver says for the card: how serious, the claim, where, and why, in one breath.
    var spokenLabel: String {
        var parts: [String] = []
        if let severity { parts.append(severity.word) }
        if title.isEmpty {
            if let stackLine { parts.append(String(localized: stackLine)) }
        } else {
            parts.append(title)
            if let stackLine { parts.append(String(localized: stackLine)) }
        }
        parts.append(place)
        if let reason { parts.append(reason) }
        return parts.joined(separator: ", ")
    }
}

/// The focused view of one briefing entry: the shared item view's content, and where the entry sits in the handful.
struct BriefingFocusData: Equatable {
    var entryID: String
    /// "2 of 5".
    var position: LocalizedStringResource
    /// The claim, evidence and choices: the one item view (Components/ItemView).
    var item: ItemViewData
    var canStepBack: Bool
    var canStepForward: Bool
}

/// What Today says when the handful is done.
struct BriefingEndingData: Equatable {
    var title: LocalizedStringResource
    var resolvedLine: LocalizedStringResource?
}

/// Everything the briefing draws (design/ideas.today-redesign.md), as plain values.
struct BriefingData: Equatable {
    /// The opening sentence; never a number alone.
    var opening: LocalizedStringResource?
    /// A shown snapshot is being checked: no counts, "Checking…".
    var isChecking = false
    var checkingNote: LocalizedStringResource?
    var cards: [BriefingCardData] = []
    var waitingLine: LocalizedStringResource?
    var newCount = 0
    var newLine: LocalizedStringResource?
    var focus: BriefingFocusData?
    var ending: BriefingEndingData?
    var laterEmpty: LocalizedStringResource = ShellText.briefing("briefing.later.empty")
    var resolvedEmpty: LocalizedStringResource = ShellText.briefing("briefing.resolved.empty")
}

extension BriefingData {
    @MainActor
    init(model: TodayModel, triage: TriageController, isDeveloper: Bool, checkingRepoName: String?, locale: Locale = .current, timeZone: TimeZone = .current) {
        self.init()
        let context = model.viewDataContext
        let handful = model.handful
        let settling = model.isSettling || checkingRepoName != nil
        let place = model.repoID == nil
            ? String(localized: ShellText.briefing("briefing.place.all"))
            : model.repoFilterTitle
        isChecking = settling
        cards = handful.map {
            Self.card(
                $0, context: context, isDeveloper: isDeveloper, resolving: model.resolving,
                available: triage.actions(for: Array($0.items.prefix(TriageController.batchLimit)))
            )
        }
        if settling {
            let name = checkingRepoName ?? place
            opening = ShellText.briefing("briefing.opening.checking \(name)")
            checkingNote = ShellText.briefing("briefing.checking.note")
        } else {
            // The sidebar badge counts everything waiting; the Briefing shows the top few. When they differ the
            // opening names both ("Seven of the 12 things waiting need you first") instead of two unexplained numbers.
            let shownItems = handful.reduce(0) { $0 + $1.items.count }
            let total = shownItems + model.waitingCount
            opening = Self.opening(
                count: model.waitingCount > 0 ? shownItems : handful.count, total: total, place: place,
                now: model.clock.now(), locale: locale, timeZone: timeZone
            )
            if model.waitingCount > 0 {
                waitingLine = ShellText.briefing("briefing.waiting \(model.waitingCount)")
            }
            newCount = model.newCount
            if newCount > 0 { newLine = ShellText.briefing("briefing.new \(newCount)") }
        }
        if let open = model.openEntryID, let live = handful.first(where: { $0.id == open }) {
            focus = Self.focus(live, in: handful, model: model, triage: triage, context: context, isDeveloper: isDeveloper)
        }
        let complete = model.phase == .ready && !settling && model.checksIncomplete.isEmpty
        if handful.isEmpty, complete {
            let automatic = Int(model.summary?.resolvedWeek.automatic ?? 0)
            ending = BriefingEndingData(
                title: ShellText.briefing("briefing.ending.title"),
                resolvedLine: automatic > 0 ? ShellText.briefing("briefing.ending.resolved \(automatic)") : nil
            )
        }
    }

    // MARK: Words

    static func opening(count: Int, total: Int? = nil, place: String, now: Date, locale: Locale, timeZone: TimeZone) -> LocalizedStringResource {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timeZone
        let hour = calendar.component(.hour, from: now)
        let greeting = switch hour {
        case 5 ..< 12: String(localized: ShellText.briefing("briefing.greeting.morning"))
        case 12 ..< 18: String(localized: ShellText.briefing("briefing.greeting.afternoon"))
        default: String(localized: ShellText.briefing("briefing.greeting.evening"))
        }
        if let total, count > 0, total > count {
            if count == 1 { return ShellText.briefing("briefing.opening.one_of \(greeting) \(place) \(total)") }
            let formatter = NumberFormatter()
            formatter.numberStyle = .spellOut
            formatter.locale = locale
            let word = formatter.string(from: NSNumber(value: count)) ?? "\(count)"
            let sentenceCase = word.prefix(1).uppercased() + word.dropFirst()
            return ShellText.briefing("briefing.opening.many_of \(greeting) \(sentenceCase) \(place) \(total)")
        }
        switch count {
        case 0: return ShellText.briefing("briefing.opening.none \(greeting)")
        case 1: return ShellText.briefing("briefing.opening.one \(greeting) \(place)")
        default:
            let formatter = NumberFormatter()
            formatter.numberStyle = .spellOut
            formatter.locale = locale
            let word = formatter.string(from: NSNumber(value: count)) ?? "\(count)"
            let sentenceCase = word.prefix(1).uppercased() + word.dropFirst()
            return ShellText.briefing("briefing.opening.many \(greeting) \(sentenceCase) \(place)")
        }
    }

    private static func stackLine(_ live: LiveBriefingEntry) -> LocalizedStringResource? {
        guard live.isStack else { return nil }
        let count = live.items.count
        return switch live.items[0].kind {
        case .newDocument: ShellText.briefing("briefing.stack.new_docs \(count)")
        case .finding: ShellText.briefing("briefing.stack.claim \(count)")
        default: ShellText.briefing("briefing.stack.generic \(count)")
        }
    }

    // MARK: Cards

    static func card(
        _ live: LiveBriefingEntry, context: TodayViewDataBuilder.Context, isDeveloper: Bool, resolving: Set<String>, available: [TodayAction] = []
    ) -> BriefingCardData {
        let item = live.items[0]
        let place = live.isStack ? item.repoName : (item.subjectText ?? item.subject?.path ?? item.repoName)
        let developer = isDeveloper ? [item.kind.rawValue, item.label].compactMap { $0 }.joined(separator: " · ") : nil
        return BriefingCardData(
            id: live.id,
            title: live.entry.kind == .newDocument && live.isStack ? "" : item.title,
            place: place,
            reason: item.strongestEvidence?.text,
            severity: item.severity.map { DSSeverity($0) },
            stackLine: stackLine(live),
            developerLine: developer,
            isFading: live.items.allSatisfy { resolving.contains($0.itemID) },
            decisions: ItemChoice.decisions(available: available)
        )
    }

    // MARK: Focus

    @MainActor
    static func focus(
        _ live: LiveBriefingEntry,
        in handful: [LiveBriefingEntry],
        model: TodayModel,
        triage: TriageController,
        context: TodayViewDataBuilder.Context,
        isDeveloper: Bool
    ) -> BriefingFocusData {
        let item = live.items[0]
        let index = handful.firstIndex { $0.id == live.id } ?? 0
        let targets = Array(live.items.prefix(TriageController.batchLimit))
        let available = triage.actions(for: targets)
        let decisions = ItemChoice.decisions(available: available)
        let paths = live.items.compactMap { $0.subject?.path ?? $0.subjectText }
        var seen = Set<String>()
        let unique = paths.filter { seen.insert($0).inserted }
        let evidence = (item.evidence.isEmpty ? item.strongestEvidence.map { [$0] } ?? [] : item.evidence).map(TodayViewDataBuilder.evidence)
        let card = Self.card(live, context: context, isDeveloper: isDeveloper, resolving: model.resolving)
        let content = ItemViewData(
            id: live.id,
            title: card.title,
            severity: card.severity,
            stackLine: card.stackLine,
            place: card.place,
            places: live.isStack ? Array(unique.prefix(5)) : [],
            morePlaces: live.isStack && unique.count > 5 ? ShellText.briefing("briefing.focus.more \(unique.count - 5)") : nil,
            developerLine: card.developerLine,
            evidence: evidence,
            peeks: item.peeks.map(TodayViewDataBuilder.peek),
            decisions: decisions,
            otherActions: decisions.isEmpty ? TodayViewDataBuilder.actions(available) : [],
            canCopyForAgent: !decisions.isEmpty && available.contains(.fixPrompt),
            appliesLine: live.isStack ? ShellText.briefing("briefing.focus.applies \(targets.count)") : nil
        )
        return BriefingFocusData(
            entryID: live.id,
            position: ShellText.briefing("briefing.focus.position \(index + 1) \(handful.count)"),
            item: content,
            canStepBack: index > 0,
            canStepForward: index < handful.count - 1
        )
    }
}

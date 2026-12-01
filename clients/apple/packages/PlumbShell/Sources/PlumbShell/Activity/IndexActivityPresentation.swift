import Foundation
import PlumbClient

/// How one stage row looks: the glyph says the state without colour.
public enum IndexActivityGlyph: Equatable, Sendable {
    case done, running, waiting, failed
}

/// A time on a row: a running one counts up, a finished one is fixed.
public enum IndexActivityElapsed: Equatable, Sendable {
    case none
    case since(Date)
    case fixed(TimeInterval)
}

public struct IndexActivityStageRow: Identifiable, Equatable, Sendable {
    public let id: String
    public let glyph: IndexActivityGlyph
    public let title: String
    /// What the stage covers ("claims, links, findings"); shown while it runs when it has no count to show.
    public let detail: String?
    /// "2,171 commits" (done), "85 waiting" (waiting); nil otherwise. A running stage's count is `live`.
    public let count: String?
    /// The running stage's live line: "1,240 of 4,310 files", or "1,240 files so far" when the total is not known.
    public let live: String?
    /// A determinate bar while running with a known total, 0...1.
    public let fraction: Double?
    /// "About 2 minutes left", only once the rate is steady.
    public let eta: String?
    /// "Still working: checking main" when the count has not moved for 10 seconds, so a long step never looks frozen.
    public let stillWorking: String?
    public let elapsed: IndexActivityElapsed
    /// "Read history, done, 2,171 commits, 12 seconds": the whole row for VoiceOver.
    public let spoken: String
}

/// One line of the rolled-up log. A live line is still updating and shows the time since `at`, ticking.
public struct IndexActivityLogLine: Identifiable, Equatable, Sendable {
    public let id: String
    public let text: String
    public let at: Date
    public let live: Bool
}

/// What a repository's block says at the top.
public enum IndexActivityKind: Equatable, Sendable {
    case indexing, upToDate, notIndexed, paused, stopped, offline, needsRebuild, newerVersion
}

/// One repository's block of the popover.
public struct IndexActivitySection: Identifiable, Equatable, Sendable {
    public let id: String
    public let name: String
    /// True when more than one block is shown, so each says which repository it is.
    public let showsName: Bool
    public let kind: IndexActivityKind
    /// "Indexing", "Up to date", "Watching paused", "Indexing stopped".
    public let headline: String
    /// The line under the headline: why, or when it was last indexed.
    public let note: String?
    public let elapsed: IndexActivityElapsed
    public let stages: [IndexActivityStageRow]
    /// The log, oldest first (newest at the bottom, like a console).
    public let log: [IndexActivityLogLine]
    /// A first index or a full re-check: the stages may show inline instead of a slim bar.
    public let large: Bool
    /// The stage that is running now.
    public var running: IndexActivityStageRow? { stages.first { $0.glyph == .running } }
}

/// Turns the daemon's `index.activity` answer into what the popover shows (pure: the test and the snapshot use it).
public enum IndexActivityPresenter {
    /// A count that has not moved for this long reads "Still working".
    public static let stillWorkingAfter: TimeInterval = 10

    /// The blocks to show: every repository that is indexing; and the window's repository whatever it is doing (so
    /// "Up to date", paused and stopped have a block); in "All repositories" with nothing indexing, every repository.
    public static func sections(
        repos: [IndexActivityRepo], focus: String?, now: Date,
        remaining: (String, String) -> TimeInterval? = { _, _ in nil }
    ) -> [IndexActivitySection] {
        var chosen = repos.filter { $0.state == .indexing || $0.repoID == focus }
        if focus == nil, chosen.isEmpty { chosen = repos }
        // The window's repository first, then the others as the daemon listed them.
        chosen.sort { ($0.repoID == focus ? 0 : 1) < ($1.repoID == focus ? 0 : 1) }
        return chosen.map { section($0, showsName: chosen.count > 1, now: now, remaining: remaining) }
    }

    public static func section(
        _ repo: IndexActivityRepo, showsName: Bool, now: Date, remaining: (String, String) -> TimeInterval? = { _, _ in nil }
    ) -> IndexActivitySection {
        let kind = kind(of: repo)
        let log = repo.events.enumerated().map {
            IndexActivityLogLine(id: $0.element.id ?? "n\($0.offset)", text: $0.element.text, at: $0.element.at, live: $0.element.live ?? false)
        }
        let headline: String
        var note: String?
        var elapsed = IndexActivityElapsed.none
        switch kind {
        case .indexing:
            headline = text("activity.state.indexing")
            if let start = repo.startedAt { elapsed = .since(start) }
        case .upToDate:
            headline = text("activity.state.up_to_date")
            note = lastIndexed(repo, now: now)
        case .notIndexed:
            headline = text("activity.state.not_indexed")
        case .paused:
            headline = text("activity.state.paused")
            note = repo.reason
        case .stopped:
            headline = text("activity.state.stopped")
            note = repo.reason
        case .offline:
            headline = text("activity.state.offline")
            note = repo.reason
        case .needsRebuild:
            headline = text("activity.state.needs_rebuild")
            note = repo.reason
        case .newerVersion:
            headline = text("activity.state.newer_version")
            note = repo.reason
        }
        return IndexActivitySection(
            id: repo.repoID, name: repo.name, showsName: showsName, kind: kind, headline: headline, note: note,
            elapsed: elapsed,
            // Stages of a finished run are history, not status: an idle repository shows its summary, not a checklist.
            stages: kind == .indexing || kind == .stopped
                ? repo.stages.map { stage($0, now: now, eta: remaining(repo.repoID, $0.id)) } : [],
            log: log, large: repo.large ?? false
        )
    }

    static func kind(of repo: IndexActivityRepo) -> IndexActivityKind {
        switch repo.state {
        case .indexing: return .indexing
        case .paused: return .paused
        case .failed: return .stopped
        case .offline: return .offline
        case .needsUpgrade: return .needsRebuild
        case .newerVersion: return .newerVersion
        default: return repo.lastIndexedAt == nil && repo.startedAt == nil ? .notIndexed : .upToDate
        }
    }

    /// "Last indexed 2 minutes ago · took 3 min 12 s".
    static func lastIndexed(_ repo: IndexActivityRepo, now: Date) -> String? {
        guard let last = repo.lastIndexedAt else { return nil }
        var parts = [String(localized: ShellText.activity("activity.idle.last \(relative(last, now: now))"))]
        if let start = repo.startedAt, let end = repo.finishedAt, end >= start {
            parts.append(String(localized: ShellText.activity("activity.idle.took \(duration(end.timeIntervalSince(start)))")))
        }
        return parts.joined(separator: " · ")
    }

    static func stage(_ stage: IndexActivityStage, now: Date = .now, eta: TimeInterval? = nil) -> IndexActivityStageRow {
        let glyph: IndexActivityGlyph = switch stage.status {
        case .done: .done
        case .running: .running
        case .failed: .failed
        default: .waiting
        }
        let elapsed: IndexActivityElapsed
        switch glyph {
        case .waiting: elapsed = .none
        case .running:
            elapsed = stage.startedAt.map { .since($0) } ?? .none
        case .done, .failed:
            if let start = stage.startedAt, let end = stage.finishedAt { elapsed = .fixed(max(0, end.timeIntervalSince(start))) } else { elapsed = .none }
        }
        let count = glyph == .running ? nil : countText(stage, glyph: glyph)
        let live = glyph == .running ? liveText(stage) : nil
        let fraction: Double? = glyph == .running && stage.total > 0 ? min(1, Double(stage.done) / Double(stage.total)) : nil
        let stalled = glyph == .running && now.timeIntervalSince(stage.movedAt ?? stage.startedAt ?? now) > stillWorkingAfter
        let still = stalled ? String(localized: ShellText.activity("activity.still_working \(lowercasedFirst(stage.title))")) : nil
        let etaText = glyph == .running && !stalled ? eta.flatMap(etaText) : nil
        var spoken = [stage.title, text(statusKey(glyph))]
        if let count { spoken.append(count) }
        if let live { spoken.append(live) }
        if let etaText { spoken.append(etaText) }
        if let still { spoken.append(still) }
        if case let .fixed(seconds) = elapsed { spoken.append(duration(seconds, style: .wide)) }
        return IndexActivityStageRow(
            id: stage.id, glyph: glyph, title: stage.title, detail: glyph == .running ? stage.detail : nil,
            count: count, live: live, fraction: fraction, eta: etaText, stillWorking: still, elapsed: elapsed,
            spoken: spoken.joined(separator: ", ")
        )
    }

    /// "1,240 of 4,310 files", "1,240 files so far", nil when the stage has no number yet.
    static func liveText(_ stage: IndexActivityStage) -> String? {
        if stage.total > 0 {
            let word = unitWord(stage.unit, count: stage.total)
            return String(localized: ShellText.activity("activity.progress.of \(stage.done.formatted()) \(stage.total.formatted()) \(word)"))
        }
        guard stage.done > 0 else { return nil }
        let word = unitWord(stage.unit, count: stage.done)
        return String(localized: ShellText.activity("activity.progress.so_far \(stage.done.formatted()) \(word)"))
    }

    /// "About 2 minutes left"; under a minute "Less than a minute left"; nothing for a time that is not worth saying.
    static func etaText(_ seconds: TimeInterval) -> String? {
        guard seconds.isFinite, seconds > 5, seconds < 6 * 3600 else { return nil }
        if seconds < 60 { return text("activity.eta.under_minute") }
        let minutes = Int((seconds / 60).rounded())
        let span = minutes >= 90
            ? Duration.seconds((minutes / 30) * 30 * 60).formatted(.units(allowed: [.hours, .minutes], width: .wide))
            : Duration.seconds(minutes * 60).formatted(.units(allowed: [.minutes], width: .wide))
        return String(localized: ShellText.activity("activity.eta \(span)"))
    }

    private static func lowercasedFirst(_ s: String) -> String {
        s.prefix(1).lowercased() + s.dropFirst()
    }

    /// The unit as a word for a count: "file" or "files" for known units, the daemon's own word for an unknown one.
    static func unitWord(_ unit: String?, count: Int64) -> String {
        let one = count == 1
        switch unit {
        case "commits": return String(localized: one ? ShellText.activity("activity.word.commit") : ShellText.activity("activity.word.commits"))
        case "documents": return String(localized: one ? ShellText.activity("activity.word.document") : ShellText.activity("activity.word.documents"))
        case "files": return String(localized: one ? ShellText.activity("activity.word.file") : ShellText.activity("activity.word.files"))
        case "checks": return String(localized: one ? ShellText.activity("activity.word.check") : ShellText.activity("activity.word.checks"))
        case let other?: return other
        case nil: return ""
        }
    }

    private static func statusKey(_ glyph: IndexActivityGlyph) -> String {
        switch glyph {
        case .done: "activity.status.done"
        case .running: "activity.status.running"
        case .waiting: "activity.status.waiting"
        case .failed: "activity.status.failed"
        }
    }

    /// "2,171 commits" (done), "412 of 2,300" (running with a total), "85 waiting" (waiting), nothing when there is no number.
    static func countText(_ stage: IndexActivityStage, glyph: IndexActivityGlyph) -> String? {
        switch glyph {
        case .waiting:
            return stage.count > 0 ? String(localized: ShellText.activity("activity.count.waiting \(Int(clamping: stage.count))")) : nil
        case .running:
            if stage.total > 0 {
                return String(localized: ShellText.activity("activity.count.of \(stage.done.formatted()) \(stage.total.formatted())"))
            }
            return stage.done > 0 ? unitCount(stage.done, unit: stage.unit) : nil
        case .done, .failed:
            return stage.count > 0 ? unitCount(stage.count, unit: stage.unit) : nil
        }
    }

    /// "2,171 commits"; a unit the app has no words for is shown as the daemon sent it (it is plain words already).
    static func unitCount(_ n: Int64, unit: String?) -> String {
        let count = Int(clamping: n)
        switch unit {
        case "commits": return String(localized: ShellText.activity("activity.unit.commits \(count)"))
        case "documents": return String(localized: ShellText.activity("activity.unit.documents \(count)"))
        case "files": return String(localized: ShellText.activity("activity.unit.files \(count)"))
        case "checks": return String(localized: ShellText.activity("activity.unit.checks \(count)"))
        case let other?: return "\(n.formatted()) \(other)"
        case nil: return n.formatted()
        }
    }

    // MARK: Formatting

    /// "12 s", "1 m 40 s", "2 h 3 m" (narrow, locale-aware); under a second reads "0 s".
    public static func duration(_ seconds: TimeInterval, style: Duration.UnitsFormatStyle.UnitWidth = .narrow) -> String {
        Duration.seconds(Int(seconds.rounded())).formatted(.units(allowed: [.hours, .minutes, .seconds], width: style, maximumUnitCount: 2))
    }

    /// A run that has gone on a day or more says the day it began: "since 23 Oct" (the year only when it is not this
    /// year). Shorter runs count up in minutes and hours. `isDate` tells the caller which words to speak.
    public static func runningTime(since start: Date, now: Date) -> (text: String, isDate: Bool) {
        let elapsed = max(0, now.timeIntervalSince(start))
        guard elapsed >= 86_400 else { return (duration(elapsed), false) }
        let sameYear = Calendar.current.isDate(start, equalTo: now, toGranularity: .year)
        let day = start.formatted(sameYear ? .dateTime.day().month(.abbreviated) : .dateTime.day().month(.abbreviated).year())
        return (String(localized: ShellText.activity("activity.since \(day)")), true)
    }

    /// "2 minutes ago"; under a minute reads "just now".
    public static func relative(_ date: Date, now: Date) -> String {
        if now.timeIntervalSince(date) < 60 { return text("activity.idle.just_now") }
        let formatter = RelativeDateTimeFormatter()
        formatter.unitsStyle = .full
        return formatter.localizedString(for: date, relativeTo: now)
    }

    private static func text(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.activity(key))
    }

    private static func text(_ key: String) -> String {
        String(localized: ShellText.activity(String.LocalizationValue(key)))
    }
}

extension ShellText {
    /// The table of `Resources/Activity.xcstrings`.
    static func activity(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: "Activity")
    }
}

/// Holds the last meaningful value for a short grace, so a line that goes blank for a moment between two steps (one
/// tier done, the next not yet started) stays on screen instead of flashing. Pure: no clock, no animation, so Reduce
/// Motion changes nothing. The caller passes the time.
public struct IndexActivityHold<Value: Equatable & Sendable>: Sendable {
    /// About a second: long enough to bridge the gap between two steps, short enough that a real end shows at once.
    public static var defaultGrace: TimeInterval { 1 }

    private var last: (value: Value, at: Date)?

    public init() {}

    /// What to show now: `current` when there is one, else the last value while it is younger than `grace`, else nil.
    @discardableResult
    public mutating func resolve(_ current: Value?, now: Date, grace: TimeInterval = IndexActivityHold.defaultGrace) -> Value? {
        if let current {
            last = (current, now)
            return current
        }
        guard let last, now.timeIntervalSince(last.at) < grace else {
            last = nil
            return nil
        }
        return last.value
    }

    /// True while a held value is still on screen in place of a missing one (so the clock must tick once more to drop it).
    public var isHolding: Bool { last != nil }
}

extension IndexActivityPresenter {
    /// How often the times on screen must redraw: every second while a shown time has seconds in it (under an hour), once a
    /// minute for longer runs (the text has no seconds), and nil when no time is shown, so nothing ticks while nothing runs.
    public static func tickInterval(sections: [IndexActivitySection], now: Date, holding: Bool = false) -> TimeInterval? {
        var interval: TimeInterval? = holding ? 1 : nil
        func note(_ elapsed: IndexActivityElapsed, now: Date) {
            guard case let .since(start) = elapsed else { return }
            let seconds = now.timeIntervalSince(start) < 3600
            interval = min(interval ?? .infinity, seconds ? 1 : 60)
        }
        for section in sections where section.kind == .indexing {
            note(section.elapsed, now: now)
            for stage in section.stages { note(stage.elapsed, now: now) }
            for line in section.log where line.live { note(.since(line.at), now: now) }
        }
        return interval
    }
}

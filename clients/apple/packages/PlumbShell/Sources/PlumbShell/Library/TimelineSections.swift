import Foundation
import PlumbClient

/// One line of a Timeline day group: an entry's own line, or one document it touched.
enum TimelineLine: Identifiable, Equatable {
    case entry(TimelineEntry)
    case doc(entryID: String, change: TimelineDocChange)

    var id: String {
        switch self {
        case let .entry(entry): "e:\(entry.entryID)"
        case let .doc(entryID, change): "d:\(entryID):\(change.docUID)"
        }
    }
}

/// A day group of the Timeline (APP_DESIGN 4.5.12): the working tree first, then one group per local day, newest
/// first.
struct TimelineSection: Identifiable, Equatable {
    enum Kind: Equatable {
        case workingTree
        /// The start of the local day.
        case day(Date)
    }

    let kind: Kind
    let lines: [TimelineLine]

    var id: String {
        switch kind {
        case .workingTree: "working-tree"
        case let .day(date): "day:\(date.timeIntervalSince1970)"
        }
    }

    /// How the day is named: today and yesterday by word, the rest by a date the view formats.
    enum Relative: Equatable {
        case today, yesterday
    }

    func relative(now: Date, calendar: Calendar) -> Relative? {
        guard case let .day(date) = kind else { return nil }
        if calendar.isDate(date, inSameDayAs: now) {
            return .today
        }
        if let yesterday = calendar.date(byAdding: .day, value: -1, to: now), calendar.isDate(date, inSameDayAs: yesterday) {
            return .yesterday
        }
        return nil
    }
}

enum TimelineSections {
    static let workingTreeKind = "working_tree"

    /// Groups entries (newest first, as the daemon sends them). A clean working tree (no documents changed) has no
    /// group. An entry kind this client does not know is a line like any other (S54).
    static func build(_ entries: [TimelineEntry], calendar: Calendar) -> [TimelineSection] {
        var sections: [TimelineSection] = []
        let workingTree = entries.filter { $0.kind == workingTreeKind && !$0.docs.isEmpty }
        if !workingTree.isEmpty {
            sections.append(TimelineSection(kind: .workingTree, lines: workingTree.flatMap(lines)))
        }
        var order: [Date] = []
        var byDay: [Date: [TimelineEntry]] = [:]
        for entry in entries where entry.kind != workingTreeKind {
            let day = calendar.startOfDay(for: entry.at)
            if byDay[day] == nil {
                order.append(day)
            }
            byDay[day, default: []].append(entry)
        }
        for day in order.sorted(by: >) {
            sections.append(TimelineSection(kind: .day(day), lines: (byDay[day] ?? []).flatMap(lines)))
        }
        return sections
    }

    /// Adds an older page to groups already built (TML-02): only the new entries are grouped, and a day that continues
    /// across the page boundary takes the new lines. The working tree only ever comes with the first page.
    static func append(to sections: [TimelineSection], entries: ArraySlice<TimelineEntry>, calendar: Calendar) -> [TimelineSection] {
        var result = sections
        for entry in entries where entry.kind != workingTreeKind {
            let day = calendar.startOfDay(for: entry.at)
            if let last = result.last, case let .day(lastDay) = last.kind, lastDay == day {
                result[result.count - 1] = TimelineSection(kind: .day(day), lines: last.lines + lines(entry))
            } else {
                result.append(TimelineSection(kind: .day(day), lines: lines(entry)))
            }
        }
        return result
    }

    /// The working tree's group header says what it is, so its lines are the documents alone.
    private static func lines(_ entry: TimelineEntry) -> [TimelineLine] {
        let docs = entry.docs.map { TimelineLine.doc(entryID: entry.entryID, change: $0) }
        return entry.kind == workingTreeKind ? docs : [.entry(entry)] + docs
    }
}

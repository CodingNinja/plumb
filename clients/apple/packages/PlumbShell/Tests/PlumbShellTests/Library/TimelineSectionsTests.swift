import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

private typealias F = LibraryFixtures

@Suite("Timeline day groups")
struct TimelineSectionsTests {
    private var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC") ?? .gmt
        return calendar
    }

    private func date(_ day: Int, _ hour: Int) -> Date {
        calendar.date(from: DateComponents(year: 2026, month: 11, day: day, hour: hour)) ?? .distantPast
    }

    @Test("the working tree comes first, then days newest first; each entry is followed by its documents")
    func grouping() {
        let entries = [
            F.entry("wt", kind: "working_tree", at: date(26, 12), docs: [F.change("TRIM.md")]),
            F.entry("c3", at: date(26, 9), docs: [F.change("a.md", .added), F.change("b.md")]),
            F.entry("c2", at: date(25, 16)),
            F.entry("c1", at: date(25, 8), docs: [F.change("c.md", .deleted)]),
        ]
        let sections = TimelineSections.build(entries, calendar: calendar)
        #expect(sections.map(\.kind) == [.workingTree, .day(date(26, 0)), .day(date(25, 0))])
        #expect(sections[0].lines.map(\.id) == ["d:wt:d_TRIM.md"], "the group header names the working tree; no entry line")
        #expect(sections[1].lines.map(\.id) == ["e:c3", "d:c3:d_a.md", "d:c3:d_b.md"])
        #expect(sections[2].lines.map(\.id) == ["e:c2", "e:c1", "d:c1:d_c.md"])
    }

    @Test("a clean working tree has no group")
    func cleanWorkingTree() {
        let sections = TimelineSections.build([F.entry("wt", kind: "working_tree", at: date(26, 12))], calendar: calendar)
        #expect(sections.isEmpty)
    }

    @Test("a kind this client does not know is a line like any other")
    func unknownKind() {
        let sections = TimelineSections.build([F.entry("s1", kind: "agent_session", at: date(26, 9))], calendar: calendar)
        #expect(sections.count == 1)
        #expect(sections[0].lines.map(\.id) == ["e:s1"])
    }

    @Test("a day is named Today or Yesterday relative to now, else by its date")
    func relativeNames() {
        let sections = TimelineSections.build([F.entry("a", at: date(26, 9)), F.entry("b", at: date(25, 9)), F.entry("c", at: date(20, 9))], calendar: calendar)
        let now = date(26, 18)
        #expect(sections.map { $0.relative(now: now, calendar: calendar) } == [.today, .yesterday, nil])
    }
}

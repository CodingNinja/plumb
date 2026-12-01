import Foundation
@testable import PlumbShell
import Testing

/// The elapsed time on an indexing row (fp-23b): minutes and hours under a day, the day it began from a day on.
@Suite("Index activity elapsed time")
@MainActor
struct IndexActivityElapsedTests {
    private let now = Date(timeIntervalSince1970: 1_800_000_000)

    @Test("under a day the run counts minutes and hours; 59 min and 23 h stay as a duration")
    func underADay() {
        let fiftyNineMinutes = ElapsedText(.since(now.addingTimeInterval(-59 * 60)), now: now)
        let twentyThreeHours = ElapsedText(.since(now.addingTimeInterval(-23 * 3600)), now: now)
        #expect(fiftyNineMinutes.text == IndexActivityPresenter.duration(59 * 60))
        #expect(twentyThreeHours.text == IndexActivityPresenter.duration(23 * 3600))
        #expect(twentyThreeHours.spoken?.hasPrefix("Running ") == true)
        #expect(twentyThreeHours.spoken?.contains("since") == false)
    }

    @Test("a day or more says the day it began: 25 h and 849 h read 'since <day>', spoken as 'Running since <day>'")
    func aDayOrMore() {
        let start25 = now.addingTimeInterval(-25 * 3600)
        let start849 = now.addingTimeInterval(-849 * 3600)
        let day25 = ElapsedText(.since(start25), now: now)
        let day849 = ElapsedText(.since(start849), now: now)
        let sameYear = Calendar.current.isDate(start849, equalTo: now, toGranularity: .year)
        let dayWords = start849.formatted(sameYear ? .dateTime.day().month(.abbreviated) : .dateTime.day().month(.abbreviated).year())
        #expect(day25.text?.hasPrefix("since ") == true)
        #expect(day849.text == "since \(dayWords)")
        #expect(day849.text?.contains("849") == false)
        #expect(day849.spoken?.hasPrefix("Running since ") == true)
    }

    @Test("a run started 35 days ago reads 'since' its start day, the year added only when it is not this year")
    func thirtyFiveDays() {
        let start = now.addingTimeInterval(-35 * 86_400)
        let text = IndexActivityPresenter.runningTime(since: start, now: now).text
        let sameYear = Calendar.current.isDate(start, equalTo: now, toGranularity: .year)
        let expected = start.formatted(sameYear ? .dateTime.day().month(.abbreviated) : .dateTime.day().month(.abbreviated).year())
        #expect(text == "since \(expected)")
    }

    @Test("a live log line past a day says 'since <day>' on screen and 'Running since <day>' for VoiceOver, never hours")
    func liveLogLine() {
        let start = now.addingTimeInterval(-849 * 3600)
        let line = ElapsedText.liveLine("Checking main", since: start, now: now)
        let shown = ElapsedText(.since(start), now: now)
        #expect(line.visible == "Checking main · \(shown.text ?? "")")
        #expect(line.spoken == "Checking main, \(shown.spoken ?? "")")
        #expect(line.visible.contains("since ") && line.spoken.contains("Running since "))
        #expect(line.visible.contains("849") == false)
        #expect(line.spoken.contains("849") == false)
    }

    @Test("an unknown start shows no time at all")
    func unknownStart() {
        let none = ElapsedText(.none, now: now)
        #expect(none.text == nil)
        #expect(none.spoken == nil)
    }
}

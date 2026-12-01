import Foundation
import PlumbCore
@testable import PlumbShell
import Testing

@Suite("ShellLaunchOptions.parse")
struct ShellLaunchOptionsTests {
    private let exe = "/Applications/Plumb.app/Contents/MacOS/Plumb"

    @Test func noArgumentsGiveDefaults() {
        let options = ShellLaunchOptions.parse(arguments: [exe])
        #expect(options == ShellLaunchOptions())
        #expect(options.clock is SystemClock)
    }

    @Test func everyOptionIsRead() throws {
        let options = ShellLaunchOptions.parse(arguments: [
            exe,
            "-PlumbSocket", "/tmp/plumb-ab/run/plumb.sock",
            "-PlumbFixedClock", "2026-11-13T09:00:00Z",
            "-PlumbOpenRoute", "plumb://repo/telltale/doc/docs/a.md#setup",
            "-PlumbSimulateQuickNav", "YES",
        ])
        #expect(options.socketPath == "/tmp/plumb-ab/run/plumb.sock")
        let instant = try #require(options.fixedClockInstant)
        #expect(instant == Date(timeIntervalSince1970: 1_794_560_400))
        #expect(options.clock.now() == instant)
        #expect(options.openRoute?.absoluteString == "plumb://repo/telltale/doc/docs/a.md#setup")
        #if DEBUG
            #expect(options.simulateQuickNav)
        #else
            #expect(!options.simulateQuickNav)
        #endif
        #expect(options.issues.isEmpty)
    }

    @Test func unknownArgumentsAreIgnored() {
        let options = ShellLaunchOptions.parse(arguments: [
            exe,
            "-NSDocumentRevisionsDebugMode",
            "YES",
            "-ApplePersistenceIgnoreState",
            "YES",
            "-PlumbSocket",
            "/s"
        ])
        #expect(options.socketPath == "/s")
        #expect(options.issues.isEmpty)
    }

    @Test func theExecutableIsNeverAnOption() {
        let options = ShellLaunchOptions.parse(arguments: ["-PlumbSocket", "/s"])
        #expect(options.socketPath == nil)
    }

    @Test func aLaterRepeatWins() {
        let options = ShellLaunchOptions.parse(arguments: [exe, "-PlumbSocket", "/a", "-PlumbSocket", "/b"])
        #expect(options.socketPath == "/b")
    }

    @Test func missingValuesAreReported() {
        let options = ShellLaunchOptions.parse(arguments: [exe, "-PlumbSocket", "-PlumbFixedClock"])
        #expect(options.socketPath == nil)
        #expect(options.fixedClockInstant == nil)
        #expect(options.issues == [
            .init(argument: "-PlumbSocket", value: nil, problem: .missingValue),
            .init(argument: "-PlumbFixedClock", value: nil, problem: .missingValue),
        ])
    }

    @Test func badValuesAreDroppedAndReported() {
        let options = ShellLaunchOptions.parse(arguments: [
            exe,
            "-PlumbFixedClock", "yesterday",
            "-PlumbOpenRoute", "https://example.com/x",
            "-PlumbSimulateQuickNav", "maybe",
        ])
        #expect(options.fixedClockInstant == nil)
        #expect(options.openRoute == nil)
        #expect(!options.simulateQuickNav)
        #expect(options.issues.map(\.problem) == [.notISO8601, .notPlumbURL, .notBoolean])
        #expect(options.issues.map(\.value) == ["yesterday", "https://example.com/x", "maybe"])
    }

    @Test(arguments: [("YES", true), ("yes", true), ("true", true), ("1", true), ("NO", false), ("false", false), ("0", false)])
    func quickNavAcceptsUserDefaultsBooleans(value: String, expected: Bool) {
        let options = ShellLaunchOptions.parse(arguments: [exe, "-PlumbSimulateQuickNav", value])
        #expect(options.issues.isEmpty)
        #if DEBUG
            #expect(options.simulateQuickNav == expected)
        #else
            #expect(!options.simulateQuickNav)
        #endif
    }
}

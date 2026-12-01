import Foundation
import PlumbCore

/// The shell's launch arguments, in the `-Name value` form of `UserDefaults`' argument domain
/// (decisions/m7a-01-launch-options.md). Parsing never fails the launch: a bad value is dropped and reported in
/// `issues` for the host to log.
public struct ShellLaunchOptions: Hashable, Sendable {
    /// `-PlumbSocket <path>`: plumbd's Unix socket; nil means PlumbClient's standard path.
    public var socketPath: String?
    /// `-PlumbFixedClock <iso8601>`: freeze the clock (deterministic runs and screenshots).
    public var fixedClockInstant: Date?
    /// `-PlumbOpenRoute <plumb:// url>`: open this link once the first window is up.
    public var openRoute: URL?
    /// `-PlumbSimulateQuickNav YES` (Debug builds only): treat VoiceOver quick nav as on, so UI tests can check that
    /// single-letter triage keys go inert. Always false in Release.
    public var simulateQuickNav: Bool
    /// Arguments that named a shell option but carried no usable value.
    public var issues: [Issue]

    public struct Issue: Hashable, Sendable {
        public var argument: String
        public var value: String?
        public var problem: Problem

        public init(argument: String, value: String?, problem: Problem) {
            self.argument = argument
            self.value = value
            self.problem = problem
        }
    }

    public enum Problem: Hashable, Sendable {
        case missingValue
        case notISO8601
        case notPlumbURL
        case notBoolean
    }

    public enum Argument {
        public static let socket = "-PlumbSocket"
        public static let fixedClock = "-PlumbFixedClock"
        public static let openRoute = "-PlumbOpenRoute"
        public static let simulateQuickNav = "-PlumbSimulateQuickNav"
    }

    public init(socketPath: String? = nil, fixedClockInstant: Date? = nil, openRoute: URL? = nil, simulateQuickNav: Bool = false, issues: [Issue] = []) {
        self.socketPath = socketPath
        self.fixedClockInstant = fixedClockInstant
        self.openRoute = openRoute
        self.simulateQuickNav = simulateQuickNav
        self.issues = issues
    }

    /// The clock every model uses (S14): fixed when `-PlumbFixedClock` was given, else the system clock.
    public var clock: any PlumbClock {
        fixedClockInstant.map { FixedClock($0) } ?? SystemClock()
    }

    /// Parses `arguments` (normally `ProcessInfo.processInfo.arguments`; the first element, the executable, is
    /// skipped). Unknown arguments are ignored: AppKit and Xcode add their own. A later repeat of an option wins.
    public static func parse(arguments: [String]) -> ShellLaunchOptions {
        var options = ShellLaunchOptions()
        let args = Array(arguments.dropFirst())
        var index = 0
        while index < args.count {
            let name = args[index]
            guard [Argument.socket, Argument.fixedClock, Argument.openRoute, Argument.simulateQuickNav].contains(name) else {
                index += 1
                continue
            }
            let value = index + 1 < args.count && !args[index + 1].hasPrefix("-") ? args[index + 1] : nil
            index += value == nil ? 1 : 2
            guard let value, !value.isEmpty else {
                options.issues.append(Issue(argument: name, value: nil, problem: .missingValue))
                continue
            }
            options.apply(name, value)
        }
        return options
    }

    private mutating func apply(_ name: String, _ value: String) {
        switch name {
        case Argument.socket:
            socketPath = value
        case Argument.fixedClock:
            if let date = try? Date(value, strategy: .iso8601) {
                fixedClockInstant = date
            } else {
                issues.append(Issue(argument: name, value: value, problem: .notISO8601))
            }
        case Argument.openRoute:
            if let url = URL(string: value), url.scheme == "plumb" {
                openRoute = url
            } else {
                issues.append(Issue(argument: name, value: value, problem: .notPlumbURL))
            }
        default:
            guard let flag = Self.boolean(value) else {
                issues.append(Issue(argument: name, value: value, problem: .notBoolean))
                return
            }
            #if DEBUG
                simulateQuickNav = flag
            #else
                _ = flag
            #endif
        }
    }

    /// The spellings `UserDefaults.bool(forKey:)` accepts from the argument domain.
    private static func boolean(_ value: String) -> Bool? {
        switch value.lowercased() {
        case "yes", "true", "1": true
        case "no", "false", "0": false
        default: nil
        }
    }
}

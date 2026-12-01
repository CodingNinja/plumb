import Foundation
import Observation

/// Where the command-line tool stands, as the Agents pane reports it.
enum CommandLineState: Equatable, Sendable {
    /// The links in `~/.local/bin` point at this copy of Plumb.
    case installed
    /// Nothing is linked yet.
    case notInstalled
    /// A link exists but points at another copy of Plumb (an older or moved app), or a real file is in the way.
    case elsewhere(String)
    /// This build has no tool inside it (a development build), so there is nothing to link.
    case toolMissing
}

/// Who put a link in the command-line folder, judged by where it points.
enum LinkOwner: Equatable, Sendable {
    /// It points into this copy's own Helpers folder: Remove may take it away.
    case thisCopy
    /// It points into another Plumb app (the path of that app): only that copy may remove it.
    case otherCopy(app: String)
    /// A real file, or a link to something that isn't Plumb: never touched.
    case notPlumb
}

/// What Remove did with one link.
enum CommandLineRemoval: Equatable, Sendable {
    case removed(name: String)
    case keptOtherCopy(link: String, app: String)
    case keptNotPlumb(link: String)
    case couldNotRemove(link: String)
}

/// The command-line tool's install state and the two actions, with the folders injectable so tests use a temp home.
/// Nothing here runs at launch: only the buttons call `install()` and `uninstall()`.
@MainActor
@Observable
final class AgentsCommandLineModel {
    static let linkNames = ["plumb", "plumb-hook"]

    private(set) var state: CommandLineState = .notInstalled
    private(set) var isWorking = false
    /// What the last install or uninstall said, in plain words (the tool's own output on install).
    private(set) var message: String?
    private(set) var failed = false

    let home: URL
    let helpers: URL
    private let run: @Sendable (URL, [String]) async -> (status: Int32, output: String)

    init(home: URL = FileManager.default.homeDirectoryForCurrentUser,
         helpers: URL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers"),
         run: @escaping @Sendable (URL, [String]) async -> (status: Int32, output: String) = AgentsCommandLineModel.runProcess) {
        self.home = home
        self.helpers = helpers
        self.run = run
        refresh()
    }

    var binDirectory: URL { home.appendingPathComponent(".local/bin") }
    var plumbPath: String { "~/.local/bin/plumb" }

    func refresh() {
        let fm = FileManager.default
        guard fm.isExecutableFile(atPath: helpers.appendingPathComponent("plumb").path) else {
            state = .toolMissing
            return
        }
        var missing = false
        for name in Self.linkNames where fm.fileExists(atPath: helpers.appendingPathComponent(name).path) {
            let link = binDirectory.appendingPathComponent(name)
            guard let attrs = try? fm.attributesOfItem(atPath: link.path) else { missing = true; continue }
            guard attrs[.type] as? FileAttributeType == .typeSymbolicLink,
                  let target = try? fm.destinationOfSymbolicLink(atPath: link.path) else {
                state = .elsewhere(link.path)
                return
            }
            if target != helpers.appendingPathComponent(name).path {
                state = .elsewhere(link.path)
                return
            }
        }
        state = missing ? .notInstalled : .installed
    }

    func install() async {
        guard !isWorking else { return }
        isWorking = true
        defer { isWorking = false }
        let result = await run(helpers.appendingPathComponent("plumb"), ["install"])
        failed = result.status != 0
        message = result.output.trimmingCharacters(in: .whitespacesAndNewlines)
        refresh()
    }

    /// Removes only the links that point into THIS copy's own Helpers folder. A link into another copy of Plumb
    /// (say `/Applications/Plumb.app` while a development build is running), a real file, or a link to anything
    /// else is left where it is, and the message says which and why (finish-plan fp-02).
    @discardableResult
    func uninstall() -> [CommandLineRemoval] {
        let fm = FileManager.default
        var outcomes: [CommandLineRemoval] = []
        for name in Self.linkNames {
            let link = binDirectory.appendingPathComponent(name)
            guard let attrs = try? fm.attributesOfItem(atPath: link.path) else { continue }
            guard attrs[.type] as? FileAttributeType == .typeSymbolicLink,
                  let target = try? fm.destinationOfSymbolicLink(atPath: link.path) else {
                outcomes.append(.keptNotPlumb(link: link.path))
                continue
            }
            switch Self.owner(ofLinkTarget: target, in: binDirectory, helpers: helpers) {
            case .thisCopy:
                do {
                    try fm.removeItem(at: link)
                    outcomes.append(.removed(name: name))
                } catch {
                    outcomes.append(.couldNotRemove(link: link.path))
                }
            case .otherCopy(let app):
                outcomes.append(.keptOtherCopy(link: link.path, app: app))
            case .notPlumb:
                outcomes.append(.keptNotPlumb(link: link.path))
            }
        }
        failed = outcomes.contains { if case .couldNotRemove = $0 { true } else { false } }
        message = describe(outcomes)
        refresh()
        return outcomes
    }

    /// Who a link's target belongs to. A relative target is read from the link's own folder; both sides have their
    /// symbolic links resolved so `/var` and `/private/var`, or a moved-then-linked folder, compare the same.
    nonisolated static func owner(ofLinkTarget target: String, in linkDirectory: URL, helpers: URL) -> LinkOwner {
        let targetURL = (target.hasPrefix("/") ? URL(fileURLWithPath: target)
                                                 : linkDirectory.appendingPathComponent(target)).standardizedFileURL
        let folder = targetURL.deletingLastPathComponent().resolvingSymlinksInPath().standardizedFileURL.path
        let own = helpers.resolvingSymlinksInPath().standardizedFileURL.path
        if folder == own || folder.hasPrefix(own + "/") { return .thisCopy }
        let path = targetURL.path
        if let marker = path.range(of: ".app/Contents/Helpers/") {
            return .otherCopy(app: String(path[..<marker.lowerBound]) + ".app")
        }
        return .notPlumb
    }

    /// One plain sentence per link, in the order they were looked at.
    private func describe(_ outcomes: [CommandLineRemoval]) -> String {
        guard !outcomes.isEmpty else { return String(localized: ShellText.cli("settings.cli.msg.nothingToRemove")) }
        var sentences: [String] = []
        let removed = outcomes.compactMap { if case .removed(let name) = $0 { name } else { nil } }
        if !removed.isEmpty {
            sentences.append(String(localized: ShellText.cli("settings.cli.msg.removed \(removed.joined(separator: ", "))")))
        }
        for outcome in outcomes {
            switch outcome {
            case .removed: continue
            case .keptOtherCopy(let link, let app):
                sentences.append(String(localized: ShellText.cli("settings.cli.msg.otherCopy \(shortPath(link)) \(shortPath(app))")))
            case .keptNotPlumb(let link):
                sentences.append(String(localized: ShellText.cli("settings.cli.msg.leftAlone \(shortPath(link))")))
            case .couldNotRemove(let link):
                sentences.append(String(localized: ShellText.cli("settings.cli.msg.removeFailed \(shortPath(link))")))
            }
        }
        return sentences.joined(separator: " ")
    }

    /// A path inside the home folder written as `~/...`, the way the pane already names `~/.local/bin`.
    private func shortPath(_ path: String) -> String {
        let root = home.standardizedFileURL.path
        return path.hasPrefix(root + "/") ? "~" + path.dropFirst(root.count) : path
    }

    nonisolated static func runProcess(_ exe: URL, _ args: [String]) async -> (status: Int32, output: String) {
        await withCheckedContinuation { cont in
            DispatchQueue.global(qos: .userInitiated).async {
                let p = Process()
                p.executableURL = exe
                p.arguments = args
                let pipe = Pipe()
                p.standardOutput = pipe
                p.standardError = pipe
                do { try p.run() } catch {
                    cont.resume(returning: (1, error.localizedDescription)); return
                }
                let data = pipe.fileHandleForReading.readDataToEndOfFile()
                p.waitUntilExit()
                cont.resume(returning: (p.terminationStatus, String(decoding: data, as: UTF8.self)))
            }
        }
    }
}

/// The copy-and-paste connection snippets of APP_DESIGN §12.10, nothing is written for the user.
enum AgentSnippets {
    static let claudeCode = "claude mcp add --scope user plumb -- ~/.local/bin/plumb mcp --repo auto --tools core"
    static let codex = "codex mcp add plumb -- ~/.local/bin/plumb mcp --repo auto --tools core"
    static let pathLine = "export PATH=\"$HOME/.local/bin:$PATH\""

    static func cursor(home: String) -> String {
        """
        { "mcpServers": { "plumb": { "command": "\(home)/.local/bin/plumb",
                                     "args": ["mcp", "--repo", "${workspaceFolder}", "--tools", "core"] } } }
        """
    }
}

extension ShellText {
    /// The table of `Resources/SettingsAgents.xcstrings` (Settings, command-line tool and connect lines).
    static func cli(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: "SettingsAgents")
    }
}

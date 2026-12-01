import Foundation

/// The assistants Plumb can connect by writing their settings file (after the person has seen the change).
enum ConnectTarget: String, CaseIterable, Identifiable, Sendable {
    case claudeCode, cursor, codex
    var id: String { rawValue }
    var name: String {
        switch self {
        case .claudeCode: "Claude Code"
        case .cursor: "Cursor"
        case .codex: "Codex"
        }
    }
}

/// What connecting one assistant would change: the file, the lines that get added, and the text that would be written.
struct ConnectPlan: Equatable, Sendable {
    enum Problem: Equatable, Sendable {
        /// The file exists but Plumb can't read it as the format it expects, so Plumb leaves it alone.
        case unreadable
        /// The file could not be read at all (permissions).
        case cannotRead
    }
    let target: ConnectTarget
    let file: URL
    /// The lines that will be added, without the "+" mark.
    let added: [String]
    let alreadyConnected: Bool
    let problem: Problem?
    let fileExists: Bool
    fileprivate let newContents: Data?
}

/// What writing did.
enum ConnectResult: Equatable, Sendable {
    case connected(backup: URL?)
    case failed
}

/// Builds and writes the connect change. Folders are injectable so tests use a temp home.
/// It only ever adds Plumb's own entry; every other line of the file is kept as it was.
struct AgentsConnectWriter: Sendable {
    let home: URL

    init(home: URL = FileManager.default.homeDirectoryForCurrentUser) { self.home = home }

    func file(for target: ConnectTarget) -> URL {
        switch target {
        case .claudeCode: home.appendingPathComponent(".claude.json")
        case .cursor: home.appendingPathComponent(".cursor/mcp.json")
        case .codex: home.appendingPathComponent(".codex/config.toml")
        }
    }

    private var tool: String { home.appendingPathComponent(".local/bin/plumb").path }

    private func args(for target: ConnectTarget) -> [String] {
        target == .cursor ? ["mcp", "--repo", "${workspaceFolder}", "--tools", "core"]
                          : ["mcp", "--repo", "auto", "--tools", "core"]
    }

    func plan(_ target: ConnectTarget) -> ConnectPlan {
        let url = file(for: target)
        let exists = FileManager.default.fileExists(atPath: url.path)
        var existing: Data?
        if exists {
            guard let data = try? Data(contentsOf: url) else {
                return ConnectPlan(target: target, file: url, added: [], alreadyConnected: false, problem: .cannotRead,
                                   fileExists: true, newContents: nil)
            }
            existing = data
        }
        return target == .codex ? planCodex(url, existing, exists) : planJSON(target, url, existing, exists)
    }

    private func entry(_ target: ConnectTarget) -> [String: Any] {
        var e: [String: Any] = ["command": tool, "args": args(for: target)]
        if target == .claudeCode { e["type"] = "stdio" }
        return e
    }

    private func jsonText(_ object: Any) -> Data? {
        try? JSONSerialization.data(withJSONObject: object,
                                    options: [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes])
    }

    private func planJSON(_ target: ConnectTarget, _ url: URL, _ existing: Data?, _ exists: Bool) -> ConnectPlan {
        var root: [String: Any] = [:]
        if let existing, !existing.allSatisfy({ " \n\r\t".utf8.contains($0) }) {
            guard let parsed = (try? JSONSerialization.jsonObject(with: existing)) as? [String: Any] else {
                return ConnectPlan(target: target, file: url, added: [], alreadyConnected: false, problem: .unreadable,
                                   fileExists: true, newContents: nil)
            }
            root = parsed
        }
        var servers = root["mcpServers"] as? [String: Any] ?? [:]
        if servers["plumb"] != nil {
            return ConnectPlan(target: target, file: url, added: [], alreadyConnected: true, problem: nil,
                               fileExists: exists, newContents: nil)
        }
        let new = entry(target)
        servers["plumb"] = new
        root["mcpServers"] = servers
        let shown = (jsonText(["plumb": new]).flatMap { String(data: $0, encoding: .utf8) } ?? "")
            .split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
        // Drop the outer braces: the person sees the "plumb" entry that will sit inside "mcpServers".
        let inner = shown.dropFirst().dropLast().map { String($0.dropFirst(2)) }
        return ConnectPlan(target: target, file: url, added: ["\"mcpServers\": {"] + inner.map { "  " + $0 } + ["}"],
                           alreadyConnected: false, problem: nil, fileExists: exists, newContents: jsonText(root))
    }

    private func planCodex(_ url: URL, _ existing: Data?, _ exists: Bool) -> ConnectPlan {
        let text = existing.flatMap { String(data: $0, encoding: .utf8) } ?? ""
        if existing != nil && String(data: existing!, encoding: .utf8) == nil {
            return ConnectPlan(target: .codex, file: url, added: [], alreadyConnected: false, problem: .unreadable,
                               fileExists: true, newContents: nil)
        }
        if text.contains("[mcp_servers.plumb]") {
            return ConnectPlan(target: .codex, file: url, added: [], alreadyConnected: true, problem: nil,
                               fileExists: exists, newContents: nil)
        }
        let quoted = args(for: .codex).map { "\"\($0)\"" }.joined(separator: ", ")
        let block = ["[mcp_servers.plumb]", "command = \"\(tool)\"", "args = [\(quoted)]"]
        var out = text
        if !out.isEmpty { out += out.hasSuffix("\n") ? "\n" : "\n\n" }
        out += block.joined(separator: "\n") + "\n"
        return ConnectPlan(target: .codex, file: url, added: block, alreadyConnected: false, problem: nil,
                           fileExists: exists, newContents: Data(out.utf8))
    }

    /// Writes the planned change: first a copy of the file as it was (next to it), then the new contents in one step.
    func apply(_ plan: ConnectPlan) -> ConnectResult {
        guard let data = plan.newContents, plan.problem == nil, !plan.alreadyConnected else { return .failed }
        let fm = FileManager.default
        var backup: URL?
        do {
            try fm.createDirectory(at: plan.file.deletingLastPathComponent(), withIntermediateDirectories: true)
            if plan.fileExists {
                let stamp = ISO8601DateFormatter().string(from: Date()).replacingOccurrences(of: ":", with: "-")
                let copy = plan.file.deletingLastPathComponent()
                    .appendingPathComponent(plan.file.lastPathComponent + ".plumb-backup-" + stamp)
                try fm.copyItem(at: plan.file, to: copy)
                backup = copy
            }
            try data.write(to: plan.file, options: .atomic)
            return .connected(backup: backup)
        } catch {
            return .failed
        }
    }
}

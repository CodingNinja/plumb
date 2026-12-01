import Foundation
import PlumbClient

/// Plain-words lines for one agent session's receipt (APP_DESIGN 12.7, 12.8). Pure text so the Agents page and Today
/// say the same thing; nothing here is AI-written, it is counted from what the agent's hooks and git recorded.
enum AgentSessionReceiptWords {
    /// "Read 12 files, changed 3": the headline of a receipt.
    static func headline(_ r: AgentSessionReceipt) -> String {
        let read = r.filesReadCount, wrote = r.filesWrittenCount
        let readText = String(localized: "Read \(read) files", comment: "Receipt headline: how many files the agent opened")
        let wroteText = wrote == 0
            ? String(localized: "changed nothing", comment: "Receipt headline: the agent wrote no file")
            : String(localized: "changed \(wrote) files", comment: "Receipt headline: how many files the agent wrote")
        return "\(readText), \(wroteText)"
    }

    /// Documents the agent's changes affect that it did not update, or an honest "could not check".
    static func outOfDate(_ r: AgentSessionReceipt) -> String? {
        guard r.filesWrittenCount > 0 else { return nil }
        guard r.impactChecked else {
            return String(localized: "Could not check which documents these changes affect yet: Plumb is still reading this repository.")
        }
        let n = r.docsToUpdate.count
        if n == 0 { return String(localized: "No document looks out of date because of these changes.") }
        return String(localized: "\(n) documents may now be out of date and were not updated.")
    }

    /// The MCP tools the agent used, most used first, as one line; nil when it used none.
    static func tools(_ r: AgentSessionReceipt) -> String? {
        guard let tools = r.mcpTools, !tools.isEmpty else { return nil }
        let list = tools.prefix(5).map { "\(shortName($0.tool)) \u{00D7}\($0.calls)" }.joined(separator: ", ")
        return String(localized: "Used tools: \(list)")
    }

    /// What the agent said it changed against what its commits changed; nil when git was not compared at all.
    static func gitCheck(_ r: AgentSessionReceipt) -> String? {
        guard let g = r.gitCheck else { return nil }
        guard g.checked else {
            return String(localized: "Could not compare with git: the repository or a commit is no longer there.")
        }
        let a = g.saidNotCommitted.count, b = g.committedNotSaid.count
        switch (a, b) {
        case (0, 0): return String(localized: "What the agent said it changed matches what it committed.")
        case (_, 0): return String(localized: "\(a) files the agent said it changed were not committed.")
        case (0, _): return String(localized: "\(b) committed files were changed without the agent saying so.")
        default: return String(localized: "\(a) files the agent changed were not committed, and \(b) committed files it did not mention.")
        }
    }

    /// `mcp__plumb__search` as "plumb: search".
    static func shortName(_ tool: String) -> String {
        let parts = tool.components(separatedBy: "__")
        guard parts.count >= 3, parts[0] == "mcp" else { return tool }
        return "\(parts[1]): \(parts[2...].joined(separator: "__"))"
    }
}

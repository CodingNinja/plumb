import Foundation
import PlumbClient

extension ShellText {
    static let todayReceiptTable = "TodayReceipt"
}

/// Plain words of the Today receipt card. Every string lives in `TodayReceipt.xcstrings`.
enum TodayReceiptWords {
    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.resource(key, table: ShellText.todayReceiptTable))
    }

    /// "Claude Code finished", or "Claude Code is still working" while the session has no end.
    static func title(_ r: SessionReceipt) -> String {
        r.endedAt == nil ? string("receipt.title.working \(r.agent)") : string("receipt.title.finished \(r.agent)")
    }

    static func changed(_ count: Int) -> String {
        switch count {
        case 0: string("receipt.changed.none")
        case 1: string("receipt.changed.one")
        default: string("receipt.changed.many \(count)")
        }
    }

    /// "Claude Code finished · 2 documents changed".
    static func headline(_ r: SessionReceipt) -> String {
        "\(title(r)) \u{00B7} \(changed(Int(r.docsAdded + r.docsChanged)))"
    }

    static func read(_ r: SessionReceipt) -> String {
        switch r.docsRead {
        case 0: string("receipt.read.none")
        case 1: string("receipt.read.one")
        default: string("receipt.read.many \(Int(r.docsRead))")
        }
    }

    static func addedChanged(_ r: SessionReceipt) -> String? {
        guard r.docsAdded + r.docsChanged > 0 else { return nil }
        return string("receipt.added_changed \(Int(r.docsAdded)) \(Int(r.docsChanged))")
    }

    /// The documents it read that were out of date, always said (an honest zero is a result too).
    static func outOfDate(_ r: SessionReceipt) -> String {
        switch r.staleReadCount {
        case 0: string("receipt.outofdate.none")
        case 1: string("receipt.outofdate.one")
        default: string("receipt.outofdate.many \(Int(r.staleReadCount))")
        }
    }

    static var outOfDateHelp: String { string("receipt.outofdate.help") }
    static var gitHelp: String { string("receipt.git.help") }

    static func gate(_ g: SessionGate) -> String {
        switch g.result {
        case .pass: string("receipt.gate.pass")
        case .warn: string("receipt.gate.warn")
        default: string("receipt.gate.fail")
        }
    }

    /// The receipt as plain text for Copy Summary.
    static func summary(_ r: SessionReceipt, agent: AgentSessionReceipt?) -> String {
        var lines = [headline(r), read(r)]
        if let line = addedChanged(r) { lines.append(line) }
        lines.append(outOfDate(r))
        if let agent {
            lines.append(contentsOf: [AgentSessionReceiptWords.tools(agent), AgentSessionReceiptWords.gitCheck(agent)].compactMap { $0 })
        }
        if let gate = r.gate { lines.append(Self.gate(gate)) }
        if !r.couldNotVerify.isEmpty {
            lines.append(string("receipt.unverified.header") + ":")
            lines.append(contentsOf: r.couldNotVerify.map { "- \($0)" })
        }
        return lines.joined(separator: "\n")
    }
}

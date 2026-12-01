import Foundation

extension ShellText {
    /// The table of `Resources/Knowledge.xcstrings` (the basic Systems, Decisions, Ideas and Findings screens, b2-11).
    static let knowledgeTable = "Knowledge"

    static func knowledge(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: knowledgeTable)
    }
}

enum KnowledgeText {
    /// An open string from the daemon (a status, kind or extractor) as plain words: `open_question` is "Open question".
    /// A value this build does not know is shown as sent, never hidden (S53).
    static func words(_ raw: String) -> String {
        let spaced = raw.replacingOccurrences(of: "_", with: " ")
        return spaced.prefix(1).uppercased() + spaced.dropFirst()
    }

    /// Where a row's text comes from: `path:line`, the path alone, or nothing.
    static func place(path: String?, line: Int64?) -> String {
        guard let path, !path.isEmpty else { return "" }
        guard let line else { return path }
        return "\(path):\(line)"
    }

    /// The agents a rule applies to: `*` means every agent.
    static func agents(_ names: [String]) -> String {
        names.map { $0 == "*" ? wp("word.agents.all", "All agents", plain: "word.plain.agents.all", "All AI assistants") : words($0) }.joined(separator: ", ")
    }

    /// A stack's folder: the repository root is shown as "Repository root".
    static func folder(_ directory: String) -> String {
        directory.isEmpty || directory == "." ? w("word.folder.root", "Repository root") : directory
    }

    /// What found something: a rule reads "Found automatically" (never its engine id, KNW-03); only an `ai:` extractor
    /// is named as AI.
    static func extractor(_ raw: String) -> String {
        if raw.hasPrefix("ai:") { return w("word.source.aiExtracted", "Suggested by on-device AI") }
        if raw == "agent" { return wp("word.source.agent", "Registered by an AI agent", plain: "word.plain.source.agent", "Registered by an AI assistant") }
        return w("word.source.automatic", "Found automatically")
    }
}

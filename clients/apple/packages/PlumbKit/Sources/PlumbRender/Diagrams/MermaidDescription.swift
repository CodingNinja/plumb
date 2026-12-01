import Foundation

/// A text alternative for a Mermaid diagram (ENG-10): its kind in plain words and the words written in it, read from
/// the source. VoiceOver says "Flowchart: Start, Check the file, Done" instead of just "Diagram".
public enum MermaidDescription {
    /// How many names are spoken before the rest is summarised.
    static let spokenNames = 12

    /// The description of a diagram's source: a plain label ("Flowchart"), the names in it, and a hint when the list
    /// was shortened.
    public static func label(for source: String) -> String {
        let kind = kind(of: source)
        let names = names(in: source)
        if names.isEmpty {
            return String(localized: "diagram.label.kind \(kind)", table: "Diagrams", bundle: .module)
        }
        let spoken = names.prefix(spokenNames).joined(separator: ", ")
        if names.count > spokenNames {
            return String(localized: "diagram.label.kindMore \(kind) \(spoken) \(names.count - spokenNames)", table: "Diagrams", bundle: .module)
        }
        return String(localized: "diagram.label.kindNames \(kind) \(spoken)", table: "Diagrams", bundle: .module)
    }

    /// What kind of diagram this is, in plain words ("Flowchart", "Sequence diagram"); "Diagram" when unknown.
    public static func kind(of source: String) -> String {
        guard let keyword = firstKeyword(of: source) else { return String(localized: "diagram.kind.generic", table: "Diagrams", bundle: .module) }
        let known: [(prefix: String, key: String.LocalizationValue)] = [
            ("flowchart", "diagram.kind.flowchart"), ("graph", "diagram.kind.flowchart"),
            ("sequencediagram", "diagram.kind.sequence"), ("classdiagram", "diagram.kind.class"),
            ("statediagram", "diagram.kind.state"), ("erdiagram", "diagram.kind.er"),
            ("gantt", "diagram.kind.gantt"), ("pie", "diagram.kind.pie"),
            ("journey", "diagram.kind.journey"), ("gitgraph", "diagram.kind.git"),
            ("mindmap", "diagram.kind.mindmap"), ("timeline", "diagram.kind.timeline"),
            ("quadrantchart", "diagram.kind.quadrant"), ("xychart", "diagram.kind.chart"),
            ("sankey", "diagram.kind.sankey"), ("block", "diagram.kind.block"),
        ]
        let lowered = keyword.lowercased()
        for entry in known where lowered.hasPrefix(entry.prefix) {
            return String(localized: entry.key, table: "Diagrams", bundle: .module)
        }
        return String(localized: "diagram.kind.generic", table: "Diagrams", bundle: .module)
    }

    private static func firstKeyword(of source: String) -> String? {
        for raw in source.split(whereSeparator: \.isNewline) {
            let line = raw.trimmingCharacters(in: .whitespaces)
            if line.isEmpty || line.hasPrefix("%%") || line == "---" { continue }
            return line.split(whereSeparator: { $0 == " " || $0 == "\t" }).first.map(String.init)
        }
        return nil
    }

    /// The words people wrote in the diagram: text in brackets, parentheses, braces or quotes, `participant X as Y`
    /// names, and the text after a colon (messages and labels). In order, without repeats.
    public static func names(in source: String) -> [String] {
        var found: [String] = []
        var seen = Set<String>()
        func add(_ raw: String) {
            let text = clean(raw)
            guard !text.isEmpty, seen.insert(text).inserted else { return }
            found.append(text)
        }
        let lines = source.split(whereSeparator: \.isNewline).map { $0.trimmingCharacters(in: .whitespaces) }
        for line in lines.dropFirst() where !line.hasPrefix("%%") {
            // In the order written on the line, not the order the patterns are tried.
            var onLine: [(at: Int, text: String)] = []
            for pattern in patterns {
                for match in pattern.matches(in: line, range: NSRange(line.startIndex..., in: line)) {
                    for group in 1 ..< match.numberOfRanges {
                        if let range = Range(match.range(at: group), in: line) { onLine.append((match.range(at: group).location, String(line[range]))) }
                    }
                }
            }
            for entry in onLine.sorted(by: { $0.at < $1.at }) { add(entry.text) }
        }
        return found
    }

    private static let patterns: [NSRegularExpression] = [
        // A["text"], B[text], C(text), D{text}, E((text)), F>text], quoted strings.
        #"\[\[?\(?"?([^\[\]"]+?)"?\)?\]?\]"#,
        #"\(\(?"?([^()"]+?)"?\)?\)"#,
        #"\{\{?"?([^{}"]+?)"?\}?\}"#,
        #""([^"]+)""#,
        // participant A as Alice, actor Bob.
        #"^(?:participant|actor)\s+\S+\s+as\s+(.+)$"#,
        #"^(?:participant|actor)\s+([^\s]+)$"#,
        // Messages and edge labels: A->>B: Hello.
        #":\s*([^:]+)$"#,
        // Edge labels in flowcharts: A -->|yes| B.
        #"\|([^|]+)\|"#,
    ].compactMap { try? NSRegularExpression(pattern: $0) }

    private static func clean(_ raw: String) -> String {
        var text = raw.replacingOccurrences(of: "<br/>", with: " ").replacingOccurrences(of: "<br>", with: " ")
        text = text.replacingOccurrences(of: "\\n", with: " ")
        text = text.replacingOccurrences(of: #"<[^>]+>"#, with: "", options: .regularExpression)
        return text.split(whereSeparator: \.isWhitespace).joined(separator: " ").trimmingCharacters(in: CharacterSet(charactersIn: ";,"))
    }
}

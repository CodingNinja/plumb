import Foundation
import PlumbDesign

/// Chips drawn from the references an evidence sentence names. The wire gives sentences, not typed references, so
/// the card reads the two shapes that are unambiguous: commit ids (7-40 hex characters with a digit and a letter)
/// and file paths (a word with a known document or source extension).
enum TodayCardEvidence {
    private static let extensions: Set<String> = [
        "md", "mdc", "txt", "swift", "go", "ts", "tsx", "js", "py", "rs", "c", "h", "cpp", "json", "yaml", "yml", "toml", "sh",
    ]

    static func chips(in text: String) -> [FindingEvidence] {
        var seen = Set<String>()
        var result: [FindingEvidence] = []
        for raw in text.split(whereSeparator: { $0.isWhitespace }) {
            let token = raw.trimmingCharacters(in: CharacterSet(charactersIn: ",.;:()[]\"'`"))
            guard !token.isEmpty, let kind = kind(of: token), seen.insert(token).inserted else { continue }
            result.append(FindingEvidence(kind, token))
        }
        return result
    }

    private static func kind(of token: String) -> EvidenceKind? {
        if isCommit(token) {
            return .commit
        }
        let last = token.split(separator: "/").last.map(String.init) ?? token
        if let dot = last.lastIndex(of: "."), extensions.contains(String(last[last.index(after: dot)...]).lowercased()),
           last.distance(from: last.startIndex, to: dot) > 0 {
            return .file
        }
        return nil
    }

    private static func isCommit(_ token: String) -> Bool {
        guard (7 ... 40).contains(token.count), token.allSatisfy({ $0.isHexDigit && !$0.isUppercase }) else { return false }
        return token.contains(where: \.isNumber) && token.contains(where: \.isLetter)
    }

    /// The chips of a card: every reference of every evidence line, else the subject document itself.
    static func chips(lines: [EvidenceLineData], subject: String?) -> [FindingEvidence] {
        var seen = Set<String>()
        let found = lines.flatMap { chips(in: $0.text) }.filter { seen.insert($0.id).inserted }
        if !found.isEmpty || lines.isEmpty {
            return found
        }
        return subject.map { [FindingEvidence(.document, $0)] } ?? []
    }
}

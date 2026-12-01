import Foundation

/// Agent-file, decision and code-coupling scenarios (§15.4): agentInstructions, adrChain, investigationWithIdeas,
/// nonMarkdown, coChange, qualityGate and alignmentArea. Registered by name in Core/Registry.swift through `all`.
/// Each scenario lives in its own file of this folder and plans on telltale's main line at fixed slots
/// (see decisions/m1-04-slot-map.md).
public enum AgentsScenarios {
    public static let all = [
        Scenario("agentInstructions", agentInstructions),
        Scenario("adrChain", adrChain),
        Scenario("investigationWithIdeas", investigationWithIdeas),
        Scenario("nonMarkdown", nonMarkdown),
        Scenario("coChange", coChange),
        Scenario("qualityGate", qualityGate),
        Scenario("alignmentArea", alignmentArea),
    ]
}

/// Small helpers shared by this folder's scenarios.
enum AgentsKit {
    static let mara = Identity.humans[0]
    static let theo = Identity.humans[1]
    static let priya = Identity.humans[2]

    static func meta(_ author: Identity, _ message: String, trailers: [Trailer] = []) -> CommitMeta {
        CommitMeta(author: author, message: message, trailers: trailers)
    }

    /// A commit made by a Claude Code session under a human identity.
    static func agentMeta(_ session: AgentSession, _ subject: String) -> CommitMeta {
        CommitMeta(author: session.human, message: session.message(subject), trailers: session.trailers)
    }

    static func text(_ lines: [String]) -> String {
        lines.joined(separator: "\n") + "\n"
    }

    /// "Instruction files get +1 severity (max critical)" (§10.8).
    static func bumped(_ severity: Severity) -> Severity {
        let all = Severity.allCases
        let index = all.firstIndex(of: severity) ?? 0
        return all[min(index + 1, all.count - 1)]
    }

    /// 1-based line of the only line containing `needle`; fails the plan if it is missing or ambiguous.
    static func line(of needle: String, in text: String) throws -> Int {
        let lines = text.components(separatedBy: "\n")
        let hits = lines.indices.filter { lines[$0].contains(needle) }
        guard hits.count == 1 else { throw KitError.needle(needle, hits.count) }
        return hits[0] + 1
    }

    /// UTF-8 byte range of the only occurrence of `needle` in `text`.
    static func byteRange(of needle: String, in text: String) throws -> Range<Int> {
        let bytes = Array(text.utf8)
        let pattern = Array(needle.utf8)
        var hits = [Int]()
        if pattern.count <= bytes.count {
            for start in 0 ... (bytes.count - pattern.count) where bytes[start] == pattern[0] {
                if Array(bytes[start ..< start + pattern.count]) == pattern { hits.append(start) }
            }
        }
        guard hits.count == 1 else { throw KitError.needle(needle, hits.count) }
        return hits[0] ..< hits[0] + pattern.count
    }

    static func object(_ pairs: KeyValuePairs<String, JSONValue>) -> [String: JSONValue] {
        var result = [String: JSONValue]()
        for (key, value) in pairs { result[key] = value }
        return result
    }

    static func strings(_ values: [String]) -> JSONValue {
        .array(values.map { .string($0) })
    }

    /// Short commit id for notes.
    static func short(_ oid: String) -> String { String(oid.prefix(10)) }
}

enum KitError: Error, CustomStringConvertible {
    case needle(String, Int)

    var description: String {
        switch self {
        case let .needle(needle, count): "agents scenarios: \(needle.debugDescription) matched \(count) times, expected 1"
        }
    }
}

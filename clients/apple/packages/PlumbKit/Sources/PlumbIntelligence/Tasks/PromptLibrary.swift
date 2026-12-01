import Foundation
import PlumbClient

/// The task prompts, one Markdown file per task and version in the bundle: `Prompts/<task-id>/v<N>.md` with front
/// matter `id, version, schema, budget, changelog` (APP_DESIGN §11.4). plumbd's offer names the version the output
/// must follow; a version this build doesn't have is skipped, never answered with another version's prompt.
struct PromptLibrary: Sendable {
    struct Prompt: Hashable, Sendable {
        var id: String
        var version: Int
        /// The instructions: the file's body after the front matter.
        var instructions: String
    }

    private let root: URL?

    init(root: URL? = Bundle.module.url(forResource: "Prompts", withExtension: nil)) {
        self.root = root
    }

    /// The prompt of `task` at `version`, or nil when this build has none.
    func prompt(_ task: AITask, version: Int) -> Prompt? {
        guard let url = fileURL(task, version: version), let text = try? String(contentsOf: url, encoding: .utf8) else {
            return nil
        }
        return Self.parse(text, expectedID: task.rawValue, expectedVersion: version)
    }

    func fileURL(_ task: AITask, version: Int) -> URL? {
        root?.appendingPathComponent(task.rawValue, isDirectory: true).appendingPathComponent("v\(version).md")
    }

    /// Splits front matter from the body and checks the file says what its path says.
    static func parse(_ text: String, expectedID: String, expectedVersion: Int) -> Prompt? {
        let lines = text.components(separatedBy: "\n")
        guard lines.first == "---", let end = lines.dropFirst().firstIndex(of: "---") else { return nil }
        var fields: [String: String] = [:]
        for line in lines[1..<end] {
            guard let colon = line.firstIndex(of: ":") else { continue }
            fields[String(line[..<colon]).trimmingCharacters(in: .whitespaces)] =
                String(line[line.index(after: colon)...]).trimmingCharacters(in: .whitespaces)
        }
        guard fields["id"] == expectedID, fields["version"] == String(expectedVersion) else { return nil }
        let body = lines[(end + 1)...].joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
        return body.isEmpty ? nil : Prompt(id: expectedID, version: expectedVersion, instructions: body)
    }
}

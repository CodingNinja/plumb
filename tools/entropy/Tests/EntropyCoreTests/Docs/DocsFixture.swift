@testable import EntropyCore
import Foundation

/// The doc scenarios on their own, planned into a 420-commit repository (no other scenario, no fill policy).
let docsOnlyProfile = ProfileSpec(
    name: "test-docs", primaryRepo: "telltale", asOf: Registry.asOf, scenarios: DocsScenarios.all,
    setup: { context in try context.createRepo("telltale", mainLength: 420) }
)

/// A generated repository that tests read back through git. Facts are derived from the files, never from the plan.
final class DocsFixture: @unchecked Sendable {
    let sandbox: TestSandbox
    let repo: URL
    let expectations: Expectations

    init(seed: UInt64) throws {
        sandbox = try TestSandbox()
        let out = sandbox.dir("out")
        try Generator.generate(spec: docsOnlyProfile, seed: seed, out: out, cache: nil)
        repo = out.appendingPathComponent("telltale")
        let data = try Data(contentsOf: out.appendingPathComponent("expectations.json"))
        expectations = try JSONDecoder.snake.decode(Expectations.self, from: data)
    }

    static let shared: Result<DocsFixture, Error> = Result { try DocsFixture(seed: 42) }
    static func get() throws -> DocsFixture { try shared.get() }

    func git(_ arguments: [String]) throws -> String {
        try sandbox.run(arguments, in: repo)
    }

    func show(_ path: String, at revision: String = "HEAD") throws -> String {
        try git(["show", "\(revision):\(path)"])
    }

    var markdownPaths: [String] {
        get throws {
            try git(["ls-tree", "-r", "--name-only", "HEAD"]).split(separator: "\n").map(String.init)
                .filter { $0.hasSuffix(".md") }
        }
    }

    var allPaths: Set<String> {
        get throws {
            Set(try git(["ls-tree", "-r", "--name-only", "HEAD"]).split(separator: "\n").map(String.init))
        }
    }

    func commitTimes(of path: String) throws -> [Int64] {
        try git(["log", "--format=%ct", "--follow", "--", path]).split(separator: "\n").compactMap { Int64($0) }
    }

    func headTime() throws -> Int64 {
        Int64(try git(["log", "-1", "--format=%ct", "HEAD"]).trimmingCharacters(in: .whitespacesAndNewlines)) ?? 0
    }

    /// Days between the last commit that touched `path` and HEAD.
    func daysUntouched(_ path: String) throws -> Double {
        let times = try git(["log", "-1", "--format=%ct", "--", path]).trimmingCharacters(in: .whitespacesAndNewlines)
        return Double(try headTime() - (Int64(times) ?? 0)) / 86400
    }

    // MARK: Links

    struct Link {
        var from: String
        var target: String
        var line: Int
    }

    func links() throws -> [Link] {
        var found = [Link]()
        for path in try markdownPaths {
            let text = try show(path)
            var inFence = false
            for (index, line) in text.components(separatedBy: "\n").enumerated() {
                if line.hasPrefix("```") { inFence.toggle() }
                if inFence { continue }
                var rest = Substring(line)
                while let open = rest.range(of: "](") {
                    let after = rest[open.upperBound...]
                    guard let close = after.firstIndex(of: ")") else { break }
                    let target = String(after[..<close])
                    if !target.hasPrefix("http") && !target.hasPrefix("mailto:") {
                        found.append(Link(from: path, target: target, line: index + 1))
                    }
                    rest = after[after.index(after: close)...]
                }
            }
        }
        return found
    }

    enum Resolution: Equatable {
        case ok(String)
        case missingFile
        case missingAnchor(String)
        case caseMismatch(String)
    }

    /// GitHub semantics: relative to the linking file's folder, `/`-rooted from the repository root.
    func resolve(_ link: Link) throws -> Resolution {
        let paths = try allPaths
        let parts = link.target.split(separator: "#", maxSplits: 1, omittingEmptySubsequences: false)
        let file = String(parts[0])
        let anchor = parts.count > 1 ? String(parts[1]) : nil
        var components = file.hasPrefix("/") ? [] : link.from.split(separator: "/").dropLast().map(String.init)
        for part in file.split(separator: "/") {
            if part == ".." { _ = components.popLast() } else if part != "." { components.append(String(part)) }
        }
        let candidate = components.joined(separator: "/")
        if paths.contains(candidate) {
            guard let anchor else { return .ok(candidate) }
            let slugs = try show(candidate).components(separatedBy: "\n").filter { $0.hasPrefix("#") }.map(Self.slug)
            return slugs.contains(anchor) ? .ok(candidate) : .missingAnchor(candidate)
        }
        if let other = paths.first(where: { $0.lowercased() == candidate.lowercased() }) { return .caseMismatch(other) }
        return .missingFile
    }

    static func slug(_ heading: String) -> String {
        let text = heading.drop(while: { $0 == "#" }).trimmingCharacters(in: .whitespaces).lowercased()
        return String(text.compactMap { character -> Character? in
            if character == " " { return "-" }
            return character.isLetter || character.isNumber || character == "-" ? character : nil
        })
    }

    /// Resolved targets of every link whose file exists, per target path.
    func inboundCounts() throws -> [String: Int] {
        var counts = [String: Int]()
        for link in try links() {
            if case let .ok(path) = try resolve(link), path != link.from { counts[path, default: 0] += 1 }
        }
        return counts
    }
}

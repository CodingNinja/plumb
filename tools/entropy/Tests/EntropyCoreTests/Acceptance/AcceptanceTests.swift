@testable import EntropyCore
import Foundation
import Testing

// M1 acceptance (BUILD_PROMPT §6 M1, APP_DESIGN §15.4 and §16): determinism across directories, the `small` time
// budget, git fsck, cache equivalence, and spot-checks of expectations.json against the generated repositories.

private let seed: UInt64 = 42

/// Every repository under `root`: working trees (a `.git` directory or `.git` file) and bare repositories,
/// as paths relative to `root`, sorted. Git internals are never entered.
private func repositories(under root: URL) throws -> [String] {
    let manager = FileManager.default
    var found: [String] = []
    func isBare(_ url: URL) -> Bool {
        ["HEAD", "objects", "refs"].allSatisfy { manager.fileExists(atPath: url.appendingPathComponent($0).path) }
    }
    func walk(_ url: URL, relative: String) throws {
        let entries = try manager.contentsOfDirectory(atPath: url.path)
        if entries.contains(".git") || isBare(url) { found.append(relative.isEmpty ? "." : relative) }
        for name in entries.sorted() where name != ".git" {
            let child = url.appendingPathComponent(name)
            var isDirectory: ObjCBool = false
            guard manager.fileExists(atPath: child.path, isDirectory: &isDirectory), isDirectory.boolValue else { continue }
            if isBare(url) { continue }
            try walk(child, relative: relative.isEmpty ? name : relative + "/" + name)
        }
    }
    try walk(root, relative: "")
    return found.sorted()
}

private struct Generated {
    let sandbox: TestSandbox
    let out: URL
    let seconds: Double
    let cacheHit: Bool

    init(profile: String, label: String, cache: CacheConfig? = nil) throws {
        sandbox = try TestSandbox()
        out = sandbox.dir(label)
        let clock = ContinuousClock()
        let started = clock.now
        let outcome = try Generator.generate(spec: Registry.profile(named: profile), seed: seed, out: out, cache: cache)
        let elapsed = clock.now - started
        seconds = Double(elapsed.components.seconds) + Double(elapsed.components.attoseconds) / 1e18
        cacheHit = outcome.cacheHit
    }

    func hash() throws -> String { try sandbox.hash(out) }

    func git(_ repo: String, _ arguments: [String]) throws -> ProcessResult {
        try sandbox.git.run(arguments, in: repo == "." ? out : out.appendingPathComponent(repo), allowFailure: true)
    }

    /// `git log --all --format=raw` of every repository, keyed by its relative path.
    func rawLogs() throws -> [String: String] {
        var logs: [String: String] = [:]
        for repo in try repositories(under: out) {
            let result = try git(repo, ["log", "--all", "--format=raw"])
            #expect(result.status == 0, "\(repo): git log failed")
            logs[repo] = result.stdoutText
        }
        return logs
    }

    func expectations() throws -> [String: Any] {
        let data = try Data(contentsOf: out.appendingPathComponent("expectations.json"))
        return try #require(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }
}

private final class SmallOutput: @unchecked Sendable {
    let generated: Generated
    let expectations: [String: Any]
    let repo: URL

    init() throws {
        generated = try Generated(profile: "small", label: "out")
        expectations = try generated.expectations()
        repo = generated.out.appendingPathComponent("telltale")
    }

    static let shared = Result { try SmallOutput() }

    func git(_ arguments: [String], in directory: URL? = nil) throws -> String {
        try generated.sandbox.run(arguments, in: directory ?? repo)
    }

    func tracked() throws -> [String] {
        try git(["ls-files"]).split(separator: "\n").map(String.init)
    }

    func section(_ key: String) -> [[String: Any]] { expectations[key] as? [[String: Any]] ?? [] }
}

private func small() throws -> SmallOutput { try SmallOutput.shared.get() }

@Suite("M1 acceptance: determinism, timing and fsck", .serialized)
struct DeterminismTests {
    static let profiles = Registry.m1Profiles

    @Test("Two --no-cache runs in different directories give the same hash and git log for every profile",
          arguments: Registry.m1Profiles)
    func identicalTwice(profile: String) throws {
        let first = try Generated(profile: profile, label: "first")
        let second = try Generated(profile: profile, label: "second")
        #expect(first.out != second.out)
        #expect(try first.hash() == second.hash(), "\(profile): tree hash differs between runs")
        let firstLogs = try first.rawLogs()
        let secondLogs = try second.rawLogs()
        #expect(!firstLogs.isEmpty)
        #expect(Set(firstLogs.keys) == Set(secondLogs.keys), "\(profile): repository sets differ")
        for (repo, log) in firstLogs {
            #expect(log == secondLogs[repo], "\(profile)/\(repo): git log --all --format=raw differs")
        }
    }

    @Test("git fsck --strict is clean on every repository and worktree of every profile",
          arguments: Registry.m1Profiles)
    func fsckClean(profile: String) throws {
        let run = try Generated(profile: profile, label: "out")
        let repos = try repositories(under: run.out)
        #expect(!repos.isEmpty)
        for repo in repos {
            let result = try run.git(repo, ["fsck", "--strict"])
            #expect(result.status == 0, "\(profile)/\(repo): \(String(decoding: result.stderr, as: UTF8.self))")
        }
    }

    @Test("small generates cold in 5 s or less")
    func smallIsFast() throws {
        // Every run is cold (no cache). The best of up to three counts, so other processes on a busy machine
        // (parallel test suites, other agents) do not fail the budget.
        var best = Double.infinity
        for attempt in 1 ... 3 {
            let run = try Generated(profile: "small", label: "out\(attempt)")
            #expect(!run.cacheHit)
            best = min(best, run.seconds)
            print("ACCEPTANCE small cold generation, run \(attempt): \(String(format: "%.2f", run.seconds)) s (budget 5 s)")
            if best <= 5 { break }
        }
        #expect(best <= 5, "small took \(best) s at best")
    }

    @Test("A cache hit equals a cold run")
    func cacheEqualsCold() throws {
        let sandbox = try TestSandbox()
        let cache = CacheConfig(root: sandbox.dir("cache"), sourceFingerprint: "acceptance")
        let cold = try Generated(profile: "refusals", label: "cold", cache: cache)
        let warm = try Generated(profile: "refusals", label: "warm", cache: cache)
        let uncached = try Generated(profile: "refusals", label: "uncached")
        #expect(!cold.cacheHit)
        #expect(warm.cacheHit)
        #expect(try cold.hash() == warm.hash())
        #expect(try cold.hash() == uncached.hash())
        #expect(try cold.rawLogs() == warm.rawLogs())
    }

    @Test("A cache hit of small equals its cold run")
    func smallCacheEqualsCold() throws {
        let sandbox = try TestSandbox()
        let cache = CacheConfig(root: sandbox.dir("cache"), sourceFingerprint: "acceptance")
        let cold = try Generated(profile: "small", label: "cold", cache: cache)
        let warm = try Generated(profile: "small", label: "warm", cache: cache)
        #expect(warm.cacheHit)
        #expect(try cold.hash() == warm.hash())
        #expect(try cold.rawLogs() == warm.rawLogs())
    }
}

/// `target` resolved against the folder of `file` (both repo-relative), without a leading slash.
private func resolve(_ target: String, from file: String) -> String {
    let folder = (file as NSString).deletingLastPathComponent
    return URL(fileURLWithPath: folder.isEmpty ? "/" + target : "/" + folder + "/" + target).standardized.path.dropFirst().description
}

private let linkPattern = try! NSRegularExpression(pattern: #"\]\(([^)#\s]*)(?:#([^)\s]*))?\)"#)

@Suite("M1 acceptance: expectations spot-checks", .serialized)
struct ExpectationsAuditTests {
    private static let sevenFields = ["scenario", "rule", "path", "line", "severity", "basis", "default_state"]

    /// The text of `path` in the snapshot a finding refers to (HEAD, a branch or a worktree), nil if absent.
    private func content(_ finding: [String: Any], _ output: SmallOutput) throws -> String? {
        let repo = output.generated.out.appendingPathComponent(finding["repo"] as? String ?? "telltale")
        let path = try #require(finding["path"] as? String)
        let snapshot = finding["snapshot"] as? String
        if let snapshot, snapshot.hasPrefix("worktree:") {
            let root = output.generated.out.appendingPathComponent(String(snapshot.dropFirst("worktree:".count)))
            return try? String(contentsOf: root.appendingPathComponent(path), encoding: .utf8)
        }
        let ref = snapshot.map { String($0.drop { $0 != ":" }.dropFirst()) } ?? "HEAD"
        let result = try output.generated.sandbox.git.run(["show", "\(ref):\(path)"], in: repo, allowFailure: true)
        return result.status == 0 ? result.stdoutText : nil
    }

    @Test("Every expected finding has all seven fields")
    func sevenFields() throws {
        let findings = try small().section("expected_findings")
        #expect(findings.count >= 40)
        for finding in findings {
            for field in Self.sevenFields {
                #expect(finding[field] != nil, "\(finding["scenario"] ?? "?") \(finding["rule"] ?? "?") lacks \(field)")
            }
            #expect(finding["line"] is Int)
            #expect(["observed", "inferred"].contains(finding["basis"] as? String ?? ""))
            #expect(["critical", "high", "medium", "low", "info"].contains(finding["severity"] as? String ?? ""))
            #expect(["confirmed", "suspected"].contains(finding["default_state"] as? String ?? ""))
        }
    }

    @Test("Every finding path exists in its snapshot and its line contains its needle")
    func pathsAndNeedles() throws {
        let output = try small()
        var needles = 0
        for finding in output.section("expected_findings") {
            let label = "\(finding["scenario"] ?? "?") \(finding["rule"] ?? "?") \(finding["path"] ?? "?")"
            // Rules about a missing file point at the referring doc, so the path is always a real file.
            guard let text = try content(finding, output) else {
                Issue.record("\(label): path is not in its snapshot")
                continue
            }
            guard let needle = finding["needle"] as? String else { continue }
            needles += 1
            let line = try #require(finding["line"] as? Int)
            let lines = text.components(separatedBy: "\n")
            #expect(line >= 1 && line <= lines.count, "\(label): line \(line) out of range")
            if line >= 1, line <= lines.count {
                #expect(lines[line - 1].contains(needle), "\(label): line \(line) lacks \(needle)")
            }
        }
        #expect(needles >= 25)
    }

    @Test("Integrity rules match the plants exactly: 4 broken links and 4 missing references")
    func integrityRules() throws {
        let output = try small()
        let integrity = output.section("expected_findings").filter { ($0["rule"] as? String)?.hasPrefix("integrity.") == true }
        let byRule = Dictionary(grouping: integrity, by: { $0["rule"] as! String }).mapValues(\.count)
        #expect(byRule == ["integrity.broken_link@1": 1, "integrity.broken_anchor@1": 1, "integrity.case_mismatch@1": 1,
                           "integrity.link_to_renamed@1": 1, "integrity.missing_reference@1": 4])
        let tracked = Set(try output.tracked())
        let lowercased = Set(tracked.map { $0.lowercased() })
        var brokenLinks = 0
        for finding in integrity {
            let details = try #require(finding["details"] as? [String: Any])
            let path = try #require(finding["path"] as? String)
            let target = try #require(details["target"] as? String)
            let rule = finding["rule"] as! String
            func resolved(_ name: String) -> String { resolve(name, from: path) }
            switch rule {
            case "integrity.broken_link@1":
                brokenLinks += 1
                #expect(!tracked.contains(resolved(target)), "\(target) exists")
            case "integrity.link_to_renamed@1":
                brokenLinks += 1
                #expect(!tracked.contains(resolved(target)), "\(target) still exists")
                #expect(tracked.contains(resolved(try #require(details["suggestion"] as? String))))
            case "integrity.case_mismatch@1":
                brokenLinks += 1
                #expect(!tracked.contains(resolved(target)) && lowercased.contains(resolved(target).lowercased()))
            case "integrity.broken_anchor@1":
                brokenLinks += 1
                let parts = target.split(separator: "#", maxSplits: 1).map(String.init)
                let file = resolved(parts[0])
                #expect(tracked.contains(file))
                let headings = try output.git(["show", "HEAD:\(file)"]).components(separatedBy: "\n").filter { $0.hasPrefix("#") }
                    .map(DocsFixture.slug)
                #expect(!headings.contains(parts[1]), "anchor \(parts[1]) exists")
            case "integrity.missing_reference@1":
                if details["resolution"] as? String == "missing_file" {
                    #expect(!tracked.contains(target), "\(target) exists")
                } else {
                    let hits = try output.generated.sandbox.git.run(["grep", "-l", "-F", target, "HEAD", "--", ":!*.md"],
                                                                    in: output.repo, allowFailure: true)
                    #expect(hits.status == 1 && hits.stdoutText.isEmpty, "\(target) is defined outside docs")
                }
            default:
                Issue.record("unexpected integrity rule \(rule)")
            }
        }
        #expect(brokenLinks == 4)
    }

    @Test("docs/architecture-final-v2.md exists, wins its family and has the most inbound links")
    func architectureWinner() throws {
        let output = try small()
        let winner = "docs/architecture-final-v2.md"
        let docs = try output.tracked().filter { $0.hasSuffix(".md") }
        #expect(docs.contains(winner))
        var inbound: [String: Int] = [:]
        for doc in docs {
            let text = try output.git(["show", "HEAD:\(doc)"])
            let range = NSRange(text.startIndex..., in: text)
            for match in linkPattern.matches(in: text, range: range) {
                guard let targetRange = Range(match.range(at: 1), in: text) else { continue }
                let target = String(text[targetRange])
                guard !target.isEmpty, !target.contains("://") else { continue }
                let resolved = resolve(target, from: doc)
                if resolved != doc { inbound[resolved, default: 0] += 1 }
            }
        }
        // docs/index.md is the hub every filler page links back to; "most inbound links" is about content docs.
        let counts = docs.filter { $0 != "docs/index.md" }.map { ($0, inbound[$0] ?? 0) }
        let best = try #require(counts.map(\.1).max())
        print("ACCEPTANCE top inbound:", counts.sorted { $0.1 > $1.1 }.prefix(4))
        #expect(inbound[winner] == best, "winner has \(inbound[winner] ?? 0), best is \(best)")
        #expect(counts.filter { $0.1 == best }.map(\.0) == [winner], "winner is not the unique maximum")
        let cluster = output.section("expected_clusters").first { ($0["canonical"] as? String) == winner }
        #expect(cluster?["kind"] as? String == "version_family")
        let details = cluster?["details"] as? [String: Any]
        #expect(details?["inbound_links_of_winner"] as? Int == inbound[winner])
    }

    @Test("telltale has 148 docs and 420 commits on main")
    func telltaleCounts() throws {
        let output = try small()
        #expect(try output.tracked().filter { $0.hasSuffix(".md") }.count == 148)
        #expect(try output.git(["rev-list", "--count", "main"]).trimmingCharacters(in: .whitespacesAndNewlines) == "420")
        #expect(try output.git(["rev-parse", "--abbrev-ref", "HEAD"]).trimmingCharacters(in: .whitespacesAndNewlines) == "main")
    }

    @Test("telltale-wt-can has 3 dirty docs")
    func worktreeDirty() throws {
        let output = try small()
        let worktree = output.generated.out.appendingPathComponent("telltale-wt-can")
        let status = try output.git(["status", "--porcelain"], in: worktree).split(separator: "\n").map(String.init)
        #expect(status.count == 3, "\(status)")
        #expect(status.allSatisfy { $0.hasSuffix(".md") })
        #expect(status.filter { $0.hasPrefix("??") }.count == 1)
        #expect(try output.git(["worktree", "list", "--porcelain"]).contains("telltale-wt-can"))
    }

    @Test("Each history-rewrite ledger seed holds 20 judgments")
    func ledgerSeeds() throws {
        let output = try small()
        let seeds = output.generated.out.appendingPathComponent("ledger-seed")
        for name in ["squashMergeAgentBranch", "rebaseAgentBranch", "shallowThenUnshallow", "filterRepoRewrite"] {
            let data = try Data(contentsOf: seeds.appendingPathComponent(name + ".json"))
            let seedFile = try #require(JSONSerialization.jsonObject(with: data) as? [String: Any])
            let judgments = ["finding_states", "verifications", "doc_overrides"].reduce(0) {
                $0 + (seedFile[$1] as? [Any] ?? []).count
            }
            #expect(judgments == 20, "\(name) holds \(judgments)")
            #expect((seedFile["doc_anchors"] as? [Any])?.count == 20, "\(name) anchors")
        }
    }
}

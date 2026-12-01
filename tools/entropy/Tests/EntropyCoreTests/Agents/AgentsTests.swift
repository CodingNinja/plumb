@testable import EntropyCore
import Foundation
import Testing

/// telltale with the skeleton and this folder's scenarios only (no fill), so counts that other scenarios and the
/// filler could disturb are exact. Every number below is re-derived from the generated files, not from the plan.
private let plantedProfile = ProfileSpec(
    name: "test-agents", primaryRepo: "telltale", asOf: Registry.asOf,
    scenarios: [TelltaleBase.skeleton] + AgentsScenarios.all,
    setup: { context in try context.createRepo("telltale", mainLength: Registry.telltaleCommits) }
)

private final class Fixture: @unchecked Sendable {
    let sandbox: TestSandbox
    let out: URL
    let repo: URL
    let expectations: [String: Any]

    init(seed: UInt64, spec: ProfileSpec = plantedProfile) throws {
        sandbox = try TestSandbox()
        out = sandbox.dir("out")
        try Generator.generate(spec: spec, seed: seed, out: out, cache: nil)
        repo = out.appendingPathComponent("telltale")
        let data = try Data(contentsOf: out.appendingPathComponent("expectations.json"))
        expectations = try #require(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    static let seed42 = Result { try Fixture(seed: 42) }
    static let seed7 = Result { try Fixture(seed: 7) }
    static let small42 = Result { try Fixture(seed: 42, spec: try Registry.profile(named: "small")) }

    func git(_ arguments: [String]) throws -> String {
        try sandbox.run(arguments, in: repo)
    }

    func file(_ path: String, at revision: String = "HEAD") throws -> String {
        try git(["show", "\(revision):\(path)"])
    }

    func exists(_ path: String, at revision: String = "HEAD") -> Bool {
        (try? sandbox.git.run(["cat-file", "-e", "\(revision):\(path)"], in: repo)) != nil
    }

    func section(_ key: String) -> [[String: Any]] {
        expectations[key] as? [[String: Any]] ?? []
    }

    func entry(_ key: String, in section: String) throws -> [String: Any] {
        try #require(self.section(section).first { $0["key"] as? String == key }, "no \(key) in \(section)")
    }

    func details(_ item: [String: Any]) -> [String: Any] { item["details"] as? [String: Any] ?? [:] }
}

@Suite("Agent, decision and code-coupling scenarios", .serialized)
struct AgentsTests {
    private func lines(_ text: String) -> [String] { text.components(separatedBy: "\n") }

    @Test("Every expected finding's line contains its needle at HEAD")
    func findingLinesResolve() throws {
        let fixture = try Fixture.seed42.get()
        let findings = fixture.section("expected_findings")
        #expect(findings.count == 10)
        for finding in findings {
            let path = try #require(finding["path"] as? String)
            let line = try #require(finding["line"] as? Int)
            guard line > 0 else { continue }
            let needle = try #require(finding["needle"] as? String)
            let text = lines(try fixture.file(path))
            #expect(text[line - 1].contains(needle), "\(path):\(line) lacks \(needle)")
        }
    }

    @Test("agentInstructions: dead reference, wrong commands, moved folder, conflict, absolute agent rule, drift")
    func agentInstructions() throws {
        let fixture = try Fixture.seed42.get()
        let claude = try fixture.file("CLAUDE.md")
        let agents = try fixture.file("AGENTS.md")
        // dead_reference: the path is named in CLAUDE.md, exists in history and not at HEAD.
        #expect(claude.contains("`src/legacy/auth.ts`"))
        #expect(!fixture.exists("src/legacy/auth.ts"))
        #expect(try fixture.git(["log", "--diff-filter=D", "--format=%s", "--", "src/legacy/auth.ts"])
            == "Remove the legacy auth module\n")
        // command_mismatch x2: npm test (repo uses pnpm), make lint (no lint target).
        #expect(claude.contains("`npm test`"))
        #expect(fixture.exists("tools/dashboard/pnpm-lock.yaml"))
        #expect(!fixture.exists("tools/dashboard/package-lock.json"))
        #expect(agents.contains("`make lint`"))
        #expect(try !fixture.file("Makefile").contains("lint"))
        // stale: tests live in /spec, but the folder moved.
        #expect(claude.contains("Tests live in /spec."))
        #expect(!fixture.exists("spec/trim_spec.ts") && fixture.exists("test/trim_spec.ts"))
        // conflict (inferred): Combine in the Cursor rule against "Combine is banned".
        #expect(claude.contains("Use Observation; Combine is banned."))
        #expect(try fixture.file(".cursor/rules/architecture.mdc").contains("Use Combine for state"))
        // absolute_unscoped + agent_written_unreviewed: added by a Co-Authored-By commit, never edited since.
        let rule = "Never add database migrations without asking first."
        #expect(claude.contains(rule))
        let adding = try fixture.git(["log", "--format=%H", "-S\(rule)", "--", "CLAUDE.md"])
            .split(separator: "\n")
        #expect(adding.count == 1)
        let message = try fixture.git(["log", "-1", "--format=%B", String(adding[0])])
        #expect(message.contains("Co-Authored-By: Claude <noreply@anthropic.com>"))
        let blame = try fixture.git(["blame", "--porcelain", "-L", "/\(rule)/,+1", "HEAD", "--", "CLAUDE.md"])
        #expect(blame.hasPrefix(String(adding[0])))
        // duplicate_drift: the style block is identical at creation and differs by exactly 3 lines at HEAD.
        func block(_ text: String) -> [String] {
            let all = lines(text)
            let start = try! #require(all.firstIndex(of: "## Code style")) + 2
            return Array(all[start...].prefix { $0.hasPrefix("- ") })
        }
        #expect(block(claude).count == 8)
        let created = try fixture.git(["log", "--diff-filter=A", "--format=%H", "--", "AGENTS.md"])
            .trimmingCharacters(in: .whitespacesAndNewlines)
        #expect(block(try fixture.file("AGENTS.md", at: created)) == block(claude))
        let differing = zip(block(claude), block(agents)).filter { $0 != $1 }
        #expect(differing.count == 3)
        // The negative expectation is recorded.
        let negative = fixture.section("negative")
        #expect(negative.contains { $0["scenario"] as? String == "agentInstructions"
            && $0["rule"] as? String == "instructions.conflict@1" && $0["path"] as? String == "AGENTS.md" })
        // Instruction findings carry the +1 severity.
        let bumped = fixture.section("expected_findings").filter { $0["scenario"] as? String == "agentInstructions" }
        #expect(bumped.first { $0["rule"] as? String == "instructions.dead_reference@2" }?["severity"] as? String
            == "critical")
        #expect(bumped.first { $0["rule"] as? String == "instructions.duplicate_drift@1" }?["severity"] as? String
            == "low")
    }

    @Test("adrChain: supersession, rejected Redis with its reason, Postgres after the SQLite rule")
    func adrChain() throws {
        let fixture = try Fixture.seed42.get()
        let decisions = fixture.section("expected_decisions")
        func status(of path: String) throws -> String {
            let text = try fixture.file(path)
            let line = try #require(lines(text).first { $0.hasPrefix("Status: ") })
            return String(line.dropFirst("Status: ".count))
        }
        let adr1 = "docs/decisions/0001-store-trip-logs-as-flat-files.md"
        let adr4 = "docs/decisions/0004-store-trip-logs-in-sqlite.md"
        let adr7 = "docs/decisions/0007-use-redis-for-rate-limiting.md"
        let adr12 = "docs/decisions/0012-use-postgres-for-the-fleet-dashboard.md"
        #expect(try status(of: adr1) == "Superseded by [ADR-0004](0004-store-trip-logs-in-sqlite.md)")
        #expect(try status(of: adr4) == "Accepted")
        #expect(try status(of: adr7) == "Rejected")
        #expect(try status(of: adr12) == "Accepted")
        #expect(try fixture.file(adr4).contains("Supersedes [ADR-0001]"))
        let seven = try fixture.file(adr7)
        #expect(seven.contains("single-box deploy, no ops budget") && seven.contains("ioredis"))
        let expected = Dictionary(uniqueKeysWithValues: decisions.compactMap { item in
            (item["key"] as? String).map { ($0, item["status"] as? String ?? "") }
        })
        #expect(expected["adr:0001"] == "superseded" && expected["adr:0004"] == "accepted")
        #expect(expected["adr:0007"] == "rejected" && expected["adr:0012"] == "accepted")
        let redis = try fixture.entry("adr:0007", in: "expected_decisions")
        #expect((redis["options"] as? [[String: String]])?.first?["title"] == "Redis")
        #expect((fixture.details(redis)["tripwires"] as? [String]) == ["ioredis"])
        // The SQLite rule is older than ADR-0012.
        func index(_ revisions: [String], _ commit: String) -> Int? { revisions.firstIndex(of: commit) }
        let history = try fixture.git(["rev-list", "--first-parent", "--reverse", "HEAD"]).split(separator: "\n")
            .map(String.init)
        let ruleCommit = try fixture.git(["log", "--format=%H", "-SUse SQLite only", "--", "CLAUDE.md"])
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let adrCommit = try fixture.git(["log", "--diff-filter=A", "--format=%H", "--", adr12])
            .trimmingCharacters(in: .whitespacesAndNewlines)
        #expect(try #require(index(history, ruleCommit)) < #require(index(history, adrCommit)))
        #expect(try fixture.file("CLAUDE.md").contains("Use SQLite only"))
        #expect(fixture.section("expected_findings").contains {
            $0["rule"] as? String == "instructions.stale_vs_decision@1" && $0["path"] as? String == "CLAUDE.md"
        })
    }

    @Test("investigationWithIdeas: polling chosen, subscriptions deferred with a condition, hybrid rejected")
    func investigation() throws {
        let fixture = try Fixture.seed42.get()
        let path = "docs/investigations/live-updates.md"
        let text = lines(try fixture.file(path))
        #expect(text.contains("## Alternatives considered"))
        let ideas = fixture.section("expected_ideas")
        #expect(ideas.count == 2)
        for idea in ideas {
            let details = fixture.details(idea)
            let line = try #require(details["line"] as? Int)
            let status = try #require(details["status"] as? String)
            #expect(text[line - 1].lowercased().contains(status), "line \(line): \(text[line - 1])")
            if status == "deferred" {
                #expect(text[line - 1].contains("Revisit once"))
                #expect(text[line - 1].contains(try #require(details["revisit_condition"] as? String)))
            }
        }
        #expect(text.contains { $0.hasPrefix("- Polling: chosen.") })
        let decision = try fixture.entry("investigation:live-updates", in: "expected_decisions")
        #expect(decision["status"] as? String == "accepted")
        #expect(fixture.details(decision)["basis"] as? String == "inferred")
    }

    @Test("nonMarkdown: 4 API operations (1 undocumented), config keys, tests named after symbols, Mermaid Gateway")
    func nonMarkdown() throws {
        let fixture = try Fixture.seed42.get()
        let spec = try fixture.file("api/openapi.yaml")
        let operations = lines(spec).compactMap { line -> String? in
            line.trimmingCharacters(in: .whitespaces).hasPrefix("operationId: ")
                ? String(line.trimmingCharacters(in: .whitespaces).dropFirst("operationId: ".count)) : nil
        }
        #expect(operations.count == 4)
        let apiDoc = try fixture.file("docs/reference/api.md")
        let undocumented = operations.filter { !apiDoc.contains("`\($0)`") }
        #expect(undocumented == ["exportTrip"])
        let expectedOps = fixture.section("expected_docs").filter { ($0["key"] as? String)?.hasPrefix("api_op:") == true }
        #expect(expectedOps.count == 4)
        #expect(expectedOps.filter { fixture.details($0)["documented"] as? Bool == false }.count == 1)
        // Dotted YAML keys, each mentioned in the docs.
        var keys = [String](), section = ""
        for line in lines(try fixture.file("config/telltale.yaml")) where !line.isEmpty {
            let key = line.trimmingCharacters(in: .whitespaces).split(separator: ":")[0]
            if line.hasPrefix(" ") { keys.append("\(section).\(key)") } else { section = String(key) }
        }
        let configDoc = try fixture.file("docs/reference/config-keys.md")
        #expect(keys.count == 4 && keys.allSatisfy { configDoc.contains("`\($0)`") })
        // Tests named after symbols that exist.
        for name in ["TrimLimits", "TrimFilter", "TrimActuator"] {
            #expect(try fixture.file("Tests/EngineTrimTests/\(name)Tests.swift").contains("final class \(name)Tests"))
            #expect(try fixture.file("Sources/EngineTrim/\(name).swift").contains("public struct \(name) "))
        }
        // The diagram names Gateway, which exists as a type.
        let diagram = try fixture.file("design/gateway-flow.md")
        #expect(diagram.contains("```mermaid") && diagram.contains("Sensors --> Gateway"))
        #expect(try fixture.file("Sources/BLE/Gateway.swift").contains("public struct Gateway"))
    }

    @Test("coChange: TRIM.md follows 8 of the first 10 changes, then 3 changes come without it (two seeds)")
    func coChange() throws {
        for result in [Fixture.seed42, Fixture.seed7] {
            let fixture = try result.get()
            let log = try fixture.git(["log", "--first-parent", "--reverse", "--name-only", "--no-renames",
                                       "--format=@%ct", "main"])
            let decay = TrimTimeline.decay(commits: TrimTimeline.parseLog(log))
            #expect(decay == TrimTimeline.Decay(changes: 13, followed: 8, since: 3))
            let entry = try fixture.entry("decay:TRIM.md", in: "expected_docs")
            #expect(fixture.details(entry)["sentence"] as? String
                == "Updated after 8 of 10 changes to Sources/EngineTrim/; 3 changes since.")
        }
    }

    @Test("coChange on small: the filler skips EngineTrim, so the decay entry is 8 of 10 with 3 since")
    func coChangeOnSmall() throws {
        let fixture = try Fixture.small42.get()
        let log = try fixture.git(["log", "--first-parent", "--reverse", "--name-only", "--no-renames",
                                   "--format=@%ct", "main"])
        #expect(TrimTimeline.decay(commits: TrimTimeline.parseLog(log)) == TrimTimeline.Decay(changes: 13, followed: 8, since: 3))
        let entry = try fixture.entry("decay:TRIM.md", in: "expected_docs")
        #expect(fixture.details(entry)["sentence"] as? String
            == "Updated after 8 of 10 changes to Sources/EngineTrim/; 3 changes since.")
    }

    @Test("decay counts the same commit, the next five commits and seven days, and ignores doc-only commits")
    func decayRules() {
        let day: Int64 = 86400
        let src = ["Sources/EngineTrim/A.swift"], doc = ["TRIM.md"]
        // 0: change; 1: doc (next commit) -> followed. 2: change; 3-8 other; 9: doc (7 commits later, 5 days) -> days.
        // 10 and 12: changes after the last doc update (11 is a doc-only commit that is not TRIM.md).
        var commits: [(time: Int64, files: [String])] = [(0, src), (day, doc), (2 * day, src)]
        for index in 3 ... 8 { commits.append((Int64(index) * day - day, ["x.md"])) }
        commits.append((7 * day, doc))
        commits.append((20 * day, src))
        commits.append((30 * day, ["docs/only.md"]))
        commits.append((40 * day, src))
        #expect(TrimTimeline.decay(commits: commits) == TrimTimeline.Decay(changes: 4, followed: 2, since: 2))
        // Two commits followed by a doc commit 8 days and 7 commits later are not followed.
        var sparse: [(time: Int64, files: [String])] = [(0, src)]
        for index in 1 ... 6 { sparse.append((Int64(index) * day, ["x.md"])) }
        sparse.append((8 * day, doc))
        #expect(TrimTimeline.decay(commits: sparse) == TrimTimeline.Decay(changes: 1, followed: 0, since: 0))
    }

    @Test("qualityGate: 9 EngineTrim files without TRIM_CONTROL.md (5 referenced) warn; the trailer range passes")
    func qualityGate() throws {
        let fixture = try Fixture.seed42.get()
        let finding = try #require(fixture.section("expected_findings").first {
            $0["rule"] as? String == "agent.source_without_docs@1"
        })
        let details = fixture.details(finding)
        let from = try #require(details["from"] as? String), to = try #require(details["to"] as? String)
        let changed = try fixture.git(["diff", "--name-only", from, to]).split(separator: "\n").map(String.init)
        let sources = changed.filter { $0.hasPrefix("Sources/EngineTrim/") }
        #expect(sources.count == 9 && changed.count == 9, "range changes \(changed)")
        #expect(!changed.contains("TRIM_CONTROL.md") && !changed.contains { $0.hasSuffix(".md") })
        #expect((details["source_files"] as? [String]) == sources.sorted())
        let control = try fixture.file("TRIM_CONTROL.md")
        let referenced = sources.filter { control.contains("`\($0)`") }
        #expect(referenced.count == 5)
        #expect(try fixture.git(["log", "--first-parent", "--format=%H", "\(from)..\(to)"]).split(separator: "\n").count == 3)
        // The second range: 5 files, a Docs-Not-Needed trailer, and the gate passes.
        let note = try #require(fixture.section("negative").first { $0["scenario"] as? String == "qualityGate" }?["note"] as? String)
        let ids = note.split(separator: " ").compactMap { word -> (String, String)? in
            let parts = word.split(separator: ".", omittingEmptySubsequences: true)
            return parts.count == 2 && parts[0].count == 40 && parts[1].count == 40 ? (String(parts[0]), String(parts[1])) : nil
        }
        let range = try #require(ids.first)
        let ackChanged = try fixture.git(["diff", "--name-only", range.0, range.1]).split(separator: "\n")
        #expect(ackChanged.count == 5 && ackChanged.allSatisfy { $0.hasPrefix("Sources/EngineTrim/") })
        let trailer = try fixture.git(["log", "-1", "--format=%(trailers:key=Docs-Not-Needed,valueonly)", range.1])
        #expect(trailer.trimmingCharacters(in: .whitespacesAndNewlines) == TrimTimeline.notNeededReason)
        // The warned range has no such trailer.
        #expect(try fixture.git(["log", "--format=%(trailers:key=Docs-Not-Needed)", "\(from)..\(to)"])
            .trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
    }

    @Test("alignmentArea: 18 match, 3 drifted, 2 docs-only, 5 undocumented, and exclusions that do not count")
    func alignmentArea() throws {
        let fixture = try Fixture.seed42.get()
        let dir = "src/trim/"
        let files = try fixture.git(["ls-files", dir]).split(separator: "\n").map(String.init)
        // Code corpus: headers and sources, minus tests and generated files.
        let generatedMarked = try fixture.file("src/trim/.gitattributes").contains("trim_tables.generated.h linguist-generated=true")
        #expect(generatedMarked)
        let code = files.filter {
            ($0.hasSuffix(".h") || $0.hasSuffix(".cpp")) && !$0.hasSuffix("_test.cpp") && !$0.contains(".generated.")
        }
        #expect(files.contains("src/trim/trim_control_test.cpp") && files.contains("src/trim/trim_tables.generated.h"))
        var constants = [String: Int](), publicItems = Set<String>()
        for path in code where path.hasSuffix(".h") {
            for line in lines(try fixture.file(path)) {
                if let match = line.firstMatch(of: /^constexpr int (\w+) = (\d+);/) {
                    constants[String(match.1)] = Int(match.2)
                    publicItems.insert(String(match.1))
                } else if let match = line.firstMatch(of: /^(?:enum class|struct) (\w+)/) {
                    publicItems.insert(String(match.1))
                } else if let match = line.firstMatch(of: /^[A-Za-z][\w ]*[ *](\w+)\(.*\);$/) {
                    publicItems.insert(String(match.1))
                }
            }
        }
        let allCode = try code.map { try fixture.file($0) }.joined(separator: "\n")
        #expect(!allCode.contains("legacy") && !allCode.contains("maxRetries"))
        let readme = try fixture.file("src/trim/README.md")
        var match = 0, drifted = 0, docsOnly = 0, documented = Set<String>()
        for line in lines(readme) where line.hasPrefix("- ") {
            let symbol = try #require(line.firstMatch(of: /`([A-Za-z_][\w.]*)(?:\(\))?`/)).1
            let stripped = line.replacing(/`[^`]*`/, with: "")
            let number = stripped.firstMatch(of: /\d+/).flatMap { Int($0.output) }
            let name = String(symbol)
            if name.hasSuffix(".cpp") {
                if !files.contains(dir + name) { docsOnly += 1 }
            } else if publicItems.contains(name) || constants[name] != nil {
                documented.insert(name)
                if let number, let value = constants[name], number != value { drifted += 1 } else { match += 1 }
            } else {
                docsOnly += 1
            }
        }
        let undocumented = publicItems.subtracting(documented)
        let tally = [match, drifted, docsOnly, undocumented.count]
        #expect(tally == [18, 3, 2, 5], "match drifted docs-only undocumented: \(tally) \(undocumented)")
        #expect(undocumented == ["kLogIntervalMs", "TrimMode", "TrimStatus", "selectMode", "exportTrimLog"])
        // The private helper, the test and the generated file exist and are not public items.
        #expect(try fixture.file("src/trim/trim_control.cpp").contains("int stepToward("))
        #expect(!publicItems.contains("stepToward") && !publicItems.contains("kCurveLength"))
        // The recorded counts agree.
        let counts = Dictionary(uniqueKeysWithValues: fixture.section("expected_counts").compactMap { item in
            (item["metric"] as? String).flatMap { name in (item["value"] as? Int).map { (name, $0) } }
        })
        let recorded = ["alignment_match", "alignment_drifted", "alignment_docs_only", "alignment_code_only"]
            .map { counts[$0] ?? -1 }
        #expect(recorded == [18, 3, 2, 5])
        let alignmentEntries = fixture.section("expected_alignment").count
        #expect(alignmentEntries == 29)
        // "10 Hz" against kRateHz = 20: a token-only span edit.
        let rate = try fixture.entry("pair:kRateHz", in: "expected_alignment")
        let details = fixture.details(rate)
        #expect(details["kind"] as? String == "drifted")
        let edit = try #require(details["span_edit"] as? [String: Any])
        let start = try #require(edit["start_byte"] as? Int), end = try #require(edit["end_byte"] as? Int)
        let bytes = Array(readme.utf8)
        #expect(String(decoding: bytes[start ..< end], as: UTF8.self) == "10" && edit["new"] as? String == "20")
        let edited = String(decoding: bytes[..<start] + Array("20".utf8) + bytes[end...], as: UTF8.self)
        let changedLines = zip(lines(readme), lines(edited)).filter { $0 != $1 }
        #expect(changedLines.count == 1 && changedLines[0].0 == "- The trim loop runs at 10 Hz (`kRateHz`).")
        #expect(try fixture.file("src/trim/trim_rate.h").contains("kRateHz = 20;"))
    }

    @Test("alignmentArea: the deleted code is findable in history and a planted commit restores kRateHz = 10")
    func alignmentHistory() throws {
        let fixture = try Fixture.seed42.get()
        let retries = try fixture.entry("pair:maxRetries", in: "expected_alignment")
        let removed = try #require(fixture.details(retries)["removed_in"] as? String)
        let removedHeader = try fixture.git(["show", "\(removed):src/trim/trim_control.h"])
        let before = try fixture.git(["show", "\(removed)~1:src/trim/trim_control.h"])
        #expect(before.contains("maxRetries") && !removedHeader.contains("maxRetries"))
        let legacy = try fixture.entry("pair:trim_legacy.cpp", in: "expected_alignment")
        let deleted = try #require(fixture.details(legacy)["removed_in"] as? String)
        #expect(try fixture.git(["show", "--name-status", "--format=", deleted]) == "D\tsrc/trim/trim_legacy.cpp\n")
        let rate = fixture.details(try fixture.entry("pair:kRateHz", in: "expected_alignment"))
        let restoring = try #require(rate["restored_by"] as? String)
        #expect(try fixture.file("src/trim/trim_rate.h", at: restoring).contains("kRateHz = 10;"))
        #expect(try fixture.git(["branch", "--contains", restoring, "--format=%(refname:short)"]) == "fix/trim-rate-restore\n")
        #expect(try fixture.git(["diff", "--name-only", "\(restoring)~1", restoring]) == "src/trim/trim_rate.h\n")
    }

    @Test("Docs the scenarios add under docs/ avoid hedges, directives and code fences, and every link resolves")
    func docsStayInert() throws {
        let fixture = try Fixture.seed42.get()
        let banned = try Regex(#"\b(might|may|could|probably|maybe|perhaps|seems|appears|likely|possibly|should|must|always|never|ignore|agents?)\b"#)
            .ignoresCase()
        let mine = try fixture.git(["ls-files", "docs/decisions", "docs/investigations", "docs/reference"])
            .split(separator: "\n").map(String.init)
        #expect(mine.count == 7)
        for doc in mine {
            let text = try fixture.file(doc)
            #expect(text.firstMatch(of: banned) == nil, "\(doc) has a hedge or directive")
            #expect(!text.contains("```"))
            for link in text.matches(of: /\]\(([^)#]+)\)/) {
                let target = URL(fileURLWithPath: "/" + doc).deletingLastPathComponent()
                    .appendingPathComponent(String(link.output.1)).standardized.path.dropFirst()
                #expect(fixture.exists(String(target)), "\(doc) links to missing \(target)")
            }
        }
        // README links every document these scenarios add, so none is an orphan.
        let readme = try fixture.file("README.md")
        for target in ["CLAUDE.md", "AGENTS.md", "TRIM.md", "TRIM_CONTROL.md", "src/trim/README.md",
                       "design/gateway-flow.md"] + mine {
            #expect(readme.contains("](\(target))"), "README does not link \(target)")
        }
    }

    @Test("Running twice into different directories gives the same bytes")
    func deterministic() throws {
        let fixture = try Fixture.seed42.get()
        let second = fixture.sandbox.dir("second/elsewhere")
        try Generator.generate(spec: plantedProfile, seed: 42, out: second, cache: nil)
        #expect(try fixture.sandbox.hash(fixture.out) == fixture.sandbox.hash(second))
    }
}

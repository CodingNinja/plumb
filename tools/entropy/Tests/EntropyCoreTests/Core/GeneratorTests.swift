@testable import EntropyCore
import Foundation
import Testing

/// Scratch directories and a git runner for tests.
final class TestSandbox {
    let root: URL
    let git: DeterministicGit

    init() throws {
        root = try Generator.makeScratch()
        git = try DeterministicGit(out: root, scratch: root.appendingPathComponent(".scratch"))
    }

    deinit {
        try? FileManager.default.removeItem(at: root)
    }

    func dir(_ name: String) -> URL {
        git.out.appendingPathComponent(name)
    }

    func run(_ arguments: [String], in directory: URL) throws -> String {
        try git.run(arguments, in: directory).stdoutText
    }

    func hash(_ directory: URL) throws -> String {
        let scratch = root.appendingPathComponent(".hash-\(directory.lastPathComponent)")
        defer { try? FileManager.default.removeItem(at: scratch) }
        try FileManager.default.createDirectory(at: scratch, withIntermediateDirectories: true)
        return try FixtureHash.compute(directory, scratch: scratch)
    }
}

/// A stub profile: three commits, nothing else.
let threeCommits = ProfileSpec(
    name: "test-three", primaryRepo: "demo", asOf: Registry.asOf,
    scenarios: [Scenario("three") { context in
        let repo = try context.createRepo("demo", mainLength: 3)
        repo.write("README.md", "# Demo\n", at: .slot(0))
        repo.write("docs/guide.md", "# Guide\n\nUse the timeout of 100 ms.\n", at: .slot(1))
        repo.delete("README.md", at: .fromEnd(0))
    }]
)

/// Exercises the whole model: anchors, fragments, a merged branch, a squashed branch, an unmerged branch with a
/// worktree, a rename + rewrite, agent trailers, needle expectations, a ledger seed and an output file.
let richProfile = ProfileSpec(
    name: "test-rich", primaryRepo: "demo", asOf: Registry.asOf,
    scenarios: [
        Scenario("base") { context in
            let repo = try context.createRepo("demo", mainLength: 12)
            try repo.anchor("guide", at: .slot(2))
            repo.fragment(file: "README.md", key: "a-intro", order: 0, text: "# Demo\n")
            repo.write("docs/guide.md", "# Guide\n\nThe timeout is 100 ms.\n", at: .anchor("guide"))
            repo.write("tools/run.sh", data: Data("#!/bin/sh\necho run\n".utf8), mode: .executable, at: .slot(1))
            repo.rename("docs/guide.md", to: "docs/handbook.md",
                        content: Data("# Handbook\n\nThe timeout is 100 ms.\nSee setup.\n".utf8),
                        at: .offset(.anchor("guide"), by: 3))
            let session = AgentSession(id: "s1", human: Identity.humans[1])
            repo.commit(at: .slot(4), CommitMeta(author: session.human, message: session.message("Add plan"),
                                                 trailers: session.trailers))
            repo.write("PLAN.md", "# Plan\n\n- [x] one\n", at: .slot(4))
            let merged = repo.branch("feature/merged", from: .slot(5))
            merged.commit(CommitMeta(author: Identity.humans[0], message: "Add notes"),
                          [.write("docs/notes.md", "# Notes\n")])
            merged.fate = .merged(at: .slot(7), deleteRef: false)
            let squashed = repo.branch("agent/ledger", from: .slot(6))
            squashed.commit(CommitMeta(author: Identity.humans[2], message: "Ledger design"),
                            [.write("LEDGER_DESIGN.md", "# Ledger\n")])
            squashed.fate = .squashed(at: .slot(8), deleteRef: true)
            let open = repo.branch("feature/can-decoder", from: .slot(9))
            open.commit(CommitMeta(author: Identity.humans[0], message: "Decoder docs"),
                        [.modify("docs/handbook.md") { _ in Data("# Handbook\n\nThe timeout is 50 ms.\n".utf8) }])
            repo.worktree(folder: "demo-wt", branch: "feature/can-decoder",
                          edits: [("docs/handbook.md", Data("# Handbook\n\nDirty edit.\n".utf8))])
            try context.expect(rule: "test.rule@1", path: "docs/handbook.md", line: .needle("100 ms"),
                               severity: .high, basis: .observed)
        },
        Scenario("second") { context in
            let repo = try context.primaryRepo()
            repo.fragment(file: "README.md", key: "b-setup", order: 1,
                          versions: [(.slot(3), "## Setup\n\nRun make.\n"), (.fromEnd(1), nil)])
            try context.expect(rule: "test.branch@1", path: "docs/handbook.md", line: .needle("50 ms"),
                               severity: .medium, basis: .inferred, snapshot: .branch("feature/can-decoder"))
            try context.expect(rule: "test.dirty@1", path: "docs/handbook.md", line: .needle("Dirty"),
                               severity: .low, basis: .observed, snapshot: .worktree("demo-wt"))
            try context.expect(rule: "test.doc@1", path: "PLAN.md", line: .document, severity: .info,
                               basis: .hypothesis)
            context.afterImport { env in
                let demo = try env.primaryRepo()
                var seed = LedgerSeed(scenario: "second", repo: "demo", seed: env.seed)
                let content = demo.content("PLAN.md") ?? Data()
                let docID = try DocID.committed(originCommitOID: demo.oid(at: .slot(4)), originPath: "PLAN.md")
                let capturedAt = try demo.date(at: .fromEnd(0)) * 1000
                seed.docAnchors.append(DocAnchorRow(repoID: seed.repository.id, docID: docID, path: "PLAN.md",
                                                    content: content, format: .sha1, capturedAt: capturedAt))
                try env.writeLedgerSeed(seed)
                try env.writeFile("transcripts/demo.jsonl", "{\"cwd\":\"/placeholder/demo\"}\n")
                env.record { $0.negative.append(NegativeExpectation(scenario: "second", rule: "x@1", note: "none")) }
            }
        },
    ]
)

@Suite("Generator", .serialized)
struct GeneratorTests {
    @Test("A stub profile builds a 3-commit repository that git fsck finds clean")
    func threeCommitRepo() throws {
        let sandbox = try TestSandbox()
        let out = sandbox.dir("out")
        try Generator.generate(spec: threeCommits, seed: 42, out: out, cache: nil)
        let repo = out.appendingPathComponent("demo")
        #expect(try sandbox.run(["rev-list", "--count", "main"], in: repo) == "3\n")
        _ = try sandbox.git.run(["fsck", "--strict", "--no-dangling"], in: repo)
        #expect(try sandbox.run(["status", "--porcelain"], in: repo).isEmpty)
        #expect(!FileManager.default.fileExists(atPath: repo.appendingPathComponent("README.md").path))
        let log = try sandbox.run(["log", "--format=%an|%aI"], in: repo)
        #expect(log.split(separator: "\n").allSatisfy { $0.hasSuffix("+00:00") })
        let expectations = try Data(contentsOf: out.appendingPathComponent("expectations.json"))
        #expect(String(decoding: expectations, as: UTF8.self).contains("\"as_of\": \"2026-11-01T00:00:00Z\""))
    }

    @Test("Running twice into different directories gives byte-identical output")
    func runTwiceIdentical() throws {
        let sandbox = try TestSandbox()
        let first = sandbox.dir("first/out")
        let second = sandbox.dir("second/elsewhere")
        try Generator.generate(spec: richProfile, seed: 7, out: first, cache: nil)
        try Generator.generate(spec: richProfile, seed: 7, out: second, cache: nil)
        #expect(try sandbox.hash(first) == sandbox.hash(second))
        for repo in ["demo", "demo-wt"] {
            let left = try sandbox.run(["log", "--all", "--format=raw"], in: first.appendingPathComponent(repo))
            let right = try sandbox.run(["log", "--all", "--format=raw"], in: second.appendingPathComponent(repo))
            #expect(left == right)
        }
        for file in ["expectations.json", "ledger-seed/second.json", ".entropy"] {
            #expect(try Data(contentsOf: first.appendingPathComponent(file))
                == Data(contentsOf: second.appendingPathComponent(file)))
        }
        let other = sandbox.dir("third")
        try Generator.generate(spec: richProfile, seed: 8, out: other, cache: nil)
        #expect(try sandbox.hash(other) != sandbox.hash(first))
    }

    @Test("The rich plan produces the planned history, refs, worktree and resolved expectations")
    func richPlan() throws {
        let sandbox = try TestSandbox()
        let out = sandbox.dir("out")
        try Generator.generate(spec: richProfile, seed: 7, out: out, cache: nil)
        let repo = out.appendingPathComponent("demo")
        _ = try sandbox.git.run(["fsck", "--strict", "--no-dangling"], in: repo)
        // 12 main-line commits + 1 merged branch commit; the squashed branch is gone.
        #expect(try sandbox.run(["rev-list", "--count", "main"], in: repo) == "13\n")
        #expect(try sandbox.run(["rev-list", "--count", "--first-parent", "main"], in: repo) == "12\n")
        let branches = try sandbox.run(["for-each-ref", "--format=%(refname:short)", "refs/heads"], in: repo)
        #expect(branches == "feature/can-decoder\nfeature/merged\nmain\n")
        #expect(try sandbox.run(["show", "main:LEDGER_DESIGN.md"], in: repo) == "# Ledger\n")
        #expect(try sandbox.run(["ls-files", "-s", "tools/run.sh"], in: repo).hasPrefix("100755"))
        let agentMessage = try sandbox.run(["log", "-1", "--format=%B", "main~7"], in: repo)
        #expect(agentMessage.contains("Co-Authored-By: Claude <noreply@anthropic.com>"))
        #expect(agentMessage.contains(AgentSession.generatedLine))
        // README: intro only at HEAD (the setup section was removed one commit before HEAD).
        #expect(try sandbox.run(["show", "main:README.md"], in: repo) == "# Demo\n")
        #expect(try sandbox.run(["show", "main~2:README.md"], in: repo) == "# Demo\n\n## Setup\n\nRun make.\n")
        let worktree = out.appendingPathComponent("demo-wt")
        #expect(try sandbox.run(["status", "--porcelain"], in: worktree) == " M docs/handbook.md\n")

        let data = try Data(contentsOf: out.appendingPathComponent("expectations.json"))
        let expectations = try JSONDecoder.snake.decode(Expectations.self, from: data)
        let byRule = Dictionary(uniqueKeysWithValues: expectations.expectedFindings.map { ($0.rule, $0) })
        #expect(byRule["test.rule@1"]?.line == 3)
        #expect(byRule["test.rule@1"]?.defaultState == .confirmed)
        #expect(byRule["test.branch@1"]?.snapshot == "branch:feature/can-decoder")
        #expect(byRule["test.branch@1"]?.defaultState == .suspected)
        #expect(byRule["test.dirty@1"]?.line == 3)
        #expect(byRule["test.doc@1"]?.line == 0)
        #expect(expectations.negative.count == 1)
        let seed = try JSONDecoder.snake.decode(
            LedgerSeed.self, from: Data(contentsOf: out.appendingPathComponent("ledger-seed/second.json"))
        )
        let planOID = try sandbox.run(["rev-parse", "main~7"], in: repo).trimmingCharacters(in: .newlines)
        #expect(seed.docAnchors.first?.docId == DocID.committed(originCommitOID: planOID, originPath: "PLAN.md"))
        let blob = try sandbox.run(["rev-parse", "main:PLAN.md"], in: repo).trimmingCharacters(in: .newlines)
        #expect(seed.docAnchors.first?.contentOid == blob)
    }

    @Test("A needle that is missing or not unique fails the run")
    func needleErrors() throws {
        let sandbox = try TestSandbox()
        for needle in ["absent", "o"] {
            let spec = ProfileSpec(name: "test-needle", primaryRepo: "demo", asOf: nil, scenarios: [
                Scenario("needle") { context in
                    let repo = try context.createRepo("demo", mainLength: 1)
                    repo.write("a.md", "one\ntwo\n", at: .slot(0))
                    try context.expect(rule: "r@1", path: "a.md", line: .needle(needle), severity: .low,
                                       basis: .observed)
                },
            ])
            #expect(throws: ExpectationError.self) {
                try Generator.generate(spec: spec, seed: 1, out: sandbox.dir("needle-\(needle)"), cache: nil)
            }
        }
    }

    @Test("Output that embeds the absolute output path is rejected")
    func absolutePathAudit() throws {
        let sandbox = try TestSandbox()
        let spec = ProfileSpec(name: "test-audit", primaryRepo: nil, asOf: nil, scenarios: [
            Scenario("leak") { context in
                context.afterImport { env in try env.writeFile("transcripts/x.jsonl", env.out.path) }
            },
        ])
        #expect(throws: OutputError.self) {
            try Generator.generate(spec: spec, seed: 1, out: sandbox.dir("leak"), cache: nil)
        }
    }

    @Test("A non-entropy directory is never replaced")
    func refusesForeignDirectory() throws {
        let sandbox = try TestSandbox()
        let out = sandbox.dir("foreign")
        try FileManager.default.createDirectory(at: out, withIntermediateDirectories: true)
        try Data("keep".utf8).write(to: out.appendingPathComponent("mine.txt"))
        #expect(throws: OutputError.self) { try Generator.generate(spec: threeCommits, seed: 1, out: out, cache: nil) }
        #expect(FileManager.default.fileExists(atPath: out.appendingPathComponent("mine.txt").path))
    }

    @Test("A cache hit equals a cold run and relocates worktrees")
    func cacheHit() throws {
        let sandbox = try TestSandbox()
        let cache = CacheConfig(root: sandbox.dir("cache"), sourceFingerprint: "test")
        let cold = sandbox.dir("cold")
        let warm = sandbox.dir("warm")
        #expect(try Generator.generate(spec: richProfile, seed: 7, out: cold, cache: cache).cacheHit == false)
        #expect(try Generator.generate(spec: richProfile, seed: 7, out: warm, cache: cache).cacheHit == true)
        #expect(try sandbox.hash(cold) == sandbox.hash(warm))
        let list = try sandbox.run(["worktree", "list", "--porcelain"], in: warm.appendingPathComponent("demo"))
        #expect(list.contains("/warm/demo-wt\n") && !list.contains("/cold/"))
        let pointer = try String(contentsOf: warm.appendingPathComponent("demo-wt/.git"), encoding: .utf8)
        #expect(pointer.contains("/warm/demo/.git/worktrees/") && !pointer.contains("/cold/"))
        #expect(try sandbox.run(["status", "--porcelain"], in: warm.appendingPathComponent("demo-wt"))
            == " M docs/handbook.md\n")
        let changed = CacheConfig(root: cache.root, sourceFingerprint: "changed sources")
        #expect(try Generator.generate(spec: richProfile, seed: 7, out: warm, cache: changed).cacheHit == false)
    }

    @Test("The fixture hash ignores location but sees untracked and dirty bytes")
    func hashStability() throws {
        let sandbox = try TestSandbox()
        let out = sandbox.dir("hash")
        try Generator.generate(spec: threeCommits, seed: 42, out: out, cache: nil)
        let before = try sandbox.hash(out)
        #expect(try sandbox.hash(out) == before)
        let untracked = out.appendingPathComponent("demo/notes.txt")
        try Data("one".utf8).write(to: untracked)
        let withUntracked = try sandbox.hash(out)
        #expect(withUntracked != before)
        try Data("two".utf8).write(to: untracked)
        #expect(try sandbox.hash(out) != withUntracked)
        try FileManager.default.removeItem(at: untracked)
        #expect(try sandbox.hash(out) == before)
        try Data("changed\n".utf8).write(to: out.appendingPathComponent("demo/docs/guide.md"))
        #expect(try sandbox.hash(out) != before)
    }
}

extension JSONDecoder {
    static var snake: JSONDecoder {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return decoder
    }
}

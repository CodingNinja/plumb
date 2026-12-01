@testable import EntropyCore
import Foundation
import Testing

/// The history scenarios on their own: telltale planned with the two merged-branch commits counted in 420.
let historyOnlyProfile = ProfileSpec(
    name: "test-history", primaryRepo: "telltale", asOf: Registry.asOf, scenarios: HistoryScenarios.all,
    setup: { context in try context.createRepo("telltale", mainLength: 418) }
)

final class HistoryFixture: @unchecked Sendable {
    let sandbox: TestSandbox
    let out: URL
    let expectations: Expectations

    init(seed: UInt64) throws {
        sandbox = try TestSandbox()
        out = sandbox.dir("out")
        try Generator.generate(spec: historyOnlyProfile, seed: seed, out: out, cache: nil)
        expectations = try JSONDecoder.snake.decode(
            Expectations.self, from: Data(contentsOf: out.appendingPathComponent("expectations.json")))
    }

    static let shared: Result<HistoryFixture, Error> = Result { try HistoryFixture(seed: 42) }
    static func get() throws -> HistoryFixture { try shared.get() }

    func url(_ folder: String) -> URL { out.appendingPathComponent(folder) }

    func git(_ folder: String, _ arguments: [String]) throws -> String {
        try sandbox.run(arguments, in: url(folder)).trimmingCharacters(in: .whitespacesAndNewlines)
    }

    func lines(_ folder: String, _ arguments: [String]) throws -> [String] {
        try git(folder, arguments).split(separator: "\n").map(String.init)
    }

    func seed(_ scenario: String) throws -> LedgerSeed {
        try JSONDecoder.snake.decode(
            LedgerSeed.self, from: Data(contentsOf: out.appendingPathComponent("ledger-seed/\(scenario).json")))
    }

    func alias(_ scenario: String) throws -> ExpectedAlias {
        let found = (expectations.expectedAliases ?? []).filter { $0.scenario == scenario }
        try #require(found.count == 1)
        return found[0]
    }

    /// Unreachable commits that add `path` and have no parent on that path: the pre-rebase / branch-era commits.
    func unreachableCommits(in folder: String) throws -> [String] {
        try lines(folder, ["fsck", "--unreachable", "--no-reflogs", "--no-progress"])
            .compactMap { line in line.hasPrefix("unreachable commit ") ? String(line.dropFirst(19)) : nil }
    }

    /// The oldest unreachable commit that adds `path`.
    func firstBranchCommit(adding path: String) throws -> String {
        let adders = try unreachableCommits(in: "telltale").filter { oid in
            try lines("telltale", ["diff-tree", "--no-commit-id", "--name-status", "-r", "--root", oid])
                .contains("A\t\(path)")
        }
        let dated = try adders.map { (oid: $0, date: Int(try git("telltale", ["log", "-1", "--format=%ct", $0])) ?? 0) }
        return try #require(dated.min { ($0.date, $0.oid) < ($1.date, $1.oid) }).oid
    }
}

@Suite("History scenarios", .serialized)
struct HistoryScenariosTests {
    @Test("All four repositories pass git fsck")
    func fsck() throws {
        let fixture = try HistoryFixture.get()
        for folder in ["telltale", "telltale-shallow", "telltale-rewritten", "telltale-wt-can"] {
            let result = try fixture.sandbox.git.run(["fsck", "--strict", "--no-progress"], in: fixture.url(folder),
                                                     allowFailure: true)
            #expect(result.status == 0, "\(folder): \(String(decoding: result.stderr, as: UTF8.self))")
        }
        #expect(try fixture.git("telltale", ["rev-list", "--count", "main"]) == "420")
    }

    // MARK: branches

    @Test("feature/can-decoder holds two new documents and one modified, and disagrees with main about the timeout")
    func canDecoderBranch() throws {
        let fixture = try HistoryFixture.get()
        let status = try fixture.lines("telltale", ["diff", "--name-status", "main...feature/can-decoder"])
        #expect(status.sorted() == ["A\tdocs/can/error-handling.md", "A\tdocs/can/frame-layout.md",
                                    "M\tdocs/can-decoder-timeouts.md"])
        #expect(try fixture.git("telltale", ["rev-list", "--count", "main..feature/can-decoder"]) == "3")
        let onMain = try fixture.git("telltale", ["show", "main:docs/can-decoder-timeouts.md"])
        let onBranch = try fixture.git("telltale", ["show", "feature/can-decoder:docs/can-decoder-timeouts.md"])
        #expect(onMain.contains("timeout 100 ms") && !onMain.contains("timeout 50 ms"))
        #expect(onBranch.contains("timeout 50 ms") && !onBranch.contains("timeout 100 ms"))
        let mainPaths = try fixture.lines("telltale", ["ls-tree", "-r", "--name-only", "main"])
        #expect(!mainPaths.contains { $0.hasPrefix("docs/can/") })
    }

    @Test("The branch is not an ancestor of main; the other branch is merged with a real merge commit")
    func mergeState() throws {
        let fixture = try HistoryFixture.get()
        let unmerged = try fixture.sandbox.git.run(["merge-base", "--is-ancestor", "feature/can-decoder", "main"],
                                                   in: fixture.url("telltale"), allowFailure: true)
        #expect(unmerged.status == 1)
        let merged = try fixture.sandbox.git.run(["merge-base", "--is-ancestor", "feature/ci-notes", "main"],
                                                 in: fixture.url("telltale"), allowFailure: true)
        #expect(merged.status == 0)
        let merges = try fixture.lines("telltale", ["rev-list", "--merges", "main"])
        #expect(merges.count == 1)
        #expect(try fixture.git("telltale", ["log", "-1", "--format=%s", merges[0]]) == "Merge branch 'feature/ci-notes'")
        #expect(try fixture.git("telltale", ["show", "main:docs/ci-notes.md"]).contains("Nightly bench job"))
    }

    @Test("The linked worktree sits next to telltale on the branch with exactly three uncommitted files")
    func worktree() throws {
        let fixture = try HistoryFixture.get()
        let list = try fixture.git("telltale", ["worktree", "list", "--porcelain"])
        #expect(list.contains("telltale-wt-can"))
        #expect(try fixture.git("telltale-wt-can", ["rev-parse", "--abbrev-ref", "HEAD"]) == "feature/can-decoder")
        let dirty = try fixture.lines("telltale-wt-can", ["status", "--porcelain"])
            .map { $0.trimmingCharacters(in: .whitespaces) }
        #expect(dirty.sorted() == ["?? docs/can/bring-up-notes.md", "M docs/can/error-handling.md",
                                   "M docs/can/frame-layout.md"])
        let common = try fixture.git("telltale-wt-can", ["rev-parse", "--git-common-dir"])
        #expect(URL(fileURLWithPath: common, relativeTo: fixture.url("telltale-wt-can")).standardizedFileURL.path
            .hasSuffix("/telltale/.git"))
    }

    @Test("The divergence findings carry their snapshot and point at the right lines")
    func divergenceFindings() throws {
        let fixture = try HistoryFixture.get()
        let findings = fixture.expectations.expectedFindings.filter { $0.rule == "consistency.doc_divergence@1" }
        #expect(findings.count == 2)
        let branch = try #require(findings.first { $0.snapshot == "branch:feature/can-decoder" })
        let tree = try #require(findings.first { $0.snapshot == "worktree:telltale-wt-can" })
        let branchText = try fixture.git("telltale", ["show", "feature/can-decoder:docs/can-decoder-timeouts.md"])
        #expect(branchText.components(separatedBy: "\n")[branch.line - 1].contains("timeout 50 ms"))
        let treeText = try String(contentsOf: fixture.url("telltale-wt-can/docs/can/bring-up-notes.md"), encoding: .utf8)
        #expect(treeText.components(separatedBy: "\n")[tree.line - 1].contains("timeout 25 ms"))
    }

    // MARK: ledger seeds

    @Test("Every rewrite scenario seeds exactly 20 judgments and one alias row")
    func seedShape() throws {
        let fixture = try HistoryFixture.get()
        for scenario in ["squashMergeAgentBranch", "rebaseAgentBranch", "shallowThenUnshallow", "filterRepoRewrite"] {
            let seed = try fixture.seed(scenario)
            #expect(seed.judgmentCount == 20, "\(scenario)")
            #expect(seed.findingStates.count == 18 && seed.verifications.count == 1 && seed.docOverrides.count == 1)
            #expect(Set(seed.findingStates.map(\.fingerprint)).count == 18)
            let alias = try fixture.alias(scenario)
            #expect(alias.judgments == 20 && alias.method == .exact)
            let docIDs = Set(seed.findingStates.map(\.docId) + seed.verifications.map(\.docId)
                + seed.docOverrides.map(\.docId) + seed.docAnchors.map(\.docId))
            #expect(docIDs == [alias.fromId], "\(scenario): all judgments sit on the aliased document")
            #expect(seed.docAnchors.count == 20)
            #expect(seed.findingStates.allSatisfy { $0.actorKind == .human && $0.reason != nil })
            #expect(Set(seed.findingStates.map(\.state)).count == FindingState.allCases.count)
        }
        #expect(try fixture.alias("squashMergeAgentBranch").reason == .squashMerge)
        #expect(try fixture.alias("rebaseAgentBranch").reason == .rebase)
        #expect(try fixture.alias("shallowThenUnshallow").reason == .unshallow)
        #expect(try fixture.alias("filterRepoRewrite").reason == .historyRewrite)
    }

    @Test("The latest anchor of each seed matches the document as the repositories hold it")
    func anchorsMatchDocuments() throws {
        let fixture = try HistoryFixture.get()
        let cases: [(scenario: String, repo: String, rev: String, path: String)] = [
            ("squashMergeAgentBranch", "telltale", "main", "LEDGER_DESIGN.md"),
            ("rebaseAgentBranch", "telltale", "main", "docs/trim-tuning-notes.md"),
            ("shallowThenUnshallow", "telltale-shallow", "main", "docs/field-test-log.md"),
            ("filterRepoRewrite", "telltale-rewritten", "main", "docs/data-retention-policy.md"),
        ]
        for item in cases {
            let seed = try fixture.seed(item.scenario)
            let latest = try #require(seed.docAnchors.max { $0.capturedAt < $1.capturedAt })
            let bytes = try fixture.sandbox.git.run(["show", "\(item.rev):\(item.path)"], in: fixture.url(item.repo)).stdout
            #expect(latest.path == item.path)
            #expect(latest.normalizedSha256 == DocSignature.normalizedSHA256(bytes), "\(item.scenario)")
            #expect(latest.contentOid == GitObject.blobOID(bytes), "\(item.scenario)")
            #expect(latest.minhashSig.count == 16)
            let verification = try #require(seed.verifications.first)
            #expect(verification.docContentOid == latest.contentOid)
        }
    }

    @Test("squash: the b_ id is recomputed from the deleted branch's first commit; the squash commit carries the doc")
    func squash() throws {
        let fixture = try HistoryFixture.get()
        let seed = try fixture.seed("squashMergeAgentBranch")
        let first = try fixture.firstBranchCommit(adding: "LEDGER_DESIGN.md")
        let repoID = DerivedUUID.repository(seed: 42, repo: "telltale")
        #expect(seed.repository.id == repoID)
        let expected = DocID.branchOnly(repoID: repoID, path: "LEDGER_DESIGN.md", firstCommitOID: first)
        #expect(try fixture.alias("squashMergeAgentBranch").fromId == expected)
        #expect(expected.hasPrefix("b_"))
        #expect(try fixture.git("telltale", ["branch", "--list", "agent/ledger"]) == "")
        // On main the doc is added by one ordinary commit that has a single parent.
        let adders = try fixture.lines("telltale", ["log", "--first-parent", "--diff-filter=A", "--format=%H", "main",
                                                    "--", "LEDGER_DESIGN.md"])
        #expect(adders.count == 1)
        let parents = try fixture.git("telltale", ["log", "-1", "--format=%P", adders[0]]).split(separator: " ")
        #expect(parents.count == 1)
        #expect(adders[0] != first)
        // The branch commits were made by an agent session.
        let body = try fixture.git("telltale", ["log", "-1", "--format=%B", first])
        #expect(body.contains("Co-Authored-By: Claude <noreply@anthropic.com>"))
    }

    @Test("rebase: the pre-rebase commits are unreachable, and patch-id equal commits sit on main")
    func rebase() throws {
        let fixture = try HistoryFixture.get()
        let path = "docs/trim-tuning-notes.md"
        let first = try fixture.firstBranchCommit(adding: path)
        let repoID = DerivedUUID.repository(seed: 42, repo: "telltale")
        #expect(try fixture.alias("rebaseAgentBranch").fromId
            == DocID.branchOnly(repoID: repoID, path: path, firstCommitOID: first))
        #expect(try fixture.git("telltale", ["branch", "--list", "agent/trim-notes"]) == "")
        func patchIDs(_ revisions: [String]) throws -> [String] {
            try revisions.map { revision in
                let patch = try fixture.sandbox.git.run(["show", "--format=", revision], in: fixture.url("telltale")).stdout
                let result = try fixture.sandbox.git.run(["patch-id", "--stable"], in: fixture.url("telltale"), stdin: patch)
                return String(decoding: result.stdout, as: UTF8.self).split(separator: " ").first.map(String.init) ?? ""
            }
        }
        let unreachable = try fixture.unreachableCommits(in: "telltale").filter { oid in
            try fixture.lines("telltale", ["diff-tree", "--no-commit-id", "--name-only", "-r", "--root", oid]) == [path]
        }
        #expect(unreachable.count == 2)
        let onMain = try fixture.lines("telltale", ["log", "--first-parent", "--reverse", "--format=%H", "main", "--", path])
        #expect(onMain.count == 2)
        let ordered = try unreachable.sorted {
            (try fixture.git("telltale", ["log", "-1", "--format=%ct", $0]), $0) < (try fixture.git("telltale", ["log", "-1", "--format=%ct", $1]), $1)
        }
        #expect(try patchIDs(ordered) == patchIDs(onMain))
        #expect(Set(ordered).isDisjoint(with: onMain))
    }

    @Test("shallow: telltale-shallow has 20 commits and a boundary commit; ids recompute from it")
    func shallow() throws {
        let fixture = try HistoryFixture.get()
        #expect(try fixture.git("telltale-shallow", ["rev-parse", "--is-shallow-repository"]) == "true")
        #expect(try fixture.git("telltale-shallow", ["rev-list", "--count", "main"]) == "20")
        let boundary = try #require(try fixture.lines("telltale-shallow", ["rev-list", "--first-parent", "main"]).last)
        let alias = try fixture.alias("shallowThenUnshallow")
        #expect(alias.fromId == DocID.committed(originCommitOID: boundary, originPath: "docs/field-test-log.md"))
        guard case let .string(canonical)? = alias.details?["canonical_doc_id"] else {
            Issue.record("no canonical_doc_id")
            return
        }
        let real = try #require(try fixture.lines("telltale", ["log", "--first-parent", "--diff-filter=A", "--format=%H", "main",
                                                               "--", "docs/field-test-log.md"]).last)
        #expect(canonical == DocID.committed(originCommitOID: real, originPath: "docs/field-test-log.md"))
        #expect(canonical != alias.fromId)
        // The remote points at the sibling full repository, so the M3 test can unshallow from it.
        let remote = try fixture.git("telltale-shallow", ["remote", "get-url", "origin"])
        #expect(remote.hasSuffix("/telltale"))
        // Unshallowing here (a copy, not the fixture) gives back the full history.
        let copy = fixture.sandbox.dir("shallow-copy")
        try FileManager.default.copyItem(at: fixture.url("telltale-shallow"), to: copy)
        try fixture.sandbox.git.run(["fetch", "--unshallow", "-q"], in: copy)
        #expect(try fixture.sandbox.run(["rev-list", "--count", "main"], in: copy)
            .trimmingCharacters(in: .whitespacesAndNewlines) == "420")
    }

    @Test("rewrite: HEAD trees equal, every commit id differs, history shape and messages are kept")
    func rewrite() throws {
        let fixture = try HistoryFixture.get()
        let original = try fixture.git("telltale", ["rev-parse", "main^{tree}"])
        #expect(try fixture.git("telltale-rewritten", ["rev-parse", "main^{tree}"]) == original)
        let before = try fixture.lines("telltale", ["rev-list", "main"])
        let after = try fixture.lines("telltale-rewritten", ["rev-list", "main"])
        #expect(before.count == 420 && after.count == 420)
        #expect(Set(before).isDisjoint(with: Set(after)))
        let subjects = ["log", "--format=%s%n%an%n%ct", "main"]
        #expect(try fixture.git("telltale", subjects) == fixture.git("telltale-rewritten", subjects))
        let emails = try fixture.git("telltale-rewritten", ["log", "--format=%ae%n%ce", "main"])
        #expect(!emails.contains("telltale.example") && emails.contains("@telltale.dev"))
        #expect(try fixture.git("telltale-rewritten", ["branch", "--list"]).contains("feature/can-decoder"))
        // The seed is keyed to the original id, which the rewritten repository no longer produces.
        let alias = try fixture.alias("filterRepoRewrite")
        let originalFirst = try #require(try fixture.lines("telltale", ["log", "--first-parent", "--diff-filter=A", "--format=%H", "main",
                                                                        "--", "docs/data-retention-policy.md"]).last)
        let rewrittenFirst = try #require(try fixture.lines("telltale-rewritten", ["log", "--first-parent", "--diff-filter=A", "--format=%H", "main",
                                                                           "--", "docs/data-retention-policy.md"]).last)
        #expect(alias.fromId == DocID.committed(originCommitOID: originalFirst, originPath: "docs/data-retention-policy.md"))
        #expect(alias.fromId != DocID.committed(originCommitOID: rewrittenFirst, originPath: "docs/data-retention-policy.md"))
    }

    @Test("Generating twice gives byte-identical output")
    func deterministic() throws {
        let one = try TestSandbox()
        let two = try TestSandbox()
        try Generator.generate(spec: historyOnlyProfile, seed: 7, out: one.dir("out"), cache: nil)
        try Generator.generate(spec: historyOnlyProfile, seed: 7, out: two.dir("out"), cache: nil)
        #expect(try one.hash(one.dir("out")) == two.hash(two.dir("out")))
    }
}

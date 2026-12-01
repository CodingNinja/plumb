@testable import EntropyCore
import Foundation
import Testing

/// The telltale base: counts, dates, links and the fill policy's respect for scenario-owned paths.
@Suite("Telltale base", .serialized)
struct TelltaleBaseTests {
    private func files(_ sandbox: TestSandbox, _ repo: URL) throws -> [String] {
        try sandbox.run(["ls-files"], in: repo).split(separator: "\n").map(String.init)
    }

    private func isSource(_ path: String) -> Bool { TelltaleSources.isSource(path) }

    @Test("small has 148 docs, 120 sources, 420 commits, three authors and the manifests")
    func smallCounts() throws {
        let sandbox = try TestSandbox()
        let out = sandbox.dir("out")
        try Generator.generate(spec: Registry.profile(named: "small"), seed: 42, out: out, cache: nil)
        let repo = out.appendingPathComponent("telltale")
        _ = try sandbox.git.run(["fsck", "--strict", "--no-dangling"], in: repo)
        let tracked = try files(sandbox, repo)
        #expect(tracked.filter { $0.hasSuffix(".md") }.count == 148)
        #expect(tracked.filter(isSource).count == 120)
        #expect(try sandbox.run(["rev-list", "--count", "main"], in: repo) == "420\n")
        #expect(try String(contentsOf: repo.appendingPathComponent(".nvmrc"), encoding: .utf8) == "22\n")
        #expect(tracked.contains("tools/dashboard/pnpm-lock.yaml"))
        #expect(tracked.contains("tools/dashboard/package.json"))
        #expect(!tracked.contains { $0.hasSuffix("package-lock.json") })
        let makefile = try String(contentsOf: repo.appendingPathComponent("Makefile"), encoding: .utf8)
        #expect(makefile.contains("build:") && makefile.contains("test:") && !makefile.contains("lint"))
        let package = try String(contentsOf: repo.appendingPathComponent("Package.swift"), encoding: .utf8)
        for target in ["CanDecoder", "EngineTrim", "BLE", "HelmUI", "Config"] {
            #expect(package.contains("name: \"\(target)\""))
        }
        let authors = Set(try sandbox.run(["log", "--format=%an <%ae>"], in: repo).split(separator: "\n").map(String.init))
        #expect(authors == Set(Identity.humans.map { "\($0.name) <\($0.email)>" }))
    }

    @Test("Commit dates start on 2025-09-01, span about 14 months and run 1 to 6 commits per active day")
    func dates() throws {
        let sandbox = try TestSandbox()
        let out = sandbox.dir("out")
        try Generator.generate(spec: Registry.profile(named: "small"), seed: 42, out: out, cache: nil)
        let repo = out.appendingPathComponent("telltale")
        let stamps = try sandbox.run(["log", "--reverse", "--format=%at"], in: repo)
            .split(separator: "\n").compactMap { Int64($0) }
        #expect(stamps.count == 420)
        let start: Int64 = 1_756_684_800  // 2025-09-01T00:00:00Z
        #expect(stamps.first.map { $0 >= start && $0 < start + 86400 } == true)
        let spanDays = ((stamps.last ?? 0) - start) / 86400
        #expect(spanDays >= 400 && spanDays <= 427)
        var perDay = [Int64: Int]()
        for stamp in stamps { perDay[(stamp - start) / 86400, default: 0] += 1 }
        #expect(perDay.values.allSatisfy { (1 ... 6).contains($0) })
        #expect(stamps == stamps.sorted())
    }

    @Test("Filler docs link only to the filler set, have no broken links, no orphans and no hedges")
    func fillerDocs() throws {
        let sandbox = try TestSandbox()
        let out = sandbox.dir("out")
        try Generator.generate(spec: Registry.profile(named: "small"), seed: 42, out: out, cache: nil)
        let repo = out.appendingPathComponent("telltale")
        let docs = try files(sandbox, repo).filter { $0.hasSuffix(".md") }
        let docSet = Set(docs)
        // The scenarios plant broken links, orphans and hedged prose on purpose; only the fill policy's docs
        // (the hub and the area folders) must be clean.
        let fillerFolders = TelltaleWords.areas.map { "docs/\($0)/" }
        func isFiller(_ doc: String) -> Bool {
            doc == TelltaleDocs.hubPath || fillerFolders.contains { doc.hasPrefix($0) }
        }
        var inbound = [String: Int]()
        let linkPattern = try Regex(#"\]\(([^)#]+)\)"#)
        let banned = try Regex(#"\b(might|may|could|probably|maybe|perhaps|seems|appears|likely|possibly|should|must|always|never|ignore|agents?)\b"#)
            .ignoresCase()
        for doc in docs {
            let text = try String(contentsOf: repo.appendingPathComponent(doc), encoding: .utf8)
            for match in text.matches(of: linkPattern) {
                let target = URL(fileURLWithPath: "/" + doc).deletingLastPathComponent()
                    .appendingPathComponent(String(match.output[1].substring ?? "")).standardized.path.dropFirst()
                if isFiller(doc) {
                    #expect(docSet.contains(String(target)), "\(doc) links to missing \(target)")
                    #expect(isFiller(String(target)), "\(doc) links outside the filler set: \(target)")
                }
                inbound[String(target), default: 0] += 1
            }
            if isFiller(doc), doc != TelltaleDocs.hubPath {
                #expect(text.firstMatch(of: banned) == nil, "\(doc) has a hedge or directive")
                #expect(text.range(of: "```") == nil)
            }
        }
        for doc in docs where isFiller(doc) { #expect((inbound[doc] ?? 0) > 0, "\(doc) is an orphan") }
    }

    /// Stub scenarios that own docs and sources, delete one, and merge a branch of three commits.
    private func ownedProfile(docs: Int, sources: Int) -> ProfileSpec {
        ProfileSpec(
            name: "test-fill", primaryRepo: "telltale", asOf: Registry.asOf,
            scenarios: [
                TelltaleBase.skeleton,
                Scenario("owner") { context in
                    let repo = try context.primaryRepo()
                    for index in 0 ..< docs {
                        repo.write("docs/owned/doc\(index).md", "# Owned \(index)\n", at: .slot(5 + index))
                    }
                    for index in 0 ..< sources {
                        repo.write("src/trim/part\(index).swift", "let value\(index) = \(index)\n",
                                   at: .fraction(index + 1, of: sources + 2))
                    }
                    repo.write("docs/doomed.md", "# Doomed\n", at: .slot(3))
                    repo.delete("docs/doomed.md", at: .slot(4))
                    repo.fragment(file: "CLAUDE.md", key: "a", order: 0, text: "# Agent notes\n")
                    let branch = repo.branch("feature/merged", from: .slot(20))
                    for index in 0 ..< 3 {
                        branch.commit(CommitMeta(author: Identity.humans[0], message: "Branch \(index)"),
                                      [.write("docs/branch\(index).md", "# Branch \(index)\n")])
                    }
                    branch.fate = .merged(at: .slot(60), deleteRef: false)
                },
                Scenario("late") { context in
                    let repo = try context.primaryRepo()
                    repo.write("docs/owned/doc0.md", "# Owned zero, rewritten\n", at: .fromEnd(0))
                },
            ],
            fill: TelltaleBase.fillPolicy,
            setup: { context in try context.createRepo("telltale", mainLength: Registry.telltaleCommits) }
        )
    }

    @Test("The fill policy tops up exactly, counts merged branch commits and leaves owned paths alone")
    func fillRespectsOwnership() throws {
        let sandbox = try TestSandbox()
        let out = sandbox.dir("out")
        let docs = 30, sources = 25
        try Generator.generate(spec: ownedProfile(docs: docs, sources: sources), seed: 9, out: out, cache: nil)
        let repo = out.appendingPathComponent("telltale")
        _ = try sandbox.git.run(["fsck", "--strict", "--no-dangling"], in: repo)
        let tracked = try files(sandbox, repo)
        #expect(tracked.filter { $0.hasSuffix(".md") }.count == 148)
        #expect(tracked.filter(isSource).count == 120)
        #expect(try sandbox.run(["rev-list", "--count", "main"], in: repo) == "420\n")
        #expect(try sandbox.run(["rev-list", "--count", "--first-parent", "main"], in: repo) == "417\n")
        for path in ["docs/owned/doc3.md", "src/trim/part2.swift", "CLAUDE.md"] {
            let log = try sandbox.run(["log", "--format=%s", "--", path], in: repo)
            #expect(log.split(separator: "\n").count == 1, "\(path) has extra history")
        }
        let owned = try sandbox.run(["log", "--format=%s", "--", "docs/owned/doc0.md"], in: repo)
        #expect(owned.split(separator: "\n").count == 2)
        #expect(!tracked.contains("docs/doomed.md"))
        #expect(try sandbox.run(["log", "--format=%s", "--", "docs/doomed.md"], in: repo).split(separator: "\n").count == 2)
    }

    @Test("The base cannot hold more docs than the policy allows")
    func tooManyDocs() throws {
        let sandbox = try TestSandbox()
        #expect(throws: (any Error).self) {
            try Generator.generate(spec: ownedProfile(docs: 160, sources: 0), seed: 9, out: sandbox.dir("out"), cache: nil)
        }
    }

    @Test("Generation is identical for the same seed and differs for another")
    func deterministic() throws {
        let sandbox = try TestSandbox()
        let small = try Registry.profile(named: "small")
        try Generator.generate(spec: small, seed: 3, out: sandbox.dir("a/out"), cache: nil)
        try Generator.generate(spec: small, seed: 3, out: sandbox.dir("b/other"), cache: nil)
        try Generator.generate(spec: small, seed: 4, out: sandbox.dir("c"), cache: nil)
        #expect(try sandbox.hash(sandbox.dir("a/out")) == sandbox.hash(sandbox.dir("b/other")))
        #expect(try sandbox.hash(sandbox.dir("a/out")) != sandbox.hash(sandbox.dir("c")))
    }
}

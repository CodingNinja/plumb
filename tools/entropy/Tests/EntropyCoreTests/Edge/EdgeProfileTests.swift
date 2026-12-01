@testable import EntropyCore
import Foundation
import Testing

private final class EdgeOutput: @unchecked Sendable {
    let sandbox: TestSandbox
    let out: URL
    let expectations: [String: Any]

    init() throws {
        sandbox = try TestSandbox()
        out = sandbox.dir("out")
        try Generator.generate(spec: Registry.profile(named: "edge"), seed: 42, out: out, cache: nil)
        let data = try Data(contentsOf: out.appendingPathComponent("expectations.json"))
        expectations = try #require(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    static let shared = Result { try EdgeOutput() }

    func url(_ path: String) -> URL { out.appendingPathComponent(path) }

    func git(_ repo: String, _ arguments: [String], extraEnv: [String: String] = [:]) throws -> ProcessResult {
        try sandbox.git.run(arguments, in: url(repo), extraEnv: extraEnv, allowFailure: true)
    }

    func gitText(_ repo: String, _ arguments: [String]) throws -> String {
        try sandbox.run(arguments, in: url(repo))
    }

    func section(_ key: String) -> [[String: Any]] { expectations[key] as? [[String: Any]] ?? [] }

    func count(_ repo: String, _ metric: String) -> Int? {
        section("expected_counts").first { $0["repo"] as? String == repo && $0["metric"] as? String == metric }?["value"] as? Int
    }

    func bytes(_ path: String) throws -> Data { try Data(contentsOf: url(path)) }
}

private func edge() throws -> EdgeOutput { try EdgeOutput.shared.get() }

@Suite("Edge profile", .serialized)
struct EdgeProfileTests {
    static let repositories = [
        "sparseCheckout", "partialClone", "partialClone-origin", "caseOnlyRename", "generatedDocs", "nestedRepo",
        "nestedRepo/tools/plugin-kit", "encodings", "hugeDoc", "lfsPointers", "sha256Repo", "bareWithWorktrees/repo.git",
        "bareWithWorktrees-origin", "movedRepo", "futureCommits", "nonEnglish", "dubiousOwnership",
    ]

    @Test("The profile registers the 14 cases and has no primary repository")
    func registry() throws {
        let names = try Registry.scenarioNames(profile: "edge")
        #expect(names == ["sparseCheckout", "partialClone", "caseOnlyRename", "generatedDocs", "nestedRepo",
                          "encodings", "hugeDoc", "lfsPointers", "sha256Repo", "bareWithWorktrees", "movedRepo",
                          "futureCommits", "nonEnglish", "dubiousOwnership"])
        #expect(try Registry.profile(named: "edge").primaryRepo == nil)
    }

    @Test("git fsck passes on every repository, sha256 included")
    func fsck() throws {
        let output = try edge()
        for repo in Self.repositories {
            let result = try output.git(repo, ["fsck", "--strict"])
            #expect(result.status == 0, "\(repo): \(String(decoding: result.stderr, as: UTF8.self))")
        }
        #expect(try output.gitText("sha256Repo", ["rev-parse", "--show-object-format"]).trimmingCharacters(in: .whitespacesAndNewlines) == "sha256")
        #expect(try output.gitText("sparseCheckout", ["rev-parse", "--show-object-format"]).trimmingCharacters(in: .whitespacesAndNewlines) == "sha1")
    }

    @Test("Every case records a zero-High negative entry")
    func negativeEntries() throws {
        let output = try edge()
        let scenarios = Set(output.section("negative").filter { $0["rule"] as? String == EdgeProfile.anyHigh }
            .compactMap { $0["scenario"] as? String })
        #expect(scenarios == Set(try Registry.scenarioNames(profile: "edge")))
        #expect(output.section("expected_findings").allSatisfy { ($0["severity"] as? String) != "high" })
    }

    @Test("sparseCheckout: services are in the tree, not on the disk")
    func sparse() throws {
        let output = try edge()
        let tree = try output.gitText("sparseCheckout", ["ls-tree", "-r", "--name-only", "HEAD"])
        #expect(tree.contains("services/api/README.md"))
        #expect(!FileManager.default.fileExists(atPath: output.url("sparseCheckout/services").path))
        #expect(FileManager.default.fileExists(atPath: output.url("sparseCheckout/docs/guide.md").path))
        let config = try output.gitText("sparseCheckout", ["config", "core.sparseCheckout"])
        #expect(config.trimmingCharacters(in: .whitespacesAndNewlines) == "true")
    }

    @Test("partialClone: promisor remote, HEAD blob local, historical blobs absent, no network")
    func partial() throws {
        let output = try edge()
        let promisor = try output.gitText("partialClone", ["config", "remote.origin.promisor"])
        #expect(promisor.trimmingCharacters(in: .whitespacesAndNewlines) == "true")
        let url = try output.gitText("partialClone", ["config", "remote.origin.url"])
        #expect(url.hasPrefix("file://"))
        let listing = try output.sandbox.git.run(
            ["rev-list", "--objects", "--all", "--missing=print"], in: output.url("partialClone"),
            extraEnv: ["GIT_NO_LAZY_FETCH": "1"]).stdoutText
        let missing = listing.split(separator: "\n").filter { $0.hasPrefix("?") }
        #expect(missing.count == output.count("partialClone", "missing_blobs"))
        #expect(missing.count == 4)
        let listed = output.section("expected_docs").filter { ($0["key"] as? String)?.hasPrefix("blob:") == true }
            .compactMap { ($0["key"] as? String).map { String($0.dropFirst(5)) } }
        #expect(Set(missing.map { String($0.dropFirst()) }) == Set(listed))
        #expect(FileManager.default.fileExists(atPath: output.url("partialClone/docs/guide.md").path))
    }

    @Test("caseOnlyRename: git pairs readme.md with README.md by OID")
    func caseRename() throws {
        let output = try edge()
        let diff = try output.gitText("caseOnlyRename", ["diff-tree", "-r", "-M", "--name-status", "HEAD~3", "HEAD~2"])
        #expect(diff.contains("R100\treadme.md\tREADME.md"))
        let tree = try output.gitText("caseOnlyRename", ["ls-tree", "--name-only", "HEAD"])
        #expect(tree.contains("README.md") && !tree.contains("readme.md"))
        let ignoreCase = try output.gitText("caseOnlyRename", ["config", "core.ignorecase"])
        #expect(ignoreCase.trimmingCharacters(in: .whitespacesAndNewlines) == "true")
    }

    @Test("generatedDocs: 3,012 pages under docs/api and the three detection groups")
    func generated() throws {
        let output = try edge()
        let tree = try output.gitText("generatedDocs", ["ls-tree", "-r", "--name-only", "HEAD"])
        let pages = tree.split(separator: "\n").filter { $0.hasPrefix("docs/api/") && !$0.hasSuffix("index.md") }
        #expect(pages.count == 3012)
        #expect(output.count("generatedDocs", "generated_docs") == 3012)
        let onDisk = try FileManager.default.subpathsOfDirectory(atPath: output.url("generatedDocs/docs/api").path)
            .filter { $0.hasSuffix(".md") && $0 != "index.md" }
        #expect(onDisk.count == 3012)
        let commits = try output.gitText("generatedDocs", ["rev-list", "--count", "HEAD"])
        #expect(Int(commits.trimmingCharacters(in: .whitespacesAndNewlines)) == 4)
        let marker = try String(contentsOf: output.url("generatedDocs/docs/api/modules/M0000.md"), encoding: .utf8)
        #expect(marker.hasPrefix("<!-- This file is generated by TypeDoc. Do not edit. -->"))
        let attributes = try String(contentsOf: output.url("generatedDocs/.gitattributes"), encoding: .utf8)
        #expect(attributes.contains("linguist-generated"))
    }

    @Test("nestedRepo: nested .git directory and .git file, no .gitmodules")
    func nested() throws {
        let output = try edge()
        var isDirectory: ObjCBool = false
        #expect(FileManager.default.fileExists(atPath: output.url("nestedRepo/tools/plugin-kit/.git").path, isDirectory: &isDirectory))
        #expect(isDirectory.boolValue)
        #expect(FileManager.default.fileExists(atPath: output.url("nestedRepo/tools/linked-checkout/.git").path, isDirectory: &isDirectory))
        #expect(!isDirectory.boolValue)
        #expect(!FileManager.default.fileExists(atPath: output.url("nestedRepo/.gitmodules").path))
        let tree = try output.gitText("nestedRepo", ["ls-tree", "-r", "--name-only", "HEAD"])
        #expect(!tree.contains("tools/"))
    }

    @Test("encodings: exact bytes, and expected byte offsets point at the needle in the raw file")
    func encodingBytes() throws {
        let output = try edge()
        let utf8Bom = try output.bytes("encodings/docs/utf8-bom.md")
        #expect(Array(utf8Bom.prefix(3)) == [0xEF, 0xBB, 0xBF])
        let utf16 = try output.bytes("encodings/docs/utf16le.md")
        #expect(Array(utf16.prefix(2)) == [0xFF, 0xFE])
        #expect(utf16.count % 2 == 0)
        #expect(String(data: utf16, encoding: .utf16LittleEndian)?.contains("Café notes (utf16le)") == true)
        let latin1 = try output.bytes("encodings/docs/latin1.md")
        #expect(String(data: latin1, encoding: .utf8) == nil)
        #expect(latin1.contains(0xE9) && latin1.contains(0xFC))
        #expect(String(data: latin1, encoding: .isoLatin1)?.contains("Zürich") == true)
        let crlf = try output.bytes("encodings/docs/crlf.md")
        let lineFeeds = crlf.filter { $0 == 0x0A }.count
        #expect(lineFeeds > 3)
        #expect(zip(crlf, crlf.dropFirst()).filter { $0 == 0x0D && $1 == 0x0A }.count == lineFeeds)

        let findings = output.section("expected_findings").filter { $0["scenario"] as? String == "encodings" }
        #expect(findings.count == 4)
        for finding in findings {
            let path = try #require(finding["path"] as? String)
            let offset = try #require(finding["byte_offset"] as? Int)
            let (file, needle) = try EdgeProfile.encodingBytes(path)
            let raw = try output.bytes("encodings/" + path)
            #expect(raw == file)
            #expect(raw.subdata(in: offset ..< offset + needle.count) == needle, "\(path)")
            #expect(try #require(finding["line"] as? Int) == raw.prefix(offset).filter { $0 == 0x0A }.count + 1)
        }
    }

    @Test("hugeDoc: over 2 MB multi-line, and a single-line minified document")
    func huge() throws {
        let output = try edge()
        let huge = try output.bytes("hugeDoc/docs/huge.md")
        #expect(huge.count > 2 * 1024 * 1024)
        let minified = try output.bytes("hugeDoc/docs/minified.md")
        #expect(minified.count > 1_500_000 && minified.filter { $0 == 0x0A }.count == 1)
    }

    @Test("lfsPointers: pointer text only")
    func lfs() throws {
        let output = try edge()
        for path in ["lfsPointers/docs/long/specification.md", "lfsPointers/docs/long/handbook.md"] {
            let text = try String(contentsOf: output.url(path), encoding: .utf8)
            #expect(text.hasPrefix("version https://git-lfs.github.com/spec/v1\noid sha256:"))
            #expect(text.split(separator: "\n").count == 3)
            #expect(text.utf8.count < 200)
        }
    }

    @Test("bareWithWorktrees: a bare repository and two linked worktrees listed by git")
    func bare() throws {
        let output = try edge()
        let bare = try output.gitText("bareWithWorktrees/repo.git", ["rev-parse", "--is-bare-repository"])
        #expect(bare.trimmingCharacters(in: .whitespacesAndNewlines) == "true")
        let listing = try output.sandbox.git.run(["worktree", "list", "--porcelain", "-z"],
                                                 in: output.url("bareWithWorktrees/repo.git")).stdoutText
        let worktrees = listing.split(separator: "\0").filter { $0.hasPrefix("worktree ") }
        #expect(worktrees.count == 3)
        #expect(worktrees.contains { $0.hasSuffix("/bareWithWorktrees/main") })
        #expect(worktrees.contains { $0.hasSuffix("/bareWithWorktrees/docs-refresh") })
        #expect(FileManager.default.fileExists(atPath: output.url("bareWithWorktrees/main/docs/handbook.md").path))
        #expect(FileManager.default.fileExists(atPath: output.url("bareWithWorktrees/docs-refresh/docs/glossary.md").path))
    }

    @Test("futureCommits: dates derive from as_of, never the wall clock")
    func future() throws {
        let output = try edge()
        let asOfText = try #require(output.expectations["as_of"] as? String)
        #expect(asOfText == Registry.asOf)
        let asOf = Int(try #require(ISO8601DateFormatter().date(from: asOfText)).timeIntervalSince1970)
        let dates = try output.gitText("futureCommits", ["log", "--format=%ct", "--reverse"])
            .split(separator: "\n").compactMap { Int($0) }
        #expect(dates.count == 8)
        #expect(dates.prefix(4).allSatisfy { $0 < asOf })
        #expect(Array(dates.suffix(4)) == [2 * 3600, 3 * 86400, 45 * 86400, 400 * 86400].map { asOf + $0 })
        #expect(output.count("futureCommits", "future_commits") == 4)
        #expect(output.count("futureCommits", "flagged_future_commits") == 3)
    }

    @Test("nonEnglish: German and Japanese documents")
    func nonEnglish() throws {
        let output = try edge()
        #expect(output.count("nonEnglish", "docs_german") == 4)
        #expect(output.count("nonEnglish", "docs_japanese") == 3)
        let japanese = try String(contentsOf: output.url("nonEnglish/docs/ja/setup.md"), encoding: .utf8)
        #expect(japanese.contains("セットアップ"))
        let german = try String(contentsOf: output.url("nonEnglish/docs/de/betrieb.md"), encoding: .utf8)
        #expect(german.contains("läuft"))
    }

    @Test("dubiousOwnership: git's test hook makes it refuse, with the stable error prefix")
    func dubious() throws {
        let output = try edge()
        let fine = try output.git("dubiousOwnership", ["status", "--porcelain"])
        #expect(fine.status == 0)
        let refused = try output.git("dubiousOwnership", ["status", "--porcelain"],
                                     extraEnv: ["GIT_TEST_ASSUME_DIFFERENT_OWNER": "1"])
        #expect(refused.status != 0)
        #expect(String(decoding: refused.stderr, as: UTF8.self).contains("fatal: detected dubious ownership in repository at"))
    }

    @Test("movedRepo and sha256Repo carry their labels")
    func labels() throws {
        let output = try edge()
        let docs = output.section("expected_docs")
        #expect(docs.contains { $0["repo"] as? String == "movedRepo" && $0["key"] as? String == "root_change" })
        let sha = try #require(docs.first { $0["repo"] as? String == "sha256Repo" })
        let details = try #require(sha["details"] as? [String: Any])
        let oid = try output.gitText("sha256Repo", ["rev-parse", "HEAD:README.md"]).trimmingCharacters(in: .whitespacesAndNewlines)
        #expect(details["blob_oid"] as? String == oid)
    }
}

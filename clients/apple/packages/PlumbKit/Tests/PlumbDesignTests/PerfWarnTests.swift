import Foundation
import PlumbSnapshotSupport
import Testing

/// The timing-check helper (PO rule 2026-11-25): over budget warns and records, never fails.
@Suite("PerfWarn")
struct PerfWarnTests {
    @Test func underBudgetIsSilent() {
        #expect(!PerfWarn.check("selftest.quiet", measured: 10, budget: 150))
        #expect(!PerfWarn.check("selftest.quiet-duration", measured: .milliseconds(10), budget: .milliseconds(150)))
    }

    @Test func overBudgetWritesOneLedgerLineAtTheRepoRoot() throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent("perfwarn-\(UUID().uuidString)", isDirectory: true)
        let source = root.appendingPathComponent("Sources/Deep", isDirectory: true)
        try FileManager.default.createDirectory(at: source, withIntermediateDirectories: true)
        FileManager.default.createFile(atPath: root.appendingPathComponent(".git").path, contents: Data("gitdir: elsewhere\n".utf8))
        defer { try? FileManager.default.removeItem(at: root) }

        let file = source.appendingPathComponent("Thing.swift").path
        #expect(PerfWarn.check("selftest.slow", measured: .milliseconds(300), budget: .milliseconds(100), test: "overBudget", filePath: file))

        let ledger = try String(contentsOf: root.appendingPathComponent(".build/perf-warnings.jsonl"), encoding: .utf8)
        let lines = ledger.split(separator: "\n")
        #expect(lines.count == 1)
        let record = try #require(JSONSerialization.jsonObject(with: Data(lines[0].utf8)) as? [String: Any])
        #expect(record["metric"] as? String == "selftest.slow")
        #expect(record["measured"] as? Double == 300)
        #expect(record["budget"] as? Double == 100)
        #expect(record["unit"] as? String == "ms")
        #expect(record["test"] as? String == "overBudget")
        #expect(record["load"] != nil && record["time"] != nil)
    }
}

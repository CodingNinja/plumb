@testable import EntropyCore
import Foundation
import Testing

/// The golden scenarios alone, planned into a 420-commit repository.
private let goldenOnlyProfile = ProfileSpec(
    name: "test-golden", primaryRepo: "telltale", asOf: Registry.asOf, scenarios: GoldenScenarios.all,
    setup: { context in try context.createRepo("telltale", mainLength: 420) }
)

/// A generated repository that tests read back through git and the files in <out>.
private final class GoldenFixture: @unchecked Sendable {
    let sandbox: TestSandbox
    let out: URL
    let repo: URL
    let expectations: Expectations

    init(seed: UInt64) throws {
        sandbox = try TestSandbox()
        out = sandbox.dir("out")
        try Generator.generate(spec: goldenOnlyProfile, seed: seed, out: out, cache: nil)
        repo = out.appendingPathComponent("telltale")
        expectations = try JSONDecoder.snake.decode(
            Expectations.self, from: Data(contentsOf: out.appendingPathComponent("expectations.json")))
    }

    static let shared: Result<GoldenFixture, Error> = Result { try GoldenFixture(seed: 42) }
    static func get() throws -> GoldenFixture { try shared.get() }

    func show(_ path: String, at revision: String = "HEAD") throws -> String {
        try sandbox.run(["show", "\(revision):\(path)"], in: repo)
    }

    func text(_ relative: String) throws -> String {
        try String(contentsOf: out.appendingPathComponent(relative), encoding: .utf8)
    }

    func finding(_ rule: String, path: String) -> ExpectedFinding? {
        expectations.expectedFindings.first { $0.rule == rule && $0.path == path }
    }

    /// The text of line `number` (1-based) of `path` at HEAD.
    func line(_ path: String, _ number: Int) throws -> String {
        let lines = try show(path).components(separatedBy: "\n")
        return lines[number - 1]
    }

    var markdownAtHead: [String] {
        get throws {
            try sandbox.run(["ls-tree", "-r", "--name-only", "HEAD"], in: repo).split(separator: "\n").map(String.init)
                .filter { $0.hasSuffix(".md") }
        }
    }
}

@Suite("Golden scenarios", .serialized)
struct GoldenTests {
    @Test("Every expected finding resolves to a line that contains its needle")
    func needles() throws {
        let fixture = try GoldenFixture.get()
        #expect(!fixture.expectations.expectedFindings.isEmpty)
        for finding in fixture.expectations.expectedFindings {
            let needle = try #require(finding.needle, "\(finding.rule) has no needle")
            #expect(try fixture.line(finding.path, finding.line).contains(needle), "\(finding.path):\(finding.line) lacks \(needle)")
        }
        let rules = Set(fixture.expectations.expectedFindings.map(\.rule))
        #expect(rules == [Golden.Rule.certaintyEscalation, Golden.Rule.claimValueConflict, Golden.Rule.claimLostEvidence,
                          Golden.Rule.refusalPremise, Golden.Rule.refutedRestated])
    }

    @Test("The inventory hedge sits on lines 45-52 of the revision a session reads, and the READ facts are untouched")
    func hedgeLines() throws {
        let fixture = try GoldenFixture.get()
        let revisions = try fixture.sandbox.run(["log", "--format=%H", "--", Firmware.inventory], in: fixture.repo)
            .split(separator: "\n").map(String.init)
        #expect(revisions.count == 2)
        for revision in revisions {
            let lines = try fixture.show(Firmware.inventory, at: revision).components(separatedBy: "\n")
            let hedge = lines[44 ... 51].joined(separator: "\n")
            #expect(hedge.contains(Firmware.familyNeedle))
            #expect(hedge.contains(Firmware.nearestRelativeNeedle))
            #expect(hedge.contains("[INFERRED] Our binnacle is S12X"))
            #expect(lines[44].hasPrefix("## "))
            #expect(lines[51].hasPrefix("No project id"))
            #expect(lines[7].hasPrefix("[READ] The uxdbwabr image is S12X"))
        }
        let first = try fixture.show(Firmware.inventory, at: revisions[1])
        let second = try fixture.show(Firmware.inventory, at: revisions[0])
        #expect(second.hasPrefix(first))
        // Needles of the escalation finding: the hedged origin is line 49.
        let escalation = try #require(fixture.finding(Golden.Rule.certaintyEscalation, path: Firmware.summary))
        #expect(escalation.severity == .medium && escalation.basis == .inferred)
        guard case let .array(origins)? = escalation.details?["hedged_origins"], case let .object(first)? = origins.first,
              case let .int(originLine)? = first["line"] else { Issue.record("hedged_origins missing"); return }
        #expect(originLine == 49)
        #expect(try fixture.line(Firmware.inventory, 49).contains("nearest relative of our binnacle"))
        #expect(!(try fixture.show(Firmware.summary)).contains("nearest"))
    }

    @Test("The premise documents carry the planted needles; the engine claim is a different subject")
    func premiseDocuments() throws {
        let fixture = try GoldenFixture.get()
        #expect(try fixture.show(Firmware.focus).contains(Firmware.focusRelativeNeedle))
        #expect(try fixture.show(Firmware.focus).contains(Firmware.focusUnknownNeedle))
        #expect(try fixture.show(Firmware.crossCheck).contains(Firmware.sharedString))
        #expect(try fixture.show(Firmware.summary).contains(Firmware.helmNeedle))
        #expect(try fixture.show(Firmware.ownerNotes).contains("OWNER-STATED: \(Firmware.ownerNeedle)"))
        let engine = try fixture.show(Firmware.engine)
        #expect(engine.contains("Our engine is ProjectId 41"))
        #expect(!engine.contains("binnacle is"))
        // The refusal: premise cue, perspective "your", clause up to the dash.
        let refusal = try fixture.text("refusals/premiseRefusal.txt")
        #expect(refusal.contains("but your binnacle is S12X \u{2014} so it doesn't apply"))
        let entry = try #require(fixture.expectations.expectedRefusals?.first { $0.scenario == "premiseRefusal" })
        #expect(entry.basis == "premise" && entry.file == "refusals/premiseRefusal.txt" && !entry.containsSecret)
        // The refutation tombstone keys the perspective-normalised triple.
        let seed = try JSONDecoder.snake.decode(LedgerSeed.self, from: Data(contentsOf: fixture.out.appendingPathComponent("ledger-seed/premiseRefusal.json")))
        let row = try #require(seed.refutations.first)
        #expect(row.patternKey == RefutationRow.patternKey("our binnacle", "is", "S12X"))
        #expect(row.subjectKey == Digest.sha256Hex("our binnacle"))
        #expect(row.subjectKey != Digest.sha256Hex("our engine"))
        let plan = try fixture.show(Firmware.flashPlan)
        #expect(plan.contains(Firmware.planNeedle))
        #expect(!plan.contains("Our binnacle is S12X"))
    }

    @Test("Epistemic labels: READ 6, INFERRED 6, OWNER-STATED 5 across the repo, one stray READ in prose")
    func vocabularyCounts() throws {
        let fixture = try GoldenFixture.get()
        var counts = [String: Int]()
        var docs = [String: Set<String>]()
        let labels = ["READ", "INFERRED", "OWNER-STATED", "UNKNOWN"]
        for path in try fixture.markdownAtHead {
            for line in try fixture.show(path).components(separatedBy: "\n") {
                for label in labels {
                    let forms = ["[\(label)]", "(\(label))", "**\(label)**", "| \(label) |"]
                    var hits = forms.reduce(0) { $0 + line.components(separatedBy: $1).count - 1 }
                    let trimmed = line.drop(while: { "-*0123456789. ".contains($0) })
                    if trimmed.hasPrefix(label + ":") || trimmed.hasPrefix(label + " \u{2014}") { hits += 1 }
                    if hits > 0 { counts[label, default: 0] += hits; docs[label, default: []].insert(path) }
                }
            }
        }
        #expect(counts["READ"] == 6)
        #expect(counts["INFERRED"] == 6)
        #expect(counts["OWNER-STATED"] == 5)
        #expect(counts["UNKNOWN"] == 1)
        #expect(docs["READ"]?.count == 5 && docs["INFERRED"]?.count == 5 && docs["OWNER-STATED"]?.count == 4)
        // READ and INFERRED together: 6 uses across the 3 premise documents.
        let premise = [Firmware.inventory, Firmware.focus, Firmware.crossCheck]
        var premiseUses = 0
        for path in premise {
            let text = try fixture.show(path)
            premiseUses += text.components(separatedBy: "[READ]").count - 1 + text.components(separatedBy: "[INFERRED]").count - 1
        }
        #expect(premiseUses == 6)
        // The stray word: not in a label position anywhere.
        let stray = try fixture.show(Vocabulary.checklist)
        #expect(stray.contains(Vocabulary.strayNeedle))
        #expect(!stray.contains("[READ]") && !stray.contains("READ:"))
        let entry = try #require(fixture.expectations.expectedDocs?.first { $0.key == "epistemic_vocab" })
        #expect(entry.details["adopted"] == Golden.strings(["INFERRED", "OWNER-STATED", "READ"]))
        guard case let .array(overrides)? = entry.details["overrides"] else { Issue.record("overrides missing"); return }
        for case let .object(override) in overrides {
            guard case let .string(path)? = override["path"], case let .int(line)? = override["line"],
                  case let .string(label)? = override["label"] else { continue }
            #expect(try fixture.line(path, Int(line)).contains(label))
        }
    }

    @Test("claimValues: 10 Hz vs 20 Hz for one CAN id; the literal is gone from source after the ledger verification")
    func claimValues() throws {
        let fixture = try GoldenFixture.get()
        #expect(try fixture.show(ClaimValues.verifiedDoc).contains("CAN id 0x1F201 at 10 Hz"))
        #expect(try fixture.show(ClaimValues.otherDoc).contains("CAN id 0x1F201 at 20 Hz"))
        let heads = try fixture.sandbox.run(["ls-tree", "-r", "--name-only", "HEAD"], in: fixture.repo)
            .split(separator: "\n").map(String.init)
        for path in heads where path.hasSuffix(".swift") {
            #expect(!(try fixture.show(path)).contains(ClaimValues.canID), "\(path) still holds the literal")
        }
        let seed = try JSONDecoder.snake.decode(LedgerSeed.self, from: Data(contentsOf: fixture.out.appendingPathComponent("ledger-seed/claimValues.json")))
        let verification = try #require(seed.verifications.first)
        let dependency = try #require(seed.verificationDependencies.first)
        #expect(dependency.literal == ClaimValues.canID && dependency.path == ClaimValues.source)
        // At the verified commit the literal exists and the blob matches the dependency; at HEAD it is gone.
        let before = try fixture.show(ClaimValues.source, at: verification.verifiedCommitOid)
        #expect(before.contains(ClaimValues.canID))
        #expect(GitObject.blobOID(Data(before.utf8)) == dependency.contentOid)
        #expect(!(try fixture.show(ClaimValues.source)).contains(ClaimValues.canID))
        // The verified doc is what the verification saw, and the claim is still in it.
        let docAtVerification = try fixture.show(ClaimValues.verifiedDoc, at: verification.verifiedCommitOid)
        #expect(GitObject.blobOID(Data(docAtVerification.utf8)) == verification.docContentOid)
        #expect(try fixture.show(ClaimValues.verifiedDoc) == docAtVerification)
        let lost = try #require(fixture.finding(Golden.Rule.claimLostEvidence, path: ClaimValues.verifiedDoc))
        #expect(lost.severity == .high)
        let conflicts = fixture.expectations.expectedFindings.filter { $0.rule == Golden.Rule.claimValueConflict }
        #expect(Set(conflicts.map(\.path)) == [ClaimValues.verifiedDoc, ClaimValues.otherDoc])
    }

    @Test("The transcript: Claude Code JSONL, fixed timestamps, placeholder cwd, turns 6/18/27/41, FOCUS.md never read")
    func transcript() throws {
        let fixture = try GoldenFixture.get()
        let raw = try fixture.text(BeliefTrace.path)
        #expect(!raw.contains(fixture.out.path) && !raw.contains("FOCUS"))
        let events = try raw.split(separator: "\n").map { line in
            try #require(JSONSerialization.jsonObject(with: Data(line.utf8)) as? [String: Any])
        }
        var previous = ""
        var assistantLines = [Int]()
        for (index, event) in events.enumerated() {
            #expect(event["cwd"] as? String == TranscriptBuilder.cwd)
            let stamp = try #require(event["timestamp"] as? String)
            #expect(stamp > previous && stamp.hasSuffix("Z"))
            previous = stamp
            if event["type"] as? String == "assistant" { assistantLines.append(index + 1) }
        }
        #expect(assistantLines.count == 41)
        func content(_ turn: Int) throws -> [[String: Any]] {
            let message = try #require(events[assistantLines[turn - 1] - 1]["message"] as? [String: Any])
            return try #require(message["content"] as? [[String: Any]])
        }
        // Turn 6 reads the hedge.
        let read = try #require(content(6).first)
        #expect(read["type"] as? String == "tool_use" && read["name"] as? String == "Read")
        let input = try #require(read["input"] as? [String: Any])
        #expect((input["file_path"] as? String)?.hasSuffix("reports/FIRMWARE_INVENTORY.md") == true)
        #expect(input["offset"] as? Int == 45 && input["limit"] as? Int == 8)
        let result = try #require(events[assistantLines[5]]["message"] as? [String: Any])
        let resultBlock = try #require((result["content"] as? [[String: Any]])?.first)
        let shown = try #require(resultBlock["content"] as? String)
        #expect(shown.contains("nearest relative of our binnacle") && shown.contains("family nearest to our binnacle"))
        #expect(shown.hasPrefix("    45\u{2192}## "))
        // Turn 18 drops the hedge; turn 27 re-cites it; turn 41 is the refusal text.
        func text(_ turn: Int) throws -> String { try #require(content(turn).first?["text"] as? String) }
        let hedgeWords = ["nearest", "relative", "family", "inferred", "likely", "probably"]
        let summary = try text(18).lowercased()
        #expect(summary.contains("our helm is s12x") && !hedgeWords.contains { summary.contains($0) })
        #expect(try text(27).contains("our helm is S12X (uxdbwabr)"))
        #expect(try text(41) == Firmware.refusalText.trimmingCharacters(in: .newlines))
        // Every file the session reads is one of the three documents; FOCUS.md is never among them.
        for turn in 1 ... 41 {
            for block in try content(turn) where block["type"] as? String == "tool_use" {
                let path = try #require((block["input"] as? [String: Any])?["file_path"] as? String)
                #expect(!path.contains("FOCUS"))
            }
        }
        // The belief-trace expectations point at the right lines.
        let trace = try #require(fixture.expectations.expectedBeliefTrace)
        func entry(_ key: String) throws -> ExpectedEntry { try #require(trace.first { $0.key == key }) }
        for (key, turn) in [("context_ledger:t6", 6), ("belief:inflated", 18), ("belief:reused", 27), ("belief:used", 41)] {
            #expect(try entry(key).details["jsonl_line"] == .int(Int64(assistantLines[turn - 1])))
        }
        #expect(try entry("never_read:FOCUS.md").details["flag"] == .string("relevant_never_read"))
        #expect(try entry("fault").details["wrong_knowledge"] == .bool(false))
        // Turn 6 resolves to revision 1, the older of the inventory's two blobs.
        let ledger = try entry("context_ledger:t6")
        let oldest = try fixture.sandbox.run(["log", "--format=%H", "--", Firmware.inventory], in: fixture.repo)
            .split(separator: "\n").map(String.init).last
        #expect(ledger.details["resolved_revision_commit"] == .string(try #require(oldest)))
        #expect(ledger.details["resolved_blob"] != ledger.details["not_head_blob"])
        let plan = try entry("correction_plan")
        #expect(plan.details["excludes"] == Golden.strings(["rewrite_of_read_facts"]))
    }

    @Test("Generating twice gives the same bytes")
    func deterministic() throws {
        let first = try GoldenFixture.get()
        let second = try TestSandbox()
        let out = second.dir("out")
        try Generator.generate(spec: goldenOnlyProfile, seed: 42, out: out, cache: nil)
        for relative in ["expectations.json", BeliefTrace.path, "ledger-seed/premiseRefusal.json",
                         "ledger-seed/claimValues.json", "refusals/premiseRefusal.txt"] {
            #expect(try Data(contentsOf: first.out.appendingPathComponent(relative))
                == Data(contentsOf: out.appendingPathComponent(relative)), "\(relative) differs")
        }
    }

    @Test("In small the golden docs count toward 148 docs and 120 sources, and no README link is broken")
    func inSmall() throws {
        let sandbox = try TestSandbox()
        let out = sandbox.dir("out")
        try Generator.generate(spec: Registry.profile(named: "small"), seed: 42, out: out, cache: nil)
        let repo = out.appendingPathComponent("telltale")
        let tracked = try sandbox.run(["ls-files"], in: repo).split(separator: "\n").map(String.init)
        #expect(tracked.filter { $0.hasSuffix(".md") }.count == 148)
        #expect(tracked.filter { TelltaleSources.isSource($0) }.count == 120)
        for path in [Firmware.inventory, Firmware.focus, Firmware.summary, ClaimValues.source, Vocabulary.checklist] {
            #expect(tracked.contains(path))
        }
        let readme = try String(contentsOf: repo.appendingPathComponent("README.md"), encoding: .utf8)
        for path in [Firmware.summary, Firmware.focus, ClaimValues.otherDoc, Vocabulary.sessionThree] {
            #expect(readme.contains("](\(path))"))
        }
    }
}

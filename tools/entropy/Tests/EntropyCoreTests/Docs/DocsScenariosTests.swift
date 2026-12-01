@testable import EntropyCore
import Foundation
import Testing

@Suite("Doc scenarios", .serialized)
struct DocsScenariosTests {
    // MARK: architectureFamily

    @Test("The newest architecture document has the most inbound links; two older ones mention deleted code")
    func architectureFamily() throws {
        let fixture = try DocsFixture.get()
        let family = ["docs/architecture.md", "docs/architecture-new.md", "docs/architecture-final.md",
                      "docs/architecture-final-v2.md"]
        let paths = try fixture.allPaths
        for path in family { #expect(paths.contains(path), "\(path)") }
        let counts = try fixture.inboundCounts()
        let v2 = counts["docs/architecture-final-v2.md"] ?? 0
        #expect(v2 == 7, "README plus six guides")
        #expect(counts.filter { $0.value >= v2 }.count == 1, "v2 alone has the maximum")
        for other in family.dropLast() { #expect((counts[other] ?? 0) < v2) }
        let linkers = try fixture.links().filter { $0.target == "architecture-final-v2.md" || $0.target.hasSuffix("/architecture-final-v2.md") }
        #expect(Set(linkers.map(\.from)).contains("README.md"))
        #expect(Set(linkers.map(\.from)).subtracting(["README.md"]).count == 6)
        // v2 is the newest family member: the last commit touching it is later than every other member's.
        let lastTouch = try family.map { try fixture.commitTimes(of: $0).max() ?? 0 }
        #expect(lastTouch.last == lastTouch.max())
        #expect(Set(lastTouch).count == 4)
        // The stem normalisation of §10.5 puts all four in one family.
        let stems = Set(family.map { Self.familyStem($0) })
        #expect(stems == ["docs/architecture"])
        // Two of the older documents mention code that is gone at HEAD.
        let deleted = ["engine_gateway.cpp", "parse_packet_v1"]
        let mentioning = try family.filter { path in try deleted.contains { try fixture.show(path).contains($0) } }
        #expect(mentioning == ["docs/architecture.md", "docs/architecture-new.md"])
        #expect(!(try fixture.show("docs/architecture-final-v2.md").contains("engine_gateway")))
        let cluster = fixture.expectations.expectedClusters.first { $0.kind == "version_family" && $0.canonical == "docs/architecture-final-v2.md" }
        #expect(cluster?.members == family)
    }

    static func familyStem(_ path: String) -> String {
        let drop: Set<String> = ["new", "old", "final", "latest", "updated", "revised", "draft", "wip", "copy", "backup"]
        let name = path.replacingOccurrences(of: ".md", with: "")
        let kept = name.split(separator: "-").filter { token in
            !drop.contains(String(token)) && !(token.hasPrefix("v") && token.dropFirst().allSatisfy(\.isNumber))
        }
        return kept.joined(separator: "-")
    }

    // MARK: exactAndNearDupes

    @Test("setup-copy.md is an exact copy; the trim documents overlap at J about 0.7 with containment at least 0.7")
    func duplicates() throws {
        let fixture = try DocsFixture.get()
        func normalised(_ text: String) -> String { text.split(whereSeparator: \.isWhitespace).joined(separator: " ") }
        #expect(normalised(try fixture.show("docs/setup.md")) == normalised(try fixture.show("docs/setup-copy.md")))
        #expect(try fixture.git(["rev-parse", "HEAD:docs/setup.md"]) == fixture.git(["rev-parse", "HEAD:docs/setup-copy.md"]))

        let architecture = Shingles.set(try fixture.show("TRIM_ARCHITECTURE.md"))
        let plan = Shingles.set(try fixture.show("TRIM_PLAN_V2.md"))
        let jaccard = Double(architecture.intersection(plan).count) / Double(architecture.union(plan).count)
        #expect(abs(jaccard - 0.70) <= 0.03, "J = \(jaccard)")
        #expect(Double(plan.intersection(architecture).count) / Double(plan.count) >= 0.70)
        let near = fixture.expectations.expectedClusters.first { $0.kind == "near_duplicate" }
        if case let .double(recorded)? = near?.details?["jaccard"] { #expect(abs(recorded - jaccard) < 0.01) } else {
            Issue.record("the near_duplicate cluster has no jaccard")
        }

        // The section appears word for word in exactly two guides.
        let heading = "## Calibrating the sensor offsets"
        var holders = [String]()
        var bodies = Set<String>()
        for path in try fixture.markdownPaths {
            let text = try fixture.show(path)
            guard let range = text.range(of: heading) else { continue }
            holders.append(path)
            let body = text[range.upperBound...].components(separatedBy: "\n## ").first ?? ""
            bodies.insert(body)
            #expect(Shingles.words(body).count >= 40)
        }
        #expect(holders.sorted() == ["docs/dashboard.md", "docs/operator-guide.md"])
        #expect(bodies.count == 1)
    }

    // MARK: brokenLinks

    @Test("Exactly four links are broken, one of each kind, and each expectation names the exact fix")
    func brokenLinks() throws {
        let fixture = try DocsFixture.get()
        var broken = [(DocsFixture.Link, DocsFixture.Resolution)]()
        for link in try fixture.links() {
            let resolution = try fixture.resolve(link)
            if case .ok = resolution { continue }
            broken.append((link, resolution))
        }
        #expect(broken.count == 4)
        let kinds = broken.map { entry -> String in
            switch entry.1 {
            case .missingFile: "missing_file"
            case .missingAnchor: "missing_anchor"
            case .caseMismatch: "case_mismatch"
            case .ok: "ok"
            }
        }
        // The fourth is a missing file whose old name git knows as a rename.
        #expect(kinds.sorted() == ["case_mismatch", "missing_anchor", "missing_file", "missing_file"])
        let renamedFrom = try fixture.git(["log", "--follow", "--name-status", "--format=", "-M50%", "--", "docs/hardware-support.md"])
        #expect(renamedFrom.contains("docs/hardware-matrix.md\tdocs/hardware-support.md"))
        let renamedLink = broken.first { $0.0.target == "hardware-matrix.md" }
        #expect(renamedLink?.1 == .missingFile)

        let rules = Set([DocsCommon.Rule.brokenLink, DocsCommon.Rule.brokenAnchor, DocsCommon.Rule.caseMismatch,
                         DocsCommon.Rule.linkToRenamed])
        let findings = fixture.expectations.expectedFindings.filter { rules.contains($0.rule) }
        #expect(findings.count == 4)
        #expect(Set(findings.map(\.rule)) == rules)
        for finding in findings {
            // The expected line holds the broken link, and the link is one the resolver rejects.
            let link = broken.first { $0.0.from == finding.path && $0.0.line == finding.line }
            #expect(link != nil, "\(finding.path):\(finding.line)")
            guard let link, case let .string(suggestion)? = finding.details?["suggestion"] else { continue }
            // Applying the suggestion fixes the link.
            let fixed = DocsFixture.Link(from: link.0.from, target: suggestion, line: link.0.line)
            if case .ok = try fixture.resolve(fixed) {} else { Issue.record("suggestion \(suggestion) does not resolve") }
        }
    }

    // MARK: deletedReferences

    @Test("Deleted code is mentioned by docs that survive; severity follows the document's intent")
    func deletedReferences() throws {
        let fixture = try DocsFixture.get()
        let paths = try fixture.allPaths
        #expect(!paths.contains("src/gateway/engine_gateway.cpp"))
        #expect(!paths.contains("scripts/flash.sh"))
        #expect(!(try fixture.show("src/can/packet_codec.cpp").contains("parse_packet_v1")))
        // They existed before: the history knows each one.
        #expect(try fixture.git(["log", "--format=%h", "--diff-filter=D", "--", "src/gateway/engine_gateway.cpp"]).isEmpty == false)
        #expect(try fixture.git(["log", "--format=%h", "--diff-filter=D", "--", "scripts/flash.sh"]).isEmpty == false)
        #expect(try fixture.git(["log", "--format=%h", "-S", "parse_packet_v1", "--", "src/can/packet_codec.cpp"]).split(separator: "\n").count == 2)
        let findings = fixture.expectations.expectedFindings.filter { $0.rule == DocsCommon.Rule.missingReference }
        #expect(findings.count == 4)
        let bySeverity = Dictionary(grouping: findings, by: \.severity)
        #expect(Set(bySeverity[.high]?.map(\.path) ?? []) == ["docs/architecture.md", "docs/architecture-new.md"])
        #expect(Set(bySeverity[.medium]?.map(\.path) ?? []) == ["docs/can-gateway.md", "docs/flashing.md"])
    }

    // MARK: orphansAndIsland

    @Test("Three documents have no inbound link; four more only link each other and were last touched about seven months ago")
    func orphansAndIsland() throws {
        let fixture = try DocsFixture.get()
        let counts = try fixture.inboundCounts()
        let orphans = ["docs/glossary.md", "docs/release-checklist.md", "docs/vendor-evaluation.md"]
        for orphan in orphans { #expect((counts[orphan] ?? 0) == 0, "\(orphan)") }

        let island = (try fixture.markdownPaths).filter { $0.hasPrefix("docs/legacy-telemetry/") }.sorted()
        #expect(island.count == 4)
        // Every link into an island document comes from the island; every island link stays inside it.
        for link in try fixture.links() {
            guard case let .ok(target) = try fixture.resolve(link) else { continue }
            #expect(island.contains(target) == island.contains(link.from) || !island.contains(target),
                    "\(link.from) -> \(target)")
            if island.contains(target) { #expect(island.contains(link.from)) }
        }
        // The island is one connected component (union-find over the undirected links).
        var parent = Dictionary(uniqueKeysWithValues: island.map { ($0, $0) })
        func find(_ x: String) -> String { parent[x] == x ? x : find(parent[x] ?? x) }
        for link in try fixture.links() where island.contains(link.from) {
            if case let .ok(target) = try fixture.resolve(link), island.contains(target) { parent[find(link.from)] = find(target) }
        }
        #expect(Set(island.map(find)).count == 1)
        // Nothing links to the island from the README or any root.
        #expect(try !fixture.show("README.md").contains("legacy-telemetry"))
        // The island as a whole was last touched about seven months before HEAD (a quiet stretch can add a few days).
        let newest = try island.map { try fixture.daysUntouched($0) }.min() ?? 0
        #expect(newest >= 213 && newest <= 225, "\(newest) days")
        let findings = fixture.expectations.expectedFindings
        #expect(findings.filter { $0.rule == DocsCommon.Rule.orphanNoInbound }.map(\.path).sorted() == orphans)
        #expect(findings.filter { $0.rule == DocsCommon.Rule.orphanIsland }.count == 1)
        #expect(fixture.expectations.expectedClusters.contains { $0.kind == "island" && $0.members == island })
    }

    // MARK: completedPlan

    @Test("The plan has 19 of 20 tasks checked and was last touched 40 days before HEAD")
    func completedPlan() throws {
        let fixture = try DocsFixture.get()
        let lines = try fixture.show("IMPLEMENTATION_PLAN.md").components(separatedBy: "\n")
        let checked = lines.filter { $0.hasPrefix("- [x]") }.count
        let total = lines.filter { $0.hasPrefix("- [x]") || $0.hasPrefix("- [ ]") }.count
        #expect(total == 20)
        #expect(Double(checked) / Double(total) == 0.95)
        let days = try fixture.daysUntouched("IMPLEMENTATION_PLAN.md")
        #expect(days >= 40 && days <= 50, "\(days) days")
        let finding = fixture.expectations.expectedFindings.first { $0.rule == DocsCommon.Rule.planProbablyCompleted }
        #expect(finding?.path == "IMPLEMENTATION_PLAN.md")
        #expect(finding?.severity == .info)
    }

    // MARK: agentBurst

    @Test("One Claude Code commit creates five root-level session artifacts")
    func agentBurst() throws {
        let fixture = try DocsFixture.get()
        let burst = fixture.expectations.expectedClusters.first { $0.kind == "doc_burst" }
        let members = try #require(burst?.members)
        #expect(members.count == 5)
        var commits = Set<String>()
        for path in members {
            #expect(!path.contains("/"), "\(path) is at the root")
            #expect(path.hasPrefix("SESSION_SUMMARY_") || path.hasSuffix("_ANALYSIS.md"))
            let log = try fixture.git(["log", "--format=%H", "--diff-filter=A", "--", path]).trimmingCharacters(in: .whitespacesAndNewlines)
            commits.insert(log)
        }
        #expect(commits.count == 1)
        let commit = try #require(commits.first)
        let message = try fixture.git(["log", "-1", "--format=%B", commit])
        #expect(message.contains("Co-Authored-By: Claude <noreply@anthropic.com>"))
        #expect(message.contains(AgentSession.generatedLine))
        let added = try fixture.git(["show", "--diff-filter=A", "--name-only", "--format=", commit]).split(separator: "\n")
        #expect(Set(added.map(String.init)) == Set(members))
        // Nothing links to them.
        let counts = try fixture.inboundCounts()
        for path in members { #expect((counts[path] ?? 0) == 0) }
        let days = Double(try fixture.headTime() - (Int64(try fixture.git(["log", "-1", "--format=%ct", commit]).trimmingCharacters(in: .whitespacesAndNewlines)) ?? 0)) / 86400
        #expect(days >= 20 && days < 22)
    }

    // MARK: renameRewrite

    @Test("One commit deletes the old path and adds the new one with 80 percent of the lines changed and the same H1")
    func renameRewrite() throws {
        let fixture = try DocsFixture.get()
        let commits = try fixture.git(["log", "--format=%H", "--", "docs/calibration-guide.md"]).split(separator: "\n")
        #expect(commits.count == 1)
        let commit = String(commits[0])
        // Rename detection at git's default 50 percent does not pair them: the heuristic has to.
        let status = try fixture.git(["show", "--name-status", "--format=", "-M", commit])
        #expect(status.contains("D\tdocs/sensor-calibration.md"))
        #expect(status.contains("A\tdocs/calibration-guide.md"))
        let old = try fixture.show("docs/sensor-calibration.md", at: "\(commit)~1").components(separatedBy: "\n")
        let new = try fixture.show("docs/calibration-guide.md").components(separatedBy: "\n")
        #expect(old.first == new.first)
        let body = old.filter { !$0.isEmpty && !$0.hasPrefix("#") }
        let newBody = new.filter { !$0.isEmpty && !$0.hasPrefix("#") }
        #expect(body.count == newBody.count)
        let changed = zip(body, newBody).filter { $0 != $1 }.count
        #expect(Double(changed) / Double(body.count) == 0.8)
    }

    // MARK: manifestFacts

    @Test("SETUP.md says Node 18 and npm; .nvmrc pins 22, pnpm-lock.yaml exists and the README says Node 20")
    func manifestFacts() throws {
        let fixture = try DocsFixture.get()
        let setup = try fixture.show("SETUP.md")
        #expect(setup.contains("Node 18") && setup.contains("npm install"))
        #expect(try fixture.show(".nvmrc").trimmingCharacters(in: .whitespacesAndNewlines) == "22")
        #expect(try fixture.allPaths.contains("pnpm-lock.yaml"))
        let readme = try fixture.show("README.md")
        #expect(readme.contains("Node 20"))
        #expect(!readme.contains("Node 22") && !readme.contains("Node 18"))
        let rules = fixture.expectations.expectedFindings.filter { $0.path == "SETUP.md" || $0.path == "README.md" }.map(\.rule)
        #expect(rules.filter { $0 == DocsCommon.Rule.toolchainMismatch }.count == 2)
        #expect(rules.filter { $0 == DocsCommon.Rule.commandMismatch }.count == 1)
    }

    // MARK: every expectation

    @Test("Every expected finding names a line that contains its needle, and its rule id is one the spec defines")
    func expectationsMatchFiles() throws {
        let fixture = try DocsFixture.get()
        let spec = try String(contentsOf: URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("design/APP_DESIGN.md"), encoding: .utf8)
        for finding in fixture.expectations.expectedFindings {
            #expect(spec.contains("`\(finding.rule)`") || spec.contains("\(finding.rule) "), "\(finding.rule) is not in the spec")
            #expect(finding.defaultState == FindingState.defaultState(for: finding.basis))
            if let needle = finding.needle {
                let lines = try fixture.show(finding.path).components(separatedBy: "\n")
                #expect(lines[finding.line - 1].contains(needle), "\(finding.path):\(finding.line)")
            } else {
                #expect(finding.line == 0)
            }
        }
    }

    @Test("A second seed still plants the near duplicate in range")
    func otherSeed() throws {
        let fixture = try DocsFixture(seed: 7)
        let architecture = Shingles.set(try fixture.show("TRIM_ARCHITECTURE.md"))
        let plan = Shingles.set(try fixture.show("TRIM_PLAN_V2.md"))
        let jaccard = Double(architecture.intersection(plan).count) / Double(architecture.union(plan).count)
        #expect(abs(jaccard - 0.70) <= 0.03)
        #expect(try fixture.inboundCounts()["docs/architecture-final-v2.md"] == 7)
    }
}

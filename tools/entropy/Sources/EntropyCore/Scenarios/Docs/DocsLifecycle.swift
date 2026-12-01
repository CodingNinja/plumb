import Foundation

extension DocsScenarios {
    /// Three orphans and a four-document island nobody outside it links to, last touched seven months before HEAD.
    static func orphansAndIsland(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let repoName = repo.name

        let orphans: [(path: String, text: String)] = [
            ("docs/vendor-evaluation.md", """
             # Vendor evaluation

             Three suppliers quoted for the controller boards. The cheapest quote had the longest lead time, so the
             team kept the second supplier for the first batch.
             """),
            ("docs/glossary.md", """
             # Glossary

             Binnacle: the instrument cluster controller. Helm: the steering column controller. Gateway: the bridge
             between the vehicle bus and the telemetry pipeline.
             """),
            ("docs/release-checklist.md", """
             # Release checklist

             Confirm that the bench checks passed, that the image hash matches the build log and that the notes list
             every change since the last tag.
             """),
        ]
        for orphan in orphans {
            repo.write(orphan.path, orphan.text + "\n", at: .fraction(1, of: 3))
            try context.expect(rule: DocsCommon.Rule.orphanNoInbound, path: orphan.path, line: .document,
                               severity: .low, basis: .observed)
        }

        // The island: four documents that only link each other (a ring), none reachable from a root.
        let island = ["overview", "collector", "wire-format", "retention"]
        let prefix = "docs/legacy-telemetry/"
        let texts: [String: String] = [
            "overview": "The legacy telemetry stack collected vehicle signals before the current pipeline existed.",
            "collector": "The collector polled each controller once per second and wrote the raw values to disk.",
            "wire-format": "Values travelled as fixed-width records with a two byte header and a trailing checksum.",
            "retention": "Raw files were kept for thirty days and then compressed into weekly archives.",
        ]
        for (index, name) in island.enumerated() {
            let next = island[(index + 1) % island.count]
            let title = name.replacingOccurrences(of: "-", with: " ").capitalized
            repo.write("\(prefix)\(name).md", """
                       # Legacy telemetry: \(title)

                       \(texts[name] ?? "")

                       Next: [\(next)](\(next).md)
                       """ + "\n", at: .daysBeforeHead(260))
        }
        // The last touch of the island is seven months (about 215 days) before HEAD.
        repo.modify("\(prefix)retention.md", at: .daysBeforeHead(215)) { data in
            data + Data("\nThe weekly archives were deleted when the old collector was switched off.\n".utf8)
        }

        let members = island.map { "\(prefix)\($0).md" }.sorted()
        for path in members {
            try context.expect(rule: DocsCommon.Rule.orphanUnreachable, path: path, line: .document,
                               severity: .info, basis: .observed)
        }
        for path in orphans.map(\.path) {
            try context.expect(rule: DocsCommon.Rule.orphanUnreachable, path: path, line: .document,
                               severity: .info, basis: .observed)
        }
        try context.expect(rule: DocsCommon.Rule.orphanIsland, path: members[0], line: .document, severity: .info,
                           basis: .observed, details: ["doc_count": .int(4), "members": .array(members.map { .string($0) })])
        context.record { expectations in
            expectations.expectedClusters.append(ExpectedCluster(
                scenario: "orphansAndIsland", repo: repoName, kind: "island", members: members,
                details: ["doc_count": .int(4), "last_touched_months_before_head": .int(7),
                          "label": .string("legacy telemetry")]
            ))
        }
    }

    /// `IMPLEMENTATION_PLAN.md`: 19 of 20 tasks checked, untouched for 40 days before HEAD.
    static func completedPlan(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let repoName = repo.name
        let tasks = (1 ... 20).map { "Task \($0): " + planTaskNames[$0 - 1] }
        func plan(checked: Int) -> String {
            var text = "# Implementation plan\n\nTelemetry rewrite, in order.\n\n## Tasks\n\n"
            for (index, task) in tasks.enumerated() {
                text += "- [\(index < checked ? "x" : " ")] \(task)\n"
            }
            return text
        }
        repo.write("IMPLEMENTATION_PLAN.md", plan(checked: 12), at: .fraction(1, of: 6))
        repo.write("IMPLEMENTATION_PLAN.md", plan(checked: 19), at: .daysBeforeHead(40))
        DocsCommon.expectDoc(context, repo: repoName, path: "IMPLEMENTATION_PLAN.md", [
            "intent": .string("plan"), "tasks_total": .int(20), "tasks_checked": .int(19),
            "completion": .double(0.95), "lifecycle_base": .string("completed"),
            "days_untouched_before_head": .int(40), "safe_to_archive": .bool(true),
        ])
        try context.expect(rule: DocsCommon.Rule.planProbablyCompleted, path: "IMPLEMENTATION_PLAN.md",
                           line: .document, severity: .info, basis: .observed,
                           details: ["completion": .double(0.95), "lifecycle_base": .string("completed")])
    }

    static let planTaskNames = [
        "define the frame schema", "write the gateway skeleton", "add the CAN adapter", "decode the speed signals",
        "decode the engine signals", "add the queue between stages", "persist decoded frames", "add the replay command",
        "build the first dashboard panel", "add the alarm panel", "add the settings page", "cover the decoder with tests",
        "cover the queue with tests", "write the operator guide", "profile the gateway", "reduce the memory footprint",
        "add the export command", "document the wire format", "review the failure modes", "tag the first release",
    ]

    /// One Claude Code commit that creates five session artifacts at the repository root.
    static func agentBurst(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let repoName = repo.name
        let session = AgentSession(id: "burst-session", human: Identity.humans[1])
        let position = Position.daysBeforeHead(20)
        repo.commit(at: position, CommitMeta(
            author: session.human,
            message: session.message("Analyse the gateway and summarise the session"),
            trailers: session.trailers
        ))
        let files: [(path: String, topic: String)] = [
            ("SESSION_SUMMARY_PACKET_PARSING.md", "packet parsing"),
            ("SESSION_SUMMARY_FLASH_TOOLING.md", "flash tooling"),
            ("GATEWAY_ANALYSIS.md", "gateway behaviour under load"),
            ("SAMPLING_ANALYSIS.md", "sampling schedule"),
            ("LATENCY_ANALYSIS.md", "end to end latency"),
        ]
        for file in files {
            repo.write(file.path, """
                       # \(file.topic.prefix(1).uppercased() + file.topic.dropFirst())

                       ## 2026-10-12 10:04

                       Looked at \(file.topic) in this session. The findings below are working notes, not decisions.

                       ## 2026-10-12 10:09

                       Next steps: confirm the numbers with a longer capture before changing anything.
                       """ + "\n", at: position)
        }
        let paths = files.map(\.path).sorted()
        context.record { expectations in
            expectations.expectedClusters.append(ExpectedCluster(
                scenario: "agentBurst", repo: repoName, kind: "doc_burst", members: paths,
                details: ["agent_kind": .string("claude_code"), "doc_count": .int(5),
                          "window_minutes_at_most": .int(10), "safe_to_archive_after_days": .int(14)]
            ))
            expectations.negative.append(NegativeExpectation(
                scenario: "agentBurst", rule: DocsCommon.Rule.neverFinalised,
                note: "the artifacts are 20 days old at HEAD; the rule needs more than 30", repo: repoName
            ))
        }
        for path in paths {
            DocsCommon.expectDoc(context, repo: repoName, path: path, [
                "is_session_artifact": .bool(true), "safe_to_archive_after_days": .int(14),
                "created_by_agent": .bool(true),
            ])
        }
    }

    /// One commit renames a doc and rewrites 80 percent of it: git sees a delete and an add, the heading is kept.
    static func renameRewrite(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let repoName = repo.name
        let old = (1 ... 10).map { "Calibration step \($0) of the old procedure uses the manual jig and a paper log." }
        var rewritten = old
        for index in 0 ..< 8 {
            rewritten[index] = "Calibration step \(index + 1) now runs from the dashboard and records itself in the rig log."
        }
        func render(_ lines: [String]) -> String {
            "# Sensor calibration\n\n" + lines.joined(separator: "\n") + "\n"
        }
        repo.write("docs/sensor-calibration.md", render(old), at: .fraction(3, of: 10))
        repo.rename("docs/sensor-calibration.md", to: "docs/calibration-guide.md",
                    content: Data(render(rewritten).utf8), at: .fraction(3, of: 4))
        DocsCommon.expectDoc(context, repo: repoName, path: "docs/calibration-guide.md", [
            "lineage_from": .string("docs/sensor-calibration.md"), "lineage_via": .string("lineage_heuristic"),
            "rewritten_fraction": .double(0.8), "same_commit": .bool(true), "same_h1": .bool(true),
        ])
    }

    /// `SETUP.md` says Node 18 and npm; `.nvmrc` pins 22, a pnpm lockfile exists, the README says Node 20.
    static func manifestFacts(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let repoName = repo.name
        repo.write("SETUP.md", """
        # Setup

        Install Node 18 and then run the install step for the dashboard tooling.

        ```sh
        npm install
        ```

        Start the dashboard with `npm run dev` once the install has finished.
        """ + "\n", at: .fraction(1, of: 20))
        repo.write(".nvmrc", "18\n", at: .fraction(1, of: 20))
        repo.modify(".nvmrc", at: .fraction(1, of: 2)) { _ in Data("22\n".utf8) }
        repo.write("pnpm-lock.yaml", "lockfileVersion: '9.0'\n\nimporters:\n  .: {}\n", at: .fraction(1, of: 20))

        repo.fragment(file: "README.md", key: "docs-requirements", order: 30, text: """
        ## Requirements

        The dashboard tooling is tested with Node 20.
        """, from: .fraction(1, of: 10))
        let links = [
            ("Setup", "SETUP.md"), ("Bench setup", "docs/setup.md"), ("Architecture", "docs/architecture-final-v2.md"),
            ("CAN gateway", "docs/can-gateway.md"), ("Flashing", "docs/flashing.md"),
            ("Telemetry pipeline", "docs/telemetry-pipeline.md"), ("Operator guide", "docs/operator-guide.md"),
            ("Dashboard", "docs/dashboard.md"), ("Release process", "docs/release-process.md"),
            ("Hardware support", "docs/hardware-support.md"), ("Calibration", "docs/calibration-guide.md"),
            ("Trim architecture", "TRIM_ARCHITECTURE.md"), ("Implementation plan", "IMPLEMENTATION_PLAN.md"),
        ]
        repo.fragment(file: "README.md", key: "docs-links", order: 31, text:
            "## Documentation\n\n" + links.map { "- [\($0.0)](\($0.1))" }.joined(separator: "\n"),
            from: .fraction(7, of: 10))

        try context.expect(rule: DocsCommon.Rule.toolchainMismatch, path: "SETUP.md", line: .needle("Node 18"),
                           severity: .medium, basis: .observed,
                           details: ["says": .string("18"), "manifest": .string(".nvmrc"), "manifest_value": .string("22")])
        try context.expect(rule: DocsCommon.Rule.toolchainMismatch, path: "README.md", line: .needle("Node 20"),
                           severity: .medium, basis: .observed,
                           details: ["says": .string("20"), "manifest": .string(".nvmrc"), "manifest_value": .string("22")])
        try context.expect(rule: DocsCommon.Rule.commandMismatch, path: "SETUP.md", line: .needle("npm install"),
                           severity: .medium, basis: .observed,
                           details: ["says": .string("npm"), "repo_uses": .string("pnpm"),
                                     "evidence": .string("pnpm-lock.yaml")])
        try context.expect(rule: DocsCommon.Rule.competing, path: "SETUP.md", line: .document, severity: .medium,
                           basis: .inferred, details: ["competes_with": .string("README.md")])
        context.record { expectations in
            expectations.expectedClusters.append(ExpectedCluster(
                scenario: "manifestFacts", repo: repoName, kind: "contested", members: ["README.md", "SETUP.md"],
                details: ["topic": .string("setup"), "disagree_on": .string("node version")]
            ))
        }
    }
}

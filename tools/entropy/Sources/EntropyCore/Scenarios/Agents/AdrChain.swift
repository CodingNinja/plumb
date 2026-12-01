import Foundation

/// Decision records and the investigation. Everything under docs/ avoids hedge words and directives and has no code
/// fences, because filler checks (Telltale tests) apply to the whole docs/ tree.
enum DecisionFiles {
    static let adr1Path = "docs/decisions/0001-store-trip-logs-as-flat-files.md"
    static let adr4Path = "docs/decisions/0004-store-trip-logs-in-sqlite.md"
    static let adr7Path = "docs/decisions/0007-use-redis-for-rate-limiting.md"
    static let adr12Path = "docs/decisions/0012-use-postgres-for-the-fleet-dashboard.md"
    static let investigationPath = "docs/investigations/live-updates.md"

    static func adr1(status: String) -> String {
        AgentsKit.text([
            "# ADR-0001: Store trip logs as flat files", "",
            "Status: \(status)", "",
            "## Context", "",
            "The first telemetry recorder writes one trip per day. The data is small and one process reads it.", "",
            "## Decision", "",
            "Trip logs are stored as flat CSV files in the logs folder, one file per trip.", "",
            "## Consequences", "",
            "- No database to install on the boat.",
            "- Queries across trips read every file.",
        ])
    }

    static let adr1Superseded = adr1(status: "Superseded by [ADR-0004](0004-store-trip-logs-in-sqlite.md)")

    static let adr4 = AgentsKit.text([
        "# ADR-0004: Store trip logs in SQLite", "",
        "Status: Accepted", "",
        "Supersedes [ADR-0001](0001-store-trip-logs-as-flat-files.md).", "",
        "## Context", "",
        "Queries across trips over flat files became slow once the logs folder held a few hundred trips.", "",
        "## Decision", "",
        "Trip logs are stored in a single SQLite database file on the device.", "",
        "## Consequences", "",
        "- One file to back up.",
        "- Queries across trips use SQL.",
    ])

    static let adr7 = AgentsKit.text([
        "# ADR-0007: Use Redis for rate limiting", "",
        "Status: Rejected", "",
        "## Context", "",
        "The fleet API needs per-device rate limiting. It runs on a single box, and the team has no budget for "
            + "operating more services.", "",
        "## Options", "",
        "- Redis through the ioredis client. Rejected: single-box deploy, no ops budget.",
        "- A hosted rate-limit service. Rejected: it adds a network call to every request.",
        "- A counter table in SQLite. Chosen: it reuses the database from "
            + "[ADR-0004](0004-store-trip-logs-in-sqlite.md).", "",
        "## Decision", "",
        "Redis is rejected. Rate limits live in a SQLite counter table.",
    ])

    static let adr12 = AgentsKit.text([
        "# ADR-0012: Use Postgres for the fleet dashboard", "",
        "Status: Accepted", "",
        "## Context", "",
        "The fleet dashboard serves many users and needs concurrent writers, because several boats upload at once. "
            + "SQLite from [ADR-0004](0004-store-trip-logs-in-sqlite.md) stays on the device for trip logs, and the "
            + "rate limit table from [ADR-0007](0007-use-redis-for-rate-limiting.md) is unchanged.", "",
        "## Options", "",
        "- Postgres. Chosen: it accepts many writers at once.",
        "- One SQLite file per fleet. Rejected: a single writer cannot keep up with the uploads.", "",
        "## Decision", "",
        "The fleet dashboard stores its data in Postgres.",
    ])

    static let decisionLinks = AgentsKit.text([
        "## Decisions", "",
        "- [ADR-0001](\(adr1Path)) flat files for trip logs, superseded.",
        "- [ADR-0004](\(adr4Path)) SQLite for trip logs.",
        "- [ADR-0007](\(adr7Path)) Redis for rate limiting, rejected.",
        "- [ADR-0012](\(adr12Path)) Postgres for the fleet dashboard.",
    ])

    static let investigation = AgentsKit.text([
        "# Investigation: live updates for the dashboard", "",
        "## Question", "",
        "How does the dashboard get fresh trim and depth readings while a trip is running?", "",
        "## Findings", "",
        "- Readings arrive from the boat every second.",
        "- The dashboard shows a new value at most every five seconds.",
        "- The BLE link between boat and phone drops now and then.", "",
        "## Alternatives considered", "",
        "- Polling: chosen. The dashboard asks the API for new readings every five seconds.",
        "- Subscriptions: deferred. Revisit once the BLE link supports notification batching.",
        "- Hybrid of polling and push: rejected. Two code paths for one feed, with no gain at this rate.", "",
        "## Decision", "",
        "We chose polling because it matches the five second refresh and needs no new server code.",
    ])

    static let investigationLinks = AgentsKit.text([
        "## Investigations", "",
        "- [Live updates for the dashboard](\(investigationPath)) compares polling, subscriptions and a hybrid.",
    ])
}

extension AgentsScenarios {
    /// ADR-0001 → superseded by ADR-0004; ADR-0007 rejects Redis; ADR-0012 accepts Postgres after CLAUDE.md's
    /// "SQLite only" rule.
    static func adrChain(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let kit = AgentsKit.self
        repo.commit(at: .slot(8), kit.meta(kit.mara, "Record ADR-0001: trip logs as flat files"))
        repo.write(DecisionFiles.adr1Path, DecisionFiles.adr1(status: "Accepted"), at: .slot(8))
        repo.commit(at: .slot(16), kit.meta(kit.mara, "Record ADR-0004 and supersede ADR-0001"))
        repo.write(DecisionFiles.adr4Path, DecisionFiles.adr4, at: .slot(16))
        repo.write(DecisionFiles.adr1Path, DecisionFiles.adr1Superseded, at: .slot(16))
        repo.commit(at: .slot(60), kit.meta(kit.theo, "Record ADR-0007: Redis rejected for rate limiting"))
        repo.write(DecisionFiles.adr7Path, DecisionFiles.adr7, at: .slot(60))
        repo.commit(at: .slot(230), kit.meta(kit.priya, "Record ADR-0012: Postgres for the fleet dashboard"))
        repo.write(DecisionFiles.adr12Path, DecisionFiles.adr12, at: .slot(230))
        repo.fragment(file: "README.md", key: "42-decisions", order: 42, text: DecisionFiles.decisionLinks,
                      from: .slot(230))

        try context.expect(
            rule: "instructions.stale_vs_decision@1", path: "CLAUDE.md", line: .needle("Use SQLite only"),
            severity: kit.bumped(.medium), basis: .inferred,
            details: kit.object(["decision": .string("adr:0012"),
                                 "note": .string("ADR-0012 accepts Postgres after this rule"),
                                 "base_severity": .string(Severity.medium.rawValue)]))

        context.record {
            $0.expectedDecisions += [
                ExpectedDecision(scenario: "adrChain", repo: "telltale", key: "adr:0001", status: "superseded",
                                 details: kit.object(["path": .string(DecisionFiles.adr1Path),
                                                      "superseded_by": .string("adr:0004")])),
                ExpectedDecision(scenario: "adrChain", repo: "telltale", key: "adr:0004", status: "accepted",
                                 details: kit.object(["path": .string(DecisionFiles.adr4Path),
                                                      "supersedes": .string("adr:0001")])),
                ExpectedDecision(
                    scenario: "adrChain", repo: "telltale", key: "adr:0007", status: "rejected",
                    options: [ExpectedOption(title: "Redis", outcome: "rejected"),
                              ExpectedOption(title: "Hosted rate-limit service", outcome: "rejected"),
                              ExpectedOption(title: "SQLite counter table", outcome: "accepted")],
                    details: kit.object(["path": .string(DecisionFiles.adr7Path),
                                         "reason": .string("single-box deploy, no ops budget"),
                                         "tripwires": kit.strings(["ioredis"])])),
                ExpectedDecision(
                    scenario: "adrChain", repo: "telltale", key: "adr:0012", status: "accepted",
                    options: [ExpectedOption(title: "Postgres", outcome: "accepted"),
                              ExpectedOption(title: "SQLite file per fleet", outcome: "rejected")],
                    details: kit.object(["path": .string(DecisionFiles.adr12Path),
                                         "makes_stale": .string("CLAUDE.md: Use SQLite only")])),
            ]
        }
    }

    /// An investigation with "Alternatives considered": polling chosen, subscriptions deferred with a revisit
    /// condition, hybrid rejected.
    static func investigationWithIdeas(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let kit = AgentsKit.self
        repo.commit(at: .slot(120), kit.meta(kit.priya, "Investigate live updates for the dashboard"))
        repo.write(DecisionFiles.investigationPath, DecisionFiles.investigation, at: .slot(120))
        repo.fragment(file: "README.md", key: "43-investigations", order: 43,
                      text: DecisionFiles.investigationLinks, from: .slot(120))

        let path = DecisionFiles.investigationPath
        let text = DecisionFiles.investigation
        let subscriptionsLine = try kit.line(of: "Subscriptions: deferred", in: text)
        let hybridLine = try kit.line(of: "Hybrid of polling and push: rejected", in: text)
        context.record {
            $0.expectedDecisions.append(ExpectedDecision(
                scenario: "investigationWithIdeas", repo: "telltale", key: "investigation:live-updates",
                status: "accepted",
                options: [ExpectedOption(title: "Polling", outcome: "accepted"),
                          ExpectedOption(title: "Subscriptions", outcome: "deferred"),
                          ExpectedOption(title: "Hybrid of polling and push", outcome: "rejected")],
                details: kit.object(["path": .string(path), "basis": .string("inferred"),
                                     "heading": .string("Decision")])))
            $0.expectedIdeas += [
                ExpectedEntry(
                    scenario: "investigationWithIdeas", repo: "telltale", path: path, key: "idea:subscriptions",
                    details: kit.object([
                        "title": .string("Subscriptions"), "status": .string("deferred"),
                        "basis": .string("inferred"),
                        "revisit_condition": .string("the BLE link supports notification batching"),
                        "line": .int(Int64(subscriptionsLine)),
                    ])),
                ExpectedEntry(
                    scenario: "investigationWithIdeas", repo: "telltale", path: path, key: "idea:hybrid",
                    details: kit.object([
                        "title": .string("Hybrid of polling and push"), "status": .string("rejected"),
                        "basis": .string("inferred"),
                        "line": .int(Int64(hybridLine)),
                    ])),
            ]
        }
    }
}

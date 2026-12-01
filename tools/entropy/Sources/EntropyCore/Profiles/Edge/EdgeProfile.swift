import Foundation

/// The `edge` profile: one repository folder per §10.17 case (§15.4). Each scenario plans its own compact
/// repository (named like the case) and records `expected_docs` labels plus a `negative` entry asserting that the
/// case produces no High finding. Git-shaped cases live in EdgeGitCases.swift, content-shaped ones in
/// EdgeContentCases.swift.
public enum EdgeProfile {
    public static let all = [
        Scenario("sparseCheckout", sparseCheckout),
        Scenario("partialClone", partialClone),
        Scenario("caseOnlyRename", caseOnlyRename),
        Scenario("generatedDocs", generatedDocs),
        Scenario("nestedRepo", nestedRepo),
        Scenario("encodings", encodings),
        Scenario("hugeDoc", hugeDoc),
        Scenario("lfsPointers", lfsPointers),
        Scenario("sha256Repo", sha256Repo),
        Scenario("bareWithWorktrees", bareWithWorktrees),
        Scenario("movedRepo", movedRepo),
        Scenario("futureCommits", futureCommits),
        Scenario("nonEnglish", nonEnglish),
        Scenario("dubiousOwnership", dubiousOwnership),
    ]

    /// The rule name of the "no High finding at all" negative entry.
    static let anyHigh = "any@high"
}

/// Shared planning and expectation helpers of the edge scenarios.
enum EdgeKit {
    static let people = Identity.humans

    /// Plans repository `name` with one commit per message, authors rotating through the three humans.
    /// Callers add the files with `plan.write(_, _, at: .slot(i))`.
    @discardableResult
    static func repo(_ context: ScenarioContext, _ name: String, messages: [String],
                     objectFormat: ObjectFormat = .sha1) throws -> RepoPlan {
        let plan = try context.createRepo(name, mainLength: messages.count, objectFormat: objectFormat)
        for (slot, message) in messages.enumerated() {
            plan.commit(at: .slot(slot), CommitMeta(author: people[slot % people.count], message: message))
        }
        return plan
    }

    static func entry(_ scenario: String, repo: String, path: String? = nil, key: String? = nil,
                      _ details: KeyValuePairs<String, JSONValue>) -> ExpectedEntry {
        ExpectedEntry(scenario: scenario, repo: repo, path: path, key: key, details: ProfileKit.object(details))
    }

    static func addDocs(_ recorder: some ExpectationRecorder, _ entries: [ExpectedEntry]) {
        recorder.record { $0.expectedDocs = ($0.expectedDocs ?? []) + entries }
    }

    static func addCounts(_ recorder: some ExpectationRecorder, _ counts: [ExpectedCount]) {
        recorder.record { $0.expectedCounts = ($0.expectedCounts ?? []) + counts }
    }

    /// "Zero false High findings": the case (or one path in it) must not produce any High finding.
    static func noHigh(_ recorder: some ExpectationRecorder, _ scenario: String, repo: String, path: String? = nil,
                       _ note: String) {
        recorder.record {
            $0.negative.append(NegativeExpectation(scenario: scenario, rule: EdgeProfile.anyHigh, note: note,
                                                   repo: repo, path: path))
        }
    }

    static func negative(_ recorder: some ExpectationRecorder, _ scenario: String, rule: String, repo: String,
                         path: String? = nil, _ note: String) {
        recorder.record {
            $0.negative.append(NegativeExpectation(scenario: scenario, rule: rule, note: note, repo: repo, path: path))
        }
    }

    /// Deterministic prose: `sentences` sentences of 7...13 words from a fixed list.
    static func prose(_ rng: inout SeededRNG, sentences: Int) -> String {
        (0 ..< sentences).map { _ in
            let words = (0 ..< rng.int(in: 7 ... 13)).map { _ in rng.pick(vocabulary) }
            return words.joined(separator: " ").capitalizedFirst + "."
        }.joined(separator: " ")
    }

    static let vocabulary = [
        "the", "service", "reads", "its", "settings", "from", "a", "file", "and", "writes", "results", "to",
        "queue", "worker", "handles", "each", "request", "in", "order", "before", "returning", "status", "report",
        "cache", "keeps", "recent", "entries", "while", "older", "ones", "expire", "after", "a", "week", "gateway",
        "forwards", "traffic", "between", "regions", "release", "notes", "describe", "changes", "since", "last",
        "version", "operators", "check", "dashboards", "daily", "metrics", "show", "latency", "per", "route",
    ]
}

private extension String {
    var capitalizedFirst: String { prefix(1).uppercased() + dropFirst() }
}

import Foundation

/// Branch, worktree and history-rewrite scenarios (§15.4). Registered by name in Core/Registry.swift through `all`.
///
/// `branches` plants the branch and worktree shapes; the four rewrite scenarios (HistoryRewrites.swift) each leave a
/// ledger seed of exactly 20 judgments on one document, keyed to the pre-rewrite id, plus an `expected_aliases` row.
public enum HistoryScenarios {
    public static let all = [
        Scenario("branches", branches),
        Scenario("squashMergeAgentBranch", squashMergeAgentBranch),
        Scenario("rebaseAgentBranch", rebaseAgentBranch),
        Scenario("shallowThenUnshallow", shallowThenUnshallow),
        Scenario("filterRepoRewrite", filterRepoRewrite),
    ]

    static let repoName = "telltale"
    static let canBranch = "feature/can-decoder"
    static let canWorktree = "telltale-wt-can"
    static let ciBranch = "feature/ci-notes"
    static let timeoutsDoc = "docs/can-decoder-timeouts.md"

    enum Rule {
        static let docDivergence = "consistency.doc_divergence@1"
    }

    // MARK: branches

    static func branches(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let theo = Identity.humans[1]
        let mara = Identity.humans[0]

        repo.write(timeoutsDoc, CanDecoderTexts.timeoutsMain, at: .fraction(9, of: 50))

        // feature/can-decoder: two new documents, one modified, never merged.
        let can = repo.branch(canBranch, from: .daysBeforeHead(35))
        can.spacingMinutes = 50
        can.commit(CommitMeta(author: theo, message: "Describe the CAN frame layout"),
                   [.write("docs/can/frame-layout.md", CanDecoderTexts.frameLayout)])
        can.commit(CommitMeta(author: theo, message: "Shorten the frame assembly timeout"),
                   [.write(timeoutsDoc, CanDecoderTexts.timeoutsBranch)])
        can.commit(CommitMeta(author: theo, message: "Document decoder error handling"),
                   [.write("docs/can/error-handling.md", CanDecoderTexts.errorHandling)])

        // A merged branch (a real merge commit, ref kept).
        let ciFork = Position.fraction(27, of: 50)
        let ci = repo.branch(ciBranch, from: ciFork)
        ci.fate = .merged(at: .offset(ciFork, by: 9), deleteRef: false)
        ci.commit(CommitMeta(author: mara, message: "Add CI notes"),
                  [.write("docs/ci-notes.md", CiNotesTexts.first)])
        ci.commit(CommitMeta(author: mara, message: "Explain the nightly bench job"),
                  [.write("docs/ci-notes.md", CiNotesTexts.second)])

        // The linked worktree: three uncommitted documents edits on the unmerged branch.
        repo.worktree(folder: canWorktree, branch: canBranch, edits: [
            (path: "docs/can/frame-layout.md", data: Data(CanDecoderTexts.frameLayoutEdited.utf8)),
            (path: "docs/can/error-handling.md", data: Data(CanDecoderTexts.errorHandlingEdited.utf8)),
            (path: "docs/can/bring-up-notes.md", data: Data(CanDecoderTexts.bringUpNotes.utf8)),
        ])

        try context.expect(
            rule: Rule.docDivergence, path: timeoutsDoc, line: .needle("timeout 50 ms"), severity: .medium,
            basis: .inferred, snapshot: .branch(canBranch),
            details: ["claim": .string("frame assembly timeout"), "head_value": .string("100 ms"),
                      "snapshot_value": .string("50 ms")]
        )
        try context.expect(
            rule: Rule.docDivergence, path: "docs/can/bring-up-notes.md", line: .needle("timeout 25 ms"),
            severity: .medium, basis: .inferred, snapshot: .worktree(canWorktree),
            details: ["claim": .string("frame assembly timeout"), "head_value": .string("100 ms"),
                      "snapshot_value": .string("25 ms"), "uncommitted": .bool(true)]
        )
        for path in ["docs/can/frame-layout.md", "docs/can/error-handling.md"] {
            DocsCommon.expectDoc(context, repo: repoName, path: path,
                                 ["snapshot": .string("branch:" + canBranch), "in_head": .bool(false)])
        }
        DocsCommon.expectDoc(context, repo: repoName, path: "docs/can/bring-up-notes.md",
                             ["snapshot": .string("worktree:" + canWorktree), "in_head": .bool(false),
                              "uncommitted": .bool(true)])
        DocsCommon.expectDoc(context, repo: repoName, path: timeoutsDoc,
                             ["snapshot": .string("branch:" + canBranch), "modified_on_branch": .bool(true),
                              "head_claim": .string("timeout 100 ms"), "branch_claim": .string("timeout 50 ms")])
        context.record { expectations in
            expectations.expectedClusters.append(ExpectedCluster(
                scenario: "branches", repo: repoName, kind: "branch_set",
                members: [canBranch, ciBranch],
                details: ["unmerged": .array([.string(canBranch)]), "merged": .array([.string(ciBranch)]),
                          "worktree": .string(canWorktree), "worktree_dirty_files": .int(3)]))
        }

        // Linked from the README so the main-line documents are not orphans of this scenario.
        let linksFrom = Position.offset(.fraction(41, of: 50), by: 3)
        repo.fragment(file: "README.md", key: "history-links", order: 40, text: """
            ## Working notes

            - [CAN decoder timeouts](\(timeoutsDoc))
            - [CI notes](docs/ci-notes.md)
            - [Ledger design](LEDGER_DESIGN.md)
            - [Trim tuning notes](docs/trim-tuning-notes.md)
            - [Field test log](docs/field-test-log.md)
            - [Data retention policy](docs/data-retention-policy.md)
            """, from: linksFrom)
    }
}

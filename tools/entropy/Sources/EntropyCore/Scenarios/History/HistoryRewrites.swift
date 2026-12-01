import Foundation

/// The four history-rewrite scenarios (§15.4 lines 5740-5743, §9.1.2).
extension HistoryScenarios {
    static let ledgerBranch = "agent/ledger"
    static let ledgerDoc = "LEDGER_DESIGN.md"
    static let trimBranch = "agent/trim-notes"
    static let trimDoc = "docs/trim-tuning-notes.md"
    static let shallowDoc = "docs/field-test-log.md"
    static let rewriteDoc = "docs/data-retention-policy.md"
    static let shallowFolder = "telltale-shallow"
    static let rewrittenFolder = "telltale-rewritten"
    static let shallowDepth = 20

    private static func agentCommit(_ subject: String, body: String? = nil, human: Identity) -> CommitMeta {
        let agent = AgentSession(id: "session-history-01", human: human)
        return CommitMeta(author: human, message: agent.message(subject, body: body), trailers: agent.trailers)
    }

    // MARK: squashMergeAgentBranch

    static func squashMergeAgentBranch(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let fork = Position.fraction(33, of: 50)
        let merge = Position.offset(fork, by: 6)
        let branch = repo.branch(ledgerBranch, from: fork)
        branch.fate = .squashed(at: merge, deleteRef: true)
        let theo = Identity.humans[1]
        branch.commit(agentCommit("Draft the ledger design", human: theo), [.write(ledgerDoc, LedgerTexts.first)])
        branch.commit(agentCommit("Describe how judgments are keyed", human: theo),
                      [.write(ledgerDoc, LedgerTexts.second)])
        branch.commit(agentCommit("Add the migration section", human: theo),
                      [.write(ledgerDoc, LedgerTexts.third)])
        repo.commit(at: merge, CommitMeta(author: theo, message: "Add the ledger design document (#58)"))

        context.afterImport { env in
            let assembly = try env.repo(repoName)
            guard let firstCommit = assembly.branchOIDs[ledgerBranch]?.first,
                  let tipCommit = assembly.branchOIDs[ledgerBranch]?.last,
                  let tipDate = assembly.branchDates[ledgerBranch]?.last
            else { throw HistoryError.missing("branch \(ledgerBranch) was not assembled") }
            let docID = DocID.branchOnly(repoID: env.repositoryID(repoName), path: ledgerDoc, firstCommitOID: firstCommit)
            try HistoryLedger.finish(
                env,
                subject: .init(scenario: "squashMergeAgentBranch", repo: repoName, docID: docID, path: ledgerDoc,
                               versions: [Data(LedgerTexts.first.utf8), Data(LedgerTexts.second.utf8),
                                          Data(LedgerTexts.third.utf8)],
                               format: assembly.objectFormat, verifiedCommit: tipCommit, firstAt: tipDate + 3600),
                reason: .squashMerge, aliasRepo: repoName,
                details: ["branch": .string(ledgerBranch), "branch_first_commit": .string(firstCommit),
                          "canonical_commit": .string(try assembly.oid(at: merge)), "history": .string("squash")]
            )
        }
    }

    // MARK: rebaseAgentBranch

    static func rebaseAgentBranch(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let fork = Position.fraction(37, of: 50)
        let first = Position.fraction(45, of: 50)
        let second = Position.offset(first, by: 1)
        let priya = Identity.humans[2]
        let firstMeta = agentCommit("Start the trim tuning notes", human: priya)
        let secondMeta = agentCommit("Record the first sea trial results", human: priya)

        // As the agent made them, on a branch cut from the old main.
        let branch = repo.branch(trimBranch, from: fork)
        branch.commit(firstMeta, [.write(trimDoc, TrimNotesTexts.first)])
        branch.commit(secondMeta, [.write(trimDoc, TrimNotesTexts.second)])
        // After the rebase onto the moved main and the fast-forward: the same changes, new commits at the tip of
        // the main line of that moment.
        repo.write(trimDoc, TrimNotesTexts.first, at: first)
        repo.commit(at: first, firstMeta)
        repo.write(trimDoc, TrimNotesTexts.second, at: second)
        repo.commit(at: second, secondMeta)

        context.afterImport { env in
            let assembly = try env.repo(repoName)
            guard let branchOIDs = assembly.branchOIDs[trimBranch], let firstCommit = branchOIDs.first,
                  let tipCommit = branchOIDs.last, let tipDate = assembly.branchDates[trimBranch]?.last
            else { throw HistoryError.missing("branch \(trimBranch) was not assembled") }
            // The rebase moved the ref; the pre-rebase commits stay in the object store, unreachable.
            try env.git.deleteRef(repo: assembly.url, "refs/heads/\(trimBranch)")
            let docID = DocID.branchOnly(repoID: env.repositoryID(repoName), path: trimDoc, firstCommitOID: firstCommit)
            try HistoryLedger.finish(
                env,
                subject: .init(scenario: "rebaseAgentBranch", repo: repoName, docID: docID, path: trimDoc,
                               versions: [Data(TrimNotesTexts.first.utf8), Data(TrimNotesTexts.second.utf8)],
                               format: assembly.objectFormat, verifiedCommit: tipCommit, firstAt: tipDate + 3600),
                reason: .rebase, aliasRepo: repoName,
                details: ["branch": .string(trimBranch), "branch_first_commit": .string(firstCommit),
                          "rebased_commits": .array([.string(try assembly.oid(at: first)),
                                                     .string(try assembly.oid(at: second))]),
                          "history": .string("rebase_ff")]
            )
        }
    }

    // MARK: shallowThenUnshallow

    static func shallowThenUnshallow(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let created = Position.fraction(1, of: 25)
        repo.write(shallowDoc, FieldTestTexts.log, at: created)

        context.afterImport { env in
            let assembly = try env.repo(repoName)
            let destination = env.git.url(shallowFolder)
            try env.git.cloneShallow(source: assembly.url, destination: destination, depth: shallowDepth)
            // The boundary: the oldest first-parent commit the shallow clone has. Docs that exist there have it as origin.
            let chain = try env.git.text(["rev-list", "--first-parent", "main"], in: destination)
                .split(separator: "\n").map(String.init)
            guard let boundary = chain.last, chain.count >= 2 else { throw HistoryError.missing("shallow clone is empty") }
            let present = try env.git.run(["cat-file", "-e", "\(boundary):\(shallowDoc)"], in: destination,
                                          allowFailure: true)
            guard present.status == 0 else { throw HistoryError.notInBoundary(path: shallowDoc, commit: boundary) }
            let docID = DocID.committed(originCommitOID: boundary, originPath: shallowDoc)
            let headDate = try assembly.date(at: .fromEnd(0))
            try HistoryLedger.finish(
                env,
                subject: .init(scenario: "shallowThenUnshallow", repo: shallowFolder, docID: docID, path: shallowDoc,
                               versions: [Data(FieldTestTexts.log.utf8)], format: assembly.objectFormat,
                               verifiedCommit: try assembly.oid(at: .fromEnd(0)), firstAt: headDate + 3600),
                reason: .unshallow, aliasRepo: shallowFolder,
                details: ["depth": .int(Int64(shallowDepth)), "boundary_commit": .string(boundary),
                          "unshallow_from": .string(repoName),
                          "canonical_doc_id": .string(DocID.committed(originCommitOID: try assembly.oid(at: created),
                                                                       originPath: shallowDoc)),
                          "canonical_origin_commit": .string(try assembly.oid(at: created))]
            )
        }
    }

    // MARK: filterRepoRewrite

    static func filterRepoRewrite(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let created = Position.fraction(3, of: 25)
        repo.write(rewriteDoc, RetentionTexts.policy, at: created)

        context.afterImport { env in
            let assembly = try env.repo(repoName)
            let destination = env.git.url(rewrittenFolder)
            try env.git.rewriteHistory(source: assembly.url, destination: destination) { stream in
                try StreamRewrite.mapIdentities(stream, from: "@telltale.example>", to: "@telltale.dev>")
            }
            let origin = try assembly.oid(at: created)
            let docID = DocID.committed(originCommitOID: origin, originPath: rewriteDoc)
            let headDate = try assembly.date(at: .fromEnd(0))
            try HistoryLedger.finish(
                env,
                subject: .init(scenario: "filterRepoRewrite", repo: repoName, docID: docID, path: rewriteDoc,
                               versions: [Data(RetentionTexts.policy.utf8)], format: assembly.objectFormat,
                               verifiedCommit: try assembly.oid(at: .fromEnd(0)), firstAt: headDate + 3600),
                reason: .historyRewrite, aliasRepo: rewrittenFolder,
                details: ["rewritten_repo": .string(rewrittenFolder), "origin_commit": .string(origin),
                          "rewrite": .string("author and committer email domain mapped, as a mailmap pass of git filter-repo")]
            )
        }
    }
}

/// Rewrites the identity lines of a `git fast-export` stream, skipping the length-prefixed `data` payloads, so every
/// commit id changes while every tree stays equal.
enum StreamRewrite {
    static func mapIdentities(_ stream: Data, from old: String, to new: String) throws -> Data {
        var out = Data()
        out.reserveCapacity(stream.count)
        let newline = UInt8(ascii: "\n")
        var index = stream.startIndex
        while index < stream.endIndex {
            let lineEnd = stream[index...].firstIndex(of: newline) ?? stream.endIndex
            let line = stream[index ..< lineEnd]
            var next = lineEnd < stream.endIndex ? stream.index(after: lineEnd) : stream.endIndex
            if line.starts(with: Array("data ".utf8)) {
                guard let count = Int(String(decoding: line.dropFirst(5), as: UTF8.self)) else {
                    throw HistoryError.missing("unsupported data header in the export stream")
                }
                next = stream.index(next, offsetBy: count)
                out.append(stream[index ..< next])
            } else if line.starts(with: Array("author ".utf8)) || line.starts(with: Array("committer ".utf8)) {
                out.append(Data(String(decoding: line, as: UTF8.self).replacingOccurrences(of: old, with: new).utf8))
                out.append(newline)
            } else {
                out.append(stream[index ..< next])
            }
            index = next
        }
        return out
    }
}

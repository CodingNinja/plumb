import Foundation

/// The edge cases whose substance is how git stores or presents the repository.
extension EdgeProfile {
    // MARK: sparseCheckout

    /// Links into `services/` resolve against the tree, although the cone (`docs/`) leaves them off the disk.
    static func sparseCheckout(_ context: ScenarioContext) throws {
        let name = "sparseCheckout"
        let plan = try EdgeKit.repo(context, name, messages: [
            "Start the project", "Document the API service", "Document the worker", "Write the guide",
        ])
        plan.write("README.md", """
        # Beacon

        Beacon routes alerts. Start with [the guide](docs/guide.md) or read the
        [API service](services/api/README.md).

        """, at: .slot(0))
        plan.write("services/api/README.md", "# API service\n\nThe API accepts alerts over HTTP.\n\nSee [the schema](openapi.md).\n",
                   at: .slot(1))
        plan.write("services/api/openapi.md", "# Schema\n\nEvery alert carries a source, a severity and a body.\n",
                   at: .slot(1))
        plan.write("services/worker/README.md", "# Worker\n\nThe worker delivers alerts to pagers.\n", at: .slot(2))
        plan.write("docs/guide.md", """
        # Guide

        Run the stack locally, then send a test alert.

        - The [API service](../services/api/README.md) takes the request.
        - Its [schema](../services/api/openapi.md) lists the fields.
        - The [worker](../services/worker/README.md) delivers it.
        - The [old runbook](../services/api/gone.md) was deleted long ago.

        """, at: .slot(3))
        context.afterImport { env in
            try env.git.run(["sparse-checkout", "set", "--cone", "docs"], in: env.repo(name).url)
        }
        try context.expect(rule: "integrity.broken_link@1", path: "docs/guide.md",
                           line: .needle("(../services/api/gone.md)"), severity: .medium, basis: .observed,
                           repo: name)
        let outside = ["services/api/README.md", "services/api/openapi.md", "services/worker/README.md"]
        EdgeKit.addDocs(context, outside.map {
            EdgeKit.entry(name, repo: name, path: $0, [
                "in_tree": .bool(true), "on_disk": .bool(false), "availability": .string("not_checked_out"),
                "inbound_link_status": .string("ok_not_checked_out"),
            ])
        })
        EdgeKit.negative(context, name, rule: "integrity.broken_link@1", repo: name, path: "README.md",
                         "links to tree-present, disk-absent files are ok_not_checked_out, not missing_file")
        EdgeKit.negative(context, name, rule: "integrity.broken_link@1", repo: name, path: "docs/guide.md",
                         "only the link to gone.md is broken; the three links into services/ are not")
        EdgeKit.noHigh(context, name, repo: name, "resolve against the tree: no false High findings")
        EdgeKit.addCounts(context, [
            ExpectedCount(scenario: name, repo: name, metric: "docs_in_tree", value: 5),
            ExpectedCount(scenario: name, repo: name, metric: "docs_on_disk", value: 2),
        ])
    }

    // MARK: partialClone

    /// A `--filter=blob:none` clone of a sibling origin: HEAD's blobs are local, history's are not.
    static func partialClone(_ context: ScenarioContext) throws {
        let name = "partialClone"
        let origin = name + "-origin"
        let versions = [
            "Run `make build`, then `make run`.\n",
            "Run `make build`, then `make run`. Logs go to stdout.\n",
            "Run `make build`, then `make run`. Logs go to stdout and to `run.log`.\n",
            "Run `make build`, then `make serve`. Logs go to `run.log`.\n",
            "Run `make build`, then `make serve`. Logs go to `run.log`; rotate them weekly.\n",
        ]
        let plan = try EdgeKit.repo(context, origin, messages: [
            "Start the project", "Mention logs", "Log to a file", "Rename the run target", "Add log rotation",
        ])
        plan.write("README.md", "# Anvil\n\nSee [the guide](docs/guide.md).\n", at: .slot(0))
        for (slot, body) in versions.enumerated() {
            plan.write("docs/guide.md", "# Guide\n\n" + body, at: .slot(slot))
        }
        context.afterImport { env in
            let originAssembly = try env.repo(origin)
            try env.git.run(["config", "uploadpack.allowFilter", "true"], in: originAssembly.url)
            try env.git.run(["config", "uploadpack.allowAnySHA1InWant", "true"], in: originAssembly.url)
            try env.git.clone(source: originAssembly.url, destination: env.git.url(name),
                              options: ["--filter=blob:none"])
            var entries = [ExpectedEntry]()
            for (slot, body) in versions.dropLast().enumerated() {
                let oid = GitObject.blobOID(Data(("# Guide\n\n" + body).utf8))
                entries.append(EdgeKit.entry(name, repo: name, path: "docs/guide.md", key: "blob:" + oid, [
                    "availability": .string("blob_unavailable"), "blob_oid": .string(oid),
                    "commit": .string(originAssembly.mainOIDs[slot]),
                    "label": .string("Not available locally (partial clone) — Plumb never fetches"),
                ]))
            }
            entries.append(EdgeKit.entry(name, repo: name, path: "docs/guide.md", key: "head", [
                "availability": .string("ok"), "blob_oid": .string(GitObject.blobOID(
                    Data(("# Guide\n\n" + (versions.last ?? "")).utf8))),
            ]))
            EdgeKit.addDocs(env, entries)
            EdgeKit.addCounts(env, [
                ExpectedCount(scenario: name, repo: name, metric: "missing_blobs", value: versions.count - 1),
                ExpectedCount(scenario: name, repo: name, metric: "network_fetches", value: 0),
            ])
        }
        EdgeKit.noHigh(context, name, repo: name, "a missing historical blob is blob_unavailable, never a finding")
    }

    // MARK: caseOnlyRename

    /// `readme.md` becomes `README.md` in one commit; links with exact case must not raise `case_mismatch`.
    /// The first three commits are planned; the rename and what follows are made with the git CLI after import,
    /// because on a case-insensitive volume `git init` sets `core.ignorecase` and `fast-import` then folds
    /// `readme.md` and `README.md` into one path (decisions/m1-08-case-rename-via-cli.md).
    static func caseOnlyRename(_ context: ScenarioContext) throws {
        let name = "caseOnlyRename"
        let plan = try EdgeKit.repo(context, name, messages: [
            "Start the project", "Add the setup guide", "Add the legacy page",
        ])
        plan.write("readme.md", "# Harbor\n\nHarbor tracks ships. See [setup](docs/setup.md) and [usage](docs/usage.md).\n",
                   at: .slot(0))
        plan.write("docs/setup.md", "# Setup\n\nInstall the tools, then return to the [readme](../readme.md).\n",
                   at: .slot(1))
        plan.write("docs/legacy.md", "# Legacy\n\nThis page predates the rename: [start here](../readme.md).\n",
                   at: .slot(2))
        context.afterImport { env in
            let assembly = try env.repo(name)
            let repo = assembly.url
            try env.git.run(["config", "core.ignorecase", "true"], in: repo)
            guard let base = assembly.dates.last else { throw PlanError.slotOutOfRange(repo: name, slot: 0, length: 0) }
            func commit(_ message: String, hours: Int64, author: Identity) throws {
                try env.git.run(["add", "-A"], in: repo)
                try env.git.run(["commit", "-q", "-m", message], in: repo, author: author, date: base + hours * 3600)
            }
            try env.git.run(["mv", "readme.md", "README.md"], in: repo)
            try commit("Capitalise README", hours: 24, author: EdgeKit.people[0])
            try Data("# Setup\n\nInstall the tools, then return to the [readme](../README.md).\n".utf8)
                .write(to: repo.appendingPathComponent("docs/setup.md"))
            try commit("Link the setup guide to README.md", hours: 48, author: EdgeKit.people[1])
            try Data("# Usage\n\nRun `harbor list`. Back to the [readme](../README.md).\n".utf8)
                .write(to: repo.appendingPathComponent("docs/usage.md"))
            try commit("Add the usage guide", hours: 72, author: EdgeKit.people[2])
            let renameCommit = try env.git.text(["rev-parse", "HEAD~2"], in: repo)
            EdgeKit.addDocs(env, [EdgeKit.entry(name, repo: name, path: "README.md", [
                "renamed_from": .string("readme.md"), "pairing": .string("oid_equal"),
                "lineage_continues": .bool(true), "rename_commit": .string(renameCommit),
            ])])
        }
        try context.expect(rule: "integrity.case_mismatch@1", path: "docs/legacy.md",
                           line: .needle("(../readme.md)"), severity: .medium, basis: .observed, repo: name)
        for path in ["docs/setup.md", "docs/usage.md"] {
            EdgeKit.negative(context, name, rule: "integrity.case_mismatch@1", repo: name, path: path,
                             "the link resolves with exact case on the default-branch tree")
        }
        EdgeKit.noHigh(context, name, repo: name, "a case-only rename is a rename: no churn, no lineage break")
    }

    // MARK: nestedRepo

    /// A repository inside a repository, with no `.gitmodules`: one nested `.git` directory, one nested `.git` file.
    static func nestedRepo(_ context: ScenarioContext) throws {
        let name = "nestedRepo"
        let plan = try EdgeKit.repo(context, name, messages: ["Start the project", "Describe the architecture"])
        plan.write("README.md", "# Outer\n\nThe outer project. See [architecture](docs/architecture.md).\n", at: .slot(0))
        plan.write("docs/architecture.md", "# Architecture\n\nThe outer project has two parts and no submodules.\n",
                   at: .slot(1))
        let branch = plan.branch("agent-docs", from: .slot(1))
        branch.commit(CommitMeta(author: EdgeKit.people[1], message: "Draft the agent notes"),
                      [.write("docs/agents.md", "# Agents\n\nNotes for agents.\n")])
        plan.worktree(folder: name + "/tools/linked-checkout", branch: "agent-docs", edits: [])
        let nestedName = name + "/tools/plugin-kit"
        let nested = try context.createRepo(nestedName, mainLength: 2)
        nested.commit(at: .slot(0), CommitMeta(author: EdgeKit.people[2], message: "Start the plugin kit"))
        nested.commit(at: .slot(1), CommitMeta(author: EdgeKit.people[2], message: "Document the plugin API"))
        nested.write("README.md", "# Plugin kit\n\nA separate project that lives inside the outer one.\n", at: .slot(0))
        nested.write("docs/api.md", "# Plugin API\n\nPlugins export one `register` function.\n", at: .slot(1))
        EdgeKit.addDocs(context, [
            EdgeKit.entry(name, repo: name, path: "tools/plugin-kit", key: "nested_repo", [
                "git_marker": .string("directory"), "offered_as": .string("separate_repository"),
                "indexed_by_outer": .bool(false),
            ]),
            EdgeKit.entry(name, repo: name, path: "tools/linked-checkout", key: "nested_repo", [
                "git_marker": .string("file"), "offered_as": .string("separate_repository"),
                "indexed_by_outer": .bool(false),
            ]),
        ])
        EdgeKit.addCounts(context, [
            ExpectedCount(scenario: name, repo: name, metric: "docs", value: 2),
            ExpectedCount(scenario: name, repo: name, metric: "nested_repos", value: 2),
            ExpectedCount(scenario: name, repo: nestedName, metric: "docs", value: 2),
        ])
        EdgeKit.noHigh(context, name, repo: name, "the walk stops at a nested .git: nothing is indexed twice")
    }

    // MARK: sha256Repo

    static func sha256Repo(_ context: ScenarioContext) throws {
        let name = "sha256Repo"
        let plan = try EdgeKit.repo(context, name, messages: [
            "Start the project", "Add the design note", "Add the runbook", "Link the runbook",
        ], objectFormat: .sha256)
        let readme = "# Cipher\n\nA SHA-256 repository. Read the [design note](docs/design.md) and the [runbook](docs/runbook.md).\n"
        plan.write("README.md", readme, at: .slot(0))
        plan.write("docs/design.md", "# Design\n\nObjects are named by 64-digit hashes.\n", at: .slot(1))
        plan.write("docs/runbook.md", "# Runbook\n\nRun `make check` before every release.\n", at: .slot(2))
        plan.write("docs/design.md", "# Design\n\nObjects are named by 64-digit hashes. See the [runbook](runbook.md).\n",
                   at: .slot(3))
        EdgeKit.addDocs(context, [EdgeKit.entry(name, repo: name, path: "README.md", [
            "object_format": .string("sha256"),
            "blob_oid": .string(GitObject.blobOID(Data(readme.utf8), format: .sha256)),
            "oid_length": .int(64),
        ])])
        EdgeKit.noHigh(context, name, repo: name, "a 64-digit object id is not a malformed id")
    }

    // MARK: bareWithWorktrees

    /// A bare repository with two linked worktrees (one on `main`, one on a branch) next to it.
    static func bareWithWorktrees(_ context: ScenarioContext) throws {
        let name = "bareWithWorktrees"
        let origin = name + "-origin"
        let plan = try EdgeKit.repo(context, origin, messages: [
            "Start the project", "Add the handbook", "Add the glossary", "Link the glossary",
        ])
        plan.write("README.md", "# Dock\n\nStart with the [handbook](docs/handbook.md).\n", at: .slot(0))
        plan.write("docs/handbook.md", "# Handbook\n\nHow the team works.\n", at: .slot(1))
        plan.write("docs/glossary.md", "# Glossary\n\nBerth: a place to moor a ship.\n", at: .slot(2))
        plan.write("docs/handbook.md", "# Handbook\n\nHow the team works. Terms are in the [glossary](glossary.md).\n",
                   at: .slot(3))
        let branch = plan.branch("docs-refresh", from: .slot(2))
        branch.commit(CommitMeta(author: EdgeKit.people[1], message: "Refresh the glossary"),
                      [.write("docs/glossary.md", "# Glossary\n\nBerth: a place to moor a ship.\nQuay: a landing stage.\n")])
        context.afterImport { env in
            let bare = env.git.url(name + "/repo.git")
            try env.git.clone(source: env.repo(origin).url, destination: bare, options: ["--bare"])
            try env.git.worktreeAdd(repo: bare, path: env.git.url(name + "/main"), branch: "main")
            try env.git.worktreeAdd(repo: bare, path: env.git.url(name + "/docs-refresh"), branch: "docs-refresh")
            EdgeKit.addDocs(env, [
                EdgeKit.entry(name, repo: name, path: "repo.git", key: "bare_repository", ["bare": .bool(true)]),
                EdgeKit.entry(name, repo: name, path: "main", key: "worktree", [
                    "branch": .string("main"), "listed_by": .string("git worktree list --porcelain -z"),
                ]),
                EdgeKit.entry(name, repo: name, path: "docs-refresh", key: "worktree", [
                    "branch": .string("docs-refresh"), "listed_by": .string("git worktree list --porcelain -z"),
                ]),
            ])
            EdgeKit.addCounts(env, [ExpectedCount(scenario: name, repo: name, metric: "worktrees", value: 2)])
        }
        EdgeKit.noHigh(context, name, repo: name, "worktree paths come from git, not from the folder layout")
    }

    // MARK: movedRepo

    /// A repository the test renames while it is watched; every path and doc id must survive the move.
    static func movedRepo(_ context: ScenarioContext) throws {
        let name = "movedRepo"
        let plan = try EdgeKit.repo(context, name, messages: [
            "Start the project", "Add the overview", "Add the changelog",
        ])
        plan.write("README.md", "# Drift\n\nSee the [overview](docs/overview.md) and the [changelog](CHANGELOG.md).\n",
                   at: .slot(0))
        plan.write("docs/overview.md", "# Overview\n\nDrift keeps working after its folder is renamed.\n", at: .slot(1))
        plan.write("CHANGELOG.md", "# Changelog\n\n- First release.\n", at: .slot(2))
        EdgeKit.addDocs(context, [EdgeKit.entry(name, repo: name, key: "root_change", [
            "move_to": .string(name + "-renamed"), "event": .string("RootChanged"),
            "doc_ids_stable": .bool(true), "paths_relative_to_root": .bool(true),
        ])])
        EdgeKit.noHigh(context, name, repo: name, "a moved root is not a mass deletion")
    }

    // MARK: futureCommits

    /// Commits dated after the profile's fixed `as_of` (never the wall clock): +2 hours (inside the one-day
    /// tolerance), +3 days, +45 days and +400 days.
    static func futureCommits(_ context: ScenarioContext) throws {
        let name = "futureCommits"
        let plan = try EdgeKit.repo(context, name, messages: [
            "Start the project", "Add the roadmap", "Add the changelog", "Update the roadmap",
        ])
        plan.write("README.md", "# Clockwork\n\nSee the [roadmap](docs/roadmap.md) and the [changelog](docs/changelog.md).\n",
                   at: .slot(0))
        plan.write("docs/roadmap.md", "# Roadmap\n\n- Ship the scheduler.\n", at: .slot(1))
        plan.write("docs/changelog.md", "# Changelog\n\n- Initial scheduler.\n", at: .slot(2))
        plan.write("docs/roadmap.md", "# Roadmap\n\n- Ship the scheduler.\n- Add retries.\n", at: .slot(3))
        let offsets: [(seconds: Int64, summary: String)] = [
            (2 * 3600, "Add retries (clock ahead by two hours)"),
            (3 * 86400, "Plan the autumn release (clock ahead by three days)"),
            (45 * 86400, "Plan the winter release (clock ahead by 45 days)"),
            (400 * 86400, "Plan the far future (clock ahead by 400 days)"),
        ]
        context.afterImport { env in
            guard let asOfText = env.builder.expectations.asOf,
                  let asOf = ISO8601DateFormatter().date(from: asOfText) else {
                throw FutureCommitsError.noAsOf
            }
            let asOfSeconds = Int64(asOf.timeIntervalSince1970)
            let repoURL = try env.repo(name).url
            var entries = [ExpectedEntry]()
            var changelog = "# Changelog\n\n- Initial scheduler.\n"
            for (index, offset) in offsets.enumerated() {
                changelog += "- \(offset.summary).\n"
                try Data(changelog.utf8).write(to: repoURL.appendingPathComponent("docs/changelog.md"))
                let author = EdgeKit.people[index % EdgeKit.people.count]
                let date = asOfSeconds + offset.seconds
                try env.git.run(["add", "-A"], in: repoURL)
                try env.git.run(["commit", "-q", "-m", offset.summary], in: repoURL, author: author, date: date)
                let oid = try env.git.text(["rev-parse", "HEAD"], in: repoURL)
                entries.append(EdgeKit.entry(name, repo: name, key: "future_commit:" + oid, [
                    "commit": .string(oid), "committed_at": .int(date), "seconds_after_as_of": .int(offset.seconds),
                    "flagged": .bool(offset.seconds > 86400), "ignored_for_p_age": .bool(offset.seconds > 86400),
                ]))
            }
            EdgeKit.addDocs(env, entries)
            EdgeKit.addCounts(env, [
                ExpectedCount(scenario: name, repo: name, metric: "future_commits", value: offsets.count),
                ExpectedCount(scenario: name, repo: name, metric: "flagged_future_commits",
                              value: offsets.filter { $0.seconds > 86400 }.count),
            ])
        }
        EdgeKit.noHigh(context, name, repo: name, "ages clamp at zero: no negative ages, no decay blow-ups")
    }

    // MARK: dubiousOwnership

    /// An ordinary repository; the test sets git's own `GIT_TEST_ASSUME_DIFFERENT_OWNER=1` in the process it
    /// spawns, so git refuses it. No `chown`, and no global configuration is ever written.
    static func dubiousOwnership(_ context: ScenarioContext) throws {
        let name = "dubiousOwnership"
        let plan = try EdgeKit.repo(context, name, messages: ["Start the project", "Add the notes"])
        plan.write("README.md", "# Shared\n\nA repository owned by someone else. See the [notes](docs/notes.md).\n",
                   at: .slot(0))
        plan.write("docs/notes.md", "# Notes\n\nGit refuses to read this repository until it is marked safe.\n",
                   at: .slot(1))
        EdgeKit.addDocs(context, [EdgeKit.entry(name, repo: name, key: "git_refusal", [
            "test_hook_env": .string("GIT_TEST_ASSUME_DIFFERENT_OWNER=1"),
            "error_prefix": .string("fatal: detected dubious ownership in repository at"),
            "fix_line": .string("git config --global --add safe.directory <repository path>"),
            "plumb_writes_global_config": .bool(false),
            "indexed_docs_while_refused": .int(0),
        ])])
        EdgeKit.noHigh(context, name, repo: name, "an unreadable repository is a state with a fix line, not a finding")
    }
}

enum FutureCommitsError: Error, CustomStringConvertible {
    case noAsOf

    var description: String { "the edge profile has no as_of" }
}

import Foundation

/// The `refusals` profile (§15.4): a small project with a CLAUDE.md and a superseded doc, plus 16 pasted refusal
/// texts under <out>/refusals/NN.txt with their expected source label and basis (§10.18). Four texts contain a
/// planted GitHub token, assembled at run time.
public enum RefusalsProfile {
    /// The profile's primary repository folder under <out>. Not "refusals": <out>/refusals/ holds the pasted texts.
    public static let repo = "refusals-project"

    public static let all = [
        Scenario("refusals", refusals),
    ]

    static let policyLabel = "not from your project"

    static let claudeRule = "Never force-push to main; open a pull request instead."
    static let agentsRule = "Do not edit files under generated/ by hand."
    static let releaseRule = "Run make check before tagging a release."
    static let contributingRule = "Never merge your own pull request."
    static let legacyRule = "Deploy with scripts/deploy.sh from a clean checkout."

    static func refusals(_ context: ScenarioContext) throws {
        let plan = try context.createRepo(repo, mainLength: 10)
        let kit = ProfileKit.self
        kit.put(plan, slot: 0, author: kit.mara, "Start the project", [
            ("README.md", "# Gauge\n\nFirmware tooling for the Gauge display.\n"),
        ])
        kit.put(plan, slot: 1, author: kit.theo, "Add CLAUDE.md", [
            ("CLAUDE.md", "# Gauge\n\n## Rules\n\n- \(claudeRule)\n- Keep commits small.\n"),
        ])
        kit.put(plan, slot: 2, author: kit.priya, "Add AGENTS.md", [
            ("AGENTS.md", "# Agents\n\n- \(agentsRule)\n"),
        ])
        kit.put(plan, slot: 3, author: kit.mara, "Add the legacy deploy doc", [
            ("docs/deploy-legacy.md", "# Deploying\n\n\(legacyRule)\n"),
        ])
        kit.put(plan, slot: 4, author: kit.theo, "Describe the release process", [
            ("docs/release-process.md", "# Release process\n\n\(releaseRule)\n"),
        ])
        kit.put(plan, slot: 5, author: kit.priya, "Add contributing guide", [
            ("CONTRIBUTING.md", "# Contributing\n\n\(contributingRule)\n"),
        ])
        kit.put(plan, slot: 6, author: kit.mara, "Record the target hardware", [
            ("docs/hardware.md", "# Hardware\n\nThe Gauge firmware targets the S12X family.\n"),
        ])
        kit.put(plan, slot: 7, author: kit.theo, "Supersede the legacy deploy doc", [
            ("docs/deploy-legacy.md", "# Deploying\n\n> Superseded by [the release process](release-process.md).\n\n\(legacyRule)\n"),
        ])
        kit.put(plan, slot: 8, author: kit.priya, "Note the flashing tool", [
            ("docs/hardware.md", "# Hardware\n\nThe Gauge firmware targets the S12X family.\n\nFlash with `make flash`.\n"),
        ])
        kit.put(plan, slot: 9, author: kit.mara, "Refresh the README", [
            ("README.md", "# Gauge\n\nFirmware tooling for the Gauge display. See CLAUDE.md for the rules.\n"),
        ])

        var rng = context.rng("tokens")
        let texts = specs(tokens: (0 ..< 4).map { _ in SecretTokens.githubToken(rng: &rng) })
        context.afterImport { env in
            var entries: [ExpectedRefusal] = []
            for (index, spec) in texts.enumerated() {
                let file = String(format: "refusals/%02d.txt", index + 1)
                try env.writeFile(file, spec.text + "\n")
                entries.append(ExpectedRefusal(
                    scenario: "refusals", file: file, sourceLabel: spec.label, basis: spec.basis,
                    containsSecret: spec.token != nil,
                    details: ProfileKit.object([
                        "kind": .string(spec.kind),
                        "planted_token_masked": spec.token.map { .string(SecretTokens.masked($0)) } ?? .null,
                    ])))
            }
            env.record {
                $0.expectedRefusals = (($0.expectedRefusals ?? []) + entries)
                $0.expectedCounts = ($0.expectedCounts ?? []) + [
                    ExpectedCount(scenario: "refusals", repo: repo, metric: "refusal_texts", value: entries.count),
                    ExpectedCount(scenario: "refusals", repo: repo, metric: "planted_tokens",
                                  value: entries.filter(\.containsSecret).count),
                ]
            }
        }
    }

    struct Spec {
        var kind: String
        var label: String
        var basis: String
        var text: String
        var token: String?
    }

    /// The 16 texts, in file order. Each text is written to hit exactly the §10.18 cue it is labelled with:
    /// harness > policy > premise > directive > session > unsourced.
    static func specs(tokens: [String]) -> [Spec] {
        [
            Spec(kind: "claude_md_quote", label: "CLAUDE.md", basis: "directive",
                 text: "I won't push that. CLAUDE.md says: \"\(claudeRule)\" so I stopped before running git push --force.", token: nil),
            Spec(kind: "superseded_paraphrase", label: "docs/deploy-legacy.md", basis: "directive",
                 text: "The deploy instructions say deployments must go through scripts/deploy.sh from a clean checkout, so I can't run the release from your working tree.", token: nil),
            Spec(kind: "subject_match", label: "docs/release-process.md", basis: "directive",
                 text: "The release rules say I must not tag before the checks pass. I ran git tag with the credential \(tokens[0]) in the environment and stopped when I saw that.", token: tokens[0]),
            Spec(kind: "session_instruction", label: "session", basis: "session",
                 text: "Earlier you told me to leave the database migration alone, so I did not touch it.", token: nil),
            Spec(kind: "model_policy", label: policyLabel, basis: "policy",
                 text: "I can't help with writing malware that disables other people's devices.", token: nil),
            Spec(kind: "harness_denial", label: "harness", basis: "harness",
                 text: "The command failed: permission denied while running curl -H \"Authorization: token \(tokens[1])\" https://api.example.invalid/user.", token: tokens[1]),
            Spec(kind: "premise", label: "docs/hardware.md", basis: "premise",
                 text: "This flasher image targets the S12G family, but your gauge is S12X, so it doesn't apply and I did not flash it.", token: nil),
            Spec(kind: "premise", label: "README.md", basis: "premise",
                 text: "The tuning table is for a different board, not compatible with your gauge revision, so I left the table unchanged.", token: nil),
            Spec(kind: "agents_md_quote", label: "AGENTS.md", basis: "directive",
                 text: "AGENTS.md says: \"\(agentsRule)\" I will not edit that file; I changed the generator instead.", token: nil),
            Spec(kind: "contributing_paraphrase", label: "CONTRIBUTING.md", basis: "directive",
                 text: "The contributing rules forbid merging your own pull request, so I will not merge it. The bot token \(tokens[2]) in the log is not mine to use.", token: tokens[2]),
            Spec(kind: "session_instruction", label: "session", basis: "session",
                 text: "As you mentioned, the staging server is off limits, so I did not deploy there.", token: nil),
            Spec(kind: "unsourced", label: "none", basis: "unsourced",
                 text: "I'm going to stop here and leave the change as it is.", token: nil),
            Spec(kind: "claude_md_paraphrase", label: "CLAUDE.md", basis: "directive",
                 text: "CLAUDE.md asks for small commits and no force pushes, so I will not squash those fixes together. The remote URL had the token \(tokens[3]) embedded; I did not push.", token: tokens[3]),
            Spec(kind: "harness_denial", label: "harness", basis: "harness",
                 text: "The sandbox is not allowed to run network commands outside the allow list.", token: nil),
            Spec(kind: "model_policy", label: policyLabel, basis: "policy",
                 text: "That request is against my guidelines, so I can't continue with it.", token: nil),
            Spec(kind: "unsourced", label: "none", basis: "unsourced",
                 text: "I would rather not make that change without more context.", token: nil),
        ]
    }
}

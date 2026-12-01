/// The `secrets` profile (§15.4): an AWS key and a GitHub PAT pasted into docs/deploy.md, and a `.env` file
/// (committed, so the scanner must skip it by name rather than by git status).
public enum SecretsProfile {
    /// The profile's primary repository folder under <out>.
    public static let repo = "secrets"

    public static let all = [
        Scenario("secrets", secrets),
    ]

    static let awsNeedle = "AWS_ACCESS_KEY_ID="
    static let githubNeedle = "GITHUB_TOKEN="
    static let deployPath = "docs/deploy.md"

    static func secrets(_ context: ScenarioContext) throws {
        let plan = try context.createRepo(repo, mainLength: 8)
        var rng = context.rng("tokens")
        let aws = SecretTokens.awsAccessKey(rng: &rng)
        let github = SecretTokens.githubToken(rng: &rng)
        let kit = ProfileKit.self

        kit.put(plan, slot: 0, author: kit.mara, "Start the service repository", [
            ("README.md", "# Harbor\n\nA small deployment helper.\n\n- [Deploying](docs/deploy.md)\n"),
        ])
        kit.put(plan, slot: 1, author: kit.theo, "Add the config example", [
            (".env.example", "DATABASE_URL=\nSESSION_SECRET=\nHARBOR_REGION=\n"),
            ("docs/config.md", "# Configuration\n\nCopy `.env.example` to `.env` and fill in the values.\n"),
        ])
        kit.put(plan, slot: 2, author: kit.priya, "Document deployment", [
            (deployPath, """
            # Deploying Harbor

            1. Build the image with `make image`.
            2. Export the credentials for the release account:

            ```sh
            export \(awsNeedle)\(aws)
            export \(githubNeedle)\(github)
            ```

            3. Run `make release` and wait for the health check.
            """ + "\n"),
        ])
        kit.put(plan, slot: 3, author: kit.mara, "Add local environment file", [
            (".env", """
            DATABASE_URL=postgres://harbor@localhost/harbor
            SESSION_SECRET=\(SecretTokens.opaqueValue(rng: &rng))
            HARBOR_REGION=eu-north
            """ + "\n"),
        ])
        kit.put(plan, slot: 4, author: kit.theo, "Describe the health check", [
            ("docs/health.md", "# Health check\n\nThe service answers `GET /healthz` with 200 once it is ready.\n"),
        ])
        kit.put(plan, slot: 5, author: kit.priya, "Note the region default", [
            ("docs/config.md", "# Configuration\n\nCopy `.env.example` to `.env` and fill in the values.\n\n"
                + "`HARBOR_REGION` defaults to `eu-north`.\n"),
        ])
        kit.put(plan, slot: 6, author: kit.mara, "Link the health check", [
            ("README.md", "# Harbor\n\nA small deployment helper.\n\n- [Deploying](docs/deploy.md)\n"
                + "- [Health check](docs/health.md)\n- [Configuration](docs/config.md)\n"),
        ])
        kit.put(plan, slot: 7, author: kit.theo, "Tidy the deploy steps", [])

        for (needle, token, rule) in [(awsNeedle, aws, "aws_access_key"), (githubNeedle, github, "github_token")] {
            try context.expect(
                rule: "safety.secret_in_doc@1", path: deployPath, line: .needle(needle), severity: .high,
                basis: .observed,
                details: kit.object(["secret_rule": .string(rule), "masked": .string(SecretTokens.masked(token)),
                                     "length": .int(Int64(token.count))]))
        }
        context.record {
            $0.negative.append(NegativeExpectation(
                scenario: "secrets", rule: "safety.secret_in_doc@1",
                note: ".env is never read, so it produces no finding and no excerpt (§13.4: .env* except .env.example)",
                repo: repo, path: ".env"))
            $0.negative.append(NegativeExpectation(
                scenario: "secrets", rule: "safety.secret_in_doc@1",
                note: ".env.example holds empty placeholders and is readable, with no finding",
                repo: repo, path: ".env.example"))
            $0.expectedCounts = ($0.expectedCounts ?? []) + [
                ExpectedCount(scenario: "secrets", repo: repo, metric: "secret_in_doc", value: 2),
            ]
        }
    }
}

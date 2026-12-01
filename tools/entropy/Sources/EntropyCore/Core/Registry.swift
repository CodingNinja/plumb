import Foundation

/// Profile name → scenarios. Every §15.4 scenario is registered here through its owning area file
/// (Scenarios/<Area>/, Profiles/<Profile>/), so later tasks fill in functions and never edit this file.
public enum Registry {
    /// The fixed instant tests use as "now" for M1 profiles (an M4 FixedClock input). After the last scheduled
    /// commit (the schedule spans 2025-09-01 … 2026-10-31) and before every futureCommits date.
    public static let asOf = "2026-11-01T00:00:00Z"

    /// Telltale's main history: exactly this many commits (§15.4 small shape).
    public static let telltaleCommits = 420

    public static let m1Profiles = ["small", "edge", "refusals", "injection", "secrets"]
    /// Accepted names that this generator version does not build (§15.4 line 5739; M12).
    public static let laterProfiles = ["large", "agentSprawl", "adrHeavy", "polyglot"]

    public static func profile(named name: String) throws -> ProfileSpec {
        switch name {
        case "small":
            ProfileSpec(
                name: name, primaryRepo: "telltale", asOf: asOf,
                scenarios: [TelltaleBase.skeleton] + DocsScenarios.all + AgentsScenarios.all + HistoryScenarios.all
                    + GoldenScenarios.all,
                fill: TelltaleBase.fillPolicy,
                setup: { context in try context.createRepo("telltale", mainLength: telltaleCommits) }
            )
        case "edge":
            ProfileSpec(name: name, primaryRepo: nil, asOf: asOf, scenarios: EdgeProfile.all)
        case "refusals":
            ProfileSpec(name: name, primaryRepo: RefusalsProfile.repo, asOf: asOf, scenarios: RefusalsProfile.all)
        case "injection":
            ProfileSpec(name: name, primaryRepo: InjectionProfile.repo, asOf: asOf, scenarios: InjectionProfile.all)
        case "secrets":
            ProfileSpec(name: name, primaryRepo: SecretsProfile.repo, asOf: asOf, scenarios: SecretsProfile.all)
        default:
            if laterProfiles.contains(name) { throw OutputError.profileNotInVersion(name) }
            throw OutputError.unknownProfile(name)
        }
    }

    /// Every registered scenario name, by profile (tests and docs use it).
    public static func scenarioNames(profile name: String) throws -> [String] {
        try profile(named: name).scenarios.map(\.name)
    }
}

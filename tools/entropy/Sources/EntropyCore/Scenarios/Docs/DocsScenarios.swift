/// Doc-graph scenarios (§15.4). Registered by name in Core/Registry.swift through `all`; m1-03 planned each one.
/// Each scenario's plan lives in its own file of this folder (an extension of this type).
public enum DocsScenarios {
    public static let all = [
        Scenario("architectureFamily", architectureFamily),
        Scenario("exactAndNearDupes", exactAndNearDupes),
        Scenario("brokenLinks", brokenLinks),
        Scenario("deletedReferences", deletedReferences),
        Scenario("orphansAndIsland", orphansAndIsland),
        Scenario("completedPlan", completedPlan),
        Scenario("agentBurst", agentBurst),
        Scenario("renameRewrite", renameRewrite),
        Scenario("manifestFacts", manifestFacts),
    ]
}

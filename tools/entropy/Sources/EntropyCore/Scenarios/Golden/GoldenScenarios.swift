/// Golden premiseRefusal/transcriptBeliefTrace and their companions (§15.4). Registered by name in Core/Registry.swift through `all`; m1-06 plans each one.
/// A function that has not been planned yet registers its name and plans nothing.
public enum GoldenScenarios {
    public static let all = [
        Scenario("premiseRefusal", premiseRefusal),
        Scenario("transcriptBeliefTrace", transcriptBeliefTrace),
        Scenario("certaintyEscalation", certaintyEscalation),
        Scenario("epistemicVocabulary", epistemicVocabulary),
        Scenario("claimValues", claimValues),
    ]
}

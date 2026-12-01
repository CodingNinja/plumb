/// The seam where a licence or paywall could be added later. v1.0 ships no gating code (APP_DESIGN §2.4).
public enum FeatureGate {
    public static func isEnabled(_: Feature) -> Bool {
        true
    }

    public enum Feature: String, Sendable, CaseIterable {
        case multipleRepositories
        case awayAccess
    }
}

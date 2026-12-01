import Foundation
#if os(macOS)
    import Security
#endif

/// Runtime feature flags derived from what the running binary really carries (APP_DESIGN §8.7).
public enum FeatureFlags {
    /// True only when the binary carries the CloudKit and push entitlements. Debug builds never do.
    /// Reads the app's own entitlements with `SecTaskCopyValueForEntitlement` (V34); falls back to the
    /// compile-time `PLUMB_CLOUD_MIRROR` condition, which only Release sets.
    public static var cloudMirror: Bool { cloudMirror(entitlements: SelfEntitlements.read) }

    static func cloudMirror(entitlements: (String) -> Bool?) -> Bool {
        if let hasCloudKit = entitlements("com.apple.developer.icloud-services") {
            return hasCloudKit
        }
        #if PLUMB_CLOUD_MIRROR
            return true
        #else
            return false
        #endif
    }
}

enum SelfEntitlements {
    /// Returns whether the entitlement is present, or nil when the platform cannot answer.
    static func read(_ key: String) -> Bool? {
        #if os(macOS)
            guard let task = SecTaskCreateFromSelf(nil) else { return nil }
            let value = SecTaskCopyValueForEntitlement(task, key as CFString, nil)
            return value != nil
        #else
            return nil
        #endif
    }
}

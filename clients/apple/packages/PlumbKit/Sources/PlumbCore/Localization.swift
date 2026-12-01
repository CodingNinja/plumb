import Foundation

/// Every deterministic UI template is a `LocalizedStringResource` with typed arguments (APP_DESIGN §8.10).
/// Build one with `PlumbText.resource("key \(count)")`; never concatenate UI strings.
public enum PlumbText {
    /// The bundle that holds PlumbCore's String Catalog.
    public static var bundle: LocalizedStringResource.BundleDescription {
        .atURL(Bundle.module.bundleURL)
    }

    public static func resource(_ value: String.LocalizationValue, table: String = "Localizable") -> LocalizedStringResource {
        LocalizedStringResource(value, table: table, bundle: bundle)
    }

    /// "412 documents" / "1 document": the plural variants live in the catalog under `docs.count`.
    public static func documentCount(_ count: Int) -> LocalizedStringResource {
        resource("docs.count \(count)")
    }
}

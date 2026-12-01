import Foundation

/// Where Help > Plumb Help and Send Feedback… go (qa-01, APP-10). The public domain is one setting
/// (decisions/0007): config/public-site.json -> build setting PLUMB_PUBLIC_DOMAIN -> Info.plist key PlumbPublicDomain,
/// read once here. Nothing else in the app spells the domain.
public enum HelpLinks {
    /// The Info.plist key that carries the public domain.
    public static let domainKey = "PlumbPublicDomain"
    /// What stands in when the app was built without the setting (a test runner, a hand-made build). `.invalid` is
    /// reserved (RFC 2606): it can never reach a real site or mailbox.
    public static let missingDomain = "domain-not-set.invalid"

    /// The public domain, read once from the app's Info.plist.
    public static let domain = resolveDomain(bundle: .main)
    /// The help site.
    public static let help = helpURL(domain: domain)
    /// The page that explains how Plumb checks documents (Help > How Plumb Measures).
    public static let howItWorks = URL(string: "https://\(domain)/how-it-works") ?? URL(string: "https://\(missingDomain)/how-it-works")!
    /// The mailbox Send Feedback… writes to (not yet a real mailbox: decisions/0007).
    public static let feedbackAddress = feedbackAddress(domain: domain)

    /// The domain a bundle names, or `missingDomain` when the key is absent, empty or an unexpanded `$(…)`.
    public static func resolveDomain(bundle: Bundle) -> String {
        resolveDomain(value: bundle.object(forInfoDictionaryKey: domainKey))
    }

    /// The domain an Info.plist value names (see `resolveDomain(bundle:)`).
    public static func resolveDomain(value: Any?) -> String {
        let text = (value as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return text.isEmpty || text.hasPrefix("$(") ? missingDomain : text
    }

    public static func helpURL(domain: String) -> URL {
        URL(string: "https://\(domain)/help") ?? URL(string: "https://\(missingDomain)/help")!
    }

    public static func feedbackAddress(domain: String) -> String { "feedback@\(domain)" }

    /// A new message to the feedback mailbox, pre-filled with the version of Plumb and of macOS (what anyone reading it
    /// would ask for first), and nothing else about the person or their repositories.
    public static func feedback(bundle: Bundle = .main, system: OperatingSystemVersion = ProcessInfo.processInfo.operatingSystemVersion) -> URL {
        let version = bundle.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "unknown"
        let build = bundle.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "unknown"
        let macOS = "\(system.majorVersion).\(system.minorVersion).\(system.patchVersion)"
        var components = URLComponents()
        components.scheme = "mailto"
        components.path = feedbackAddress
        components.queryItems = [
            URLQueryItem(name: "subject", value: "Plumb feedback"),
            URLQueryItem(name: "body", value: "\n\n---\nPlumb \(version) (\(build)) on macOS \(macOS)"),
        ]
        return components.url ?? URL(string: "mailto:\(feedbackAddress)")!
    }
}

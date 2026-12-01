import Foundation

/// The on-device model's identity as plumbd's cache key sees it (APP_DESIGN §11.2).
public enum ModelGeneration {
    /// The provider name the worker registers with.
    public static let provider = "apple.foundation-models"
    /// The provider model id: the system model with the general use case.
    public static let model = "apple.fm.system.general"

    /// OS 26.0-26.3, 26.4+ and 27.x ship distinct model versions: "fm-26.0" for 26.0-26.3, "fm-26.4" for the rest of
    /// 26, "fm-<major>.<minor>" from 27 on (conservative: every minor release may ship a new model).
    public static func generation(for version: OperatingSystemVersion) -> String {
        switch version.majorVersion {
        case ..<26: "fm-26.0"
        case 26: version.minorVersion >= 4 ? "fm-26.4" : "fm-26.0"
        default: "fm-\(version.majorVersion).\(version.minorVersion)"
        }
    }

    /// This Mac's model generation.
    public static var current: String { generation(for: ProcessInfo.processInfo.operatingSystemVersion) }
}

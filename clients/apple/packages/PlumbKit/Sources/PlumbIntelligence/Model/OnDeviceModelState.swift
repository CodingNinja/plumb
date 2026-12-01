import Foundation
import PlumbClient

/// Whether Apple's on-device model can run on this Mac, in the words Settings shows (APP_DESIGN §11.2, §11.13).
///
/// Every state has a title, a sentence saying what it means for Plumb, and the next step where there is one. Plumb
/// works fully without it: AI lines are extras, never required.
public enum OnDeviceModelState: Hashable, Sendable {
    /// The model is ready.
    case available
    /// Apple Intelligence is turned off in System Settings.
    case appleIntelligenceOff
    /// This Mac can't run Apple Intelligence (it needs Apple silicon and a supported language and region).
    case deviceNotSupported
    /// The model is still downloading or getting ready after an update.
    case modelDownloading
    /// The model said it was busy or unavailable for a moment; Plumb tries again shortly.
    case temporarilyUnavailable

    /// What the user can do about it.
    public enum Action: Hashable, Sendable {
        /// Open System Settings > Apple Intelligence & Siri.
        case openAppleIntelligenceSettings
    }

    public var isAvailable: Bool { self == .available }

    /// A short title, sentence case.
    public var title: String {
        switch self {
        case .available:
            String(localized: "ai.model.available.title", defaultValue: "On-device AI is ready", bundle: .module)
        case .appleIntelligenceOff:
            String(localized: "ai.model.off.title", defaultValue: "Apple Intelligence is turned off", bundle: .module)
        case .deviceNotSupported:
            String(localized: "ai.model.unsupported.title", defaultValue: "This Mac can't run Apple Intelligence", bundle: .module)
        case .modelDownloading:
            String(localized: "ai.model.downloading.title", defaultValue: "The on-device model is downloading", bundle: .module)
        case .temporarilyUnavailable:
            String(localized: "ai.model.busy.title", defaultValue: "On-device AI is paused for a moment", bundle: .module)
        }
    }

    /// One or two sentences: what it means here and what happens next.
    public var detail: String {
        switch self {
        case .available:
            String(
                localized: "ai.model.available.detail",
                defaultValue: "Plumb writes short summaries and explanations on this Mac, using Apple's on-device model. Nothing is sent anywhere. They're marked as AI suggestions.",
                bundle: .module
            )
        case .appleIntelligenceOff:
            String(
                localized: "ai.model.off.detail",
                defaultValue: "Turn on Apple Intelligence in System Settings to get AI summaries and explanations. Everything else in Plumb works without it.",
                bundle: .module
            )
        case .deviceNotSupported:
            String(
                localized: "ai.model.unsupported.detail",
                defaultValue: "Apple Intelligence needs a Mac with Apple silicon and a supported language. Plumb works fully without AI summaries.",
                bundle: .module
            )
        case .modelDownloading:
            String(
                localized: "ai.model.downloading.detail",
                defaultValue: "macOS is still getting Apple's on-device model ready. AI summaries start on their own once it's done.",
                bundle: .module
            )
        case .temporarilyUnavailable:
            String(
                localized: "ai.model.busy.detail",
                defaultValue: "Apple's on-device model is busy or unavailable right now. Plumb tries again in a little while.",
                bundle: .module
            )
        }
    }

    /// The next step, when the user can take one.
    public var action: Action? {
        self == .appleIntelligenceOff ? .openAppleIntelligenceSettings : nil
    }

    /// The button title for `action`, ending in "…" because it opens another app's window.
    public static var openSettingsTitle: String {
        String(localized: "ai.model.openSettings", defaultValue: "Open Apple Intelligence Settings…", bundle: .module)
    }

    /// System Settings > Apple Intelligence & Siri.
    public static let appleIntelligenceSettingsURL = URL(string: "x-apple.systempreferences:com.apple.Siri-Settings.extension")!

    /// The reason plumbd records for a worker that isn't ready. plumb.v1 has no "Apple Intelligence off" reason yet,
    /// so that state reports `disabled` ("turned off in Settings"; decisions/m89-02-fm-worker.md, decision 4).
    public var wireReason: AIUnavailableReason? {
        switch self {
        case .available: nil
        case .appleIntelligenceOff: .disabled
        case .deviceNotSupported: .unsupportedDevice
        case .modelDownloading, .temporarilyUnavailable: .modelNotReady
        }
    }
}

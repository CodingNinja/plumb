import SwiftUI
#if canImport(AppKit)
import AppKit
#elseif canImport(UIKit)
import UIKit
#endif

/// The single-letter keys of the evidence card (APP_DESIGN 4.5.9): V Still true, C It's wrong now, H Describes v1,
/// P Copy fix prompt. They act only while the card has focus, and never while VoiceOver is running, where single
/// letters belong to quick nav.
public enum EvidenceKey: Equatable, Sendable {
    case judge(ReaderFindingAction)
    case copyFixPrompt

    public var letter: String {
        switch self {
        case .judge(.stillTrue): "V"
        case .judge(.wrongNow): "C"
        case .judge(.describesPast): "H"
        case .copyFixPrompt: "P"
        }
    }

    /// The key a bare letter press means; nil for any other key, for a press with modifiers, and while VoiceOver runs.
    public static func resolve(characters: String, hasModifiers: Bool, voiceOverRunning: Bool) -> EvidenceKey? {
        guard !hasModifiers, !voiceOverRunning else { return nil }
        switch characters.lowercased() {
        case "v": return .judge(.stillTrue)
        case "c": return .judge(.wrongNow)
        case "h": return .judge(.describesPast)
        case "p": return .copyFixPrompt
        default: return nil
        }
    }

    /// Whether VoiceOver is running now.
    @MainActor
    public static func systemVoiceOverRunning() -> Bool {
        #if canImport(AppKit)
        NSWorkspace.shared.isVoiceOverEnabled
        #elseif canImport(UIKit)
        UIAccessibility.isVoiceOverRunning
        #else
        false
        #endif
    }
}

extension ReaderFindingAction {
    /// The letter that answers with this action.
    var keyLetter: String { EvidenceKey.judge(self).letter }
}

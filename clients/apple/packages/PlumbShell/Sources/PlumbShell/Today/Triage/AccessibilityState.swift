import AppKit
import Observation

/// What the triage gate needs to know about assistive technology (decisions/m7a-09-voiceover-quick-nav.md).
///
/// macOS has no public signal for VoiceOver *quick nav*; it only publishes whether VoiceOver runs
/// (`NSWorkspace.isVoiceOverEnabled`, observable through KVO). So "VoiceOver running" counts as quick nav on:
/// single-letter keys go inert and the same actions stay reachable as accessibility actions on the card and through
/// the Judge menu. `-PlumbSimulateQuickNav YES` (Debug) forces it on for UI tests. Injected, so tests set it directly.
@MainActor
@Observable
public final class AccessibilityState {
    /// VoiceOver is running (from `NSWorkspace` when following the system).
    public var voiceOverRunning: Bool
    /// Forced on by `-PlumbSimulateQuickNav YES`.
    public let simulateQuickNav: Bool

    @ObservationIgnored private var observation: NSKeyValueObservation?

    public init(voiceOverRunning: Bool = false, simulateQuickNav: Bool = false) {
        self.voiceOverRunning = voiceOverRunning
        self.simulateQuickNav = simulateQuickNav
    }

    /// True while single-letter triage keys must be inert.
    public var quickNavActive: Bool {
        simulateQuickNav || voiceOverRunning
    }

    /// The state of this Mac, kept current while VoiceOver starts and stops.
    public static func system(launchOptions: ShellLaunchOptions) -> AccessibilityState {
        let state = AccessibilityState(
            voiceOverRunning: NSWorkspace.shared.isVoiceOverEnabled,
            simulateQuickNav: launchOptions.simulateQuickNav
        )
        state.observation = NSWorkspace.shared.observe(\.isVoiceOverEnabled, options: [.new]) { [weak state] _, change in
            let running = change.newValue ?? false
            Task { @MainActor in
                state?.voiceOverRunning = running
            }
        }
        return state
    }
}

/// Copies text for P (Copy fix prompt). The host passes `.general`; tests record the copies.
public struct TriagePasteboard: Sendable {
    private let action: @MainActor @Sendable (String) -> Void

    public init(_ action: @escaping @MainActor @Sendable (String) -> Void) {
        self.action = action
    }

    @MainActor
    public func copy(_ text: String) {
        action(text)
    }

    /// The system's general pasteboard, as plain text.
    public static let general = TriagePasteboard { text in
        let board = NSPasteboard.general
        board.clearContents()
        board.setString(text, forType: .string)
    }
}

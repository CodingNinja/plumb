import AppKit
import Foundation

/// When the mark key shows (decisions/ui-02-mark-legend.md). It shows by itself for the first `firstHours` hours Plumb
/// is open in front (active use, not wall-clock time), then hides by itself. The person can always choose: View > Show
/// Mark Key (or the Hide button on the key) records `shown` or `hidden`, and that choice wins over the clock.
public enum MarkKeyPreferences {
    /// The PO's "X": hours of active use during which the key shows by itself.
    public static let firstHours: Double = 10
    /// Seconds Plumb has been open in front, counted while the app is active.
    public static let activeSecondsKey = "markKey.activeSeconds"
    /// "" (follow the clock), "shown" or "hidden".
    public static let choiceKey = "markKey.choice"

    public static let shown = "shown"
    public static let hidden = "hidden"

    /// True when the key is on screen for this choice and amount of use.
    public static func isShown(choice: String, activeSeconds: Double) -> Bool {
        switch choice {
        case shown: true
        case hidden: false
        default: activeSeconds < firstHours * 3600
        }
    }

    /// The menu item's new choice: the opposite of what is showing now.
    public static func toggled(choice: String, activeSeconds: Double) -> String {
        isShown(choice: choice, activeSeconds: activeSeconds) ? hidden : shown
    }
}

/// Counts the time Plumb is open in front, for `MarkKeyPreferences.firstHours`. One clock for the whole app: every window
/// calls `start()`, only the first does anything. Stops by itself once the first hours are over.
@MainActor public final class MarkKeyUsage {
    public static let shared = MarkKeyUsage()
    private var task: Task<Void, Never>?
    /// How often the clock looks; a crash loses at most this much.
    private let step: Double = 30

    private init() {}

    public func start(defaults: UserDefaults = .standard) {
        guard task == nil, defaults.double(forKey: MarkKeyPreferences.activeSecondsKey) < MarkKeyPreferences.firstHours * 3600 else { return }
        let step = step
        task = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(step))
                guard NSApplication.shared.isActive else { continue }
                let total = defaults.double(forKey: MarkKeyPreferences.activeSecondsKey) + step
                defaults.set(total, forKey: MarkKeyPreferences.activeSecondsKey)
                if total >= MarkKeyPreferences.firstHours * 3600 { break }
            }
            self?.task = nil
        }
    }
}

import Foundation

/// Tooltips of marks that are only a glyph (table `Tooltips`). Each says what the mark means and what to do, in the
/// reader's words (CLAUDE.md: every mark explains itself). Keep keys and English in step with `Resources/Tooltips.xcstrings`.
enum ShellTooltip {
    static func text(_ key: StaticString, _ english: String.LocalizationValue) -> String {
        String(localized: key, defaultValue: english, table: "Tooltips", bundle: .module)
    }

    static var activityDone: String { text("tooltip.activity.done", "Finished.") }
    static var activityWaiting: String { text("tooltip.activity.waiting", "Waiting its turn. Plumb starts this step when the one before it is done.") }
    static var activityFailed: String { text("tooltip.activity.failed", "This step failed. Plumb will try again, or you can open Show Activity for the reason.") }
    static var activityRunning: String { text("tooltip.activity.running", "Working on this now.") }
    static var watchingPause: String { text("tooltip.menubar.pause", "Stop watching your repositories for changes until you turn it back on.") }
    static var watchingResume: String { text("tooltip.menubar.resume", "Start watching your repositories for changes again.") }
    static var timelineCommit: String { text("tooltip.timeline.commit", "A saved change to the repository.") }
    static var timelineOther: String { text("tooltip.timeline.other", "Something Plumb noticed that is not yet a saved change.") }
}
